package vault

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jmoiron/sqlx"
)

var (
	ErrNotConfigured     = errors.New("vault not configured")
	ErrAlreadyConfigured = errors.New("vault already configured")
	ErrInvalidCredential = errors.New("invalid vault password")
)

// LockedError is returned while the vault is locked after repeated failures.
type LockedError struct{ Until time.Time }

func (e *LockedError) Error() string {
	return "vault locked until " + e.Until.UTC().Format(time.RFC3339)
}

const (
	freeAttempts = 5              // failures allowed before the first lock
	maxLock      = 24 * time.Hour // cap of the exponential lock
)

const minPasswordLen = 6

// ValidatePassword enforces the format of a new vault password.
func ValidatePassword(p string) error {
	if len(p) < minPasswordLen {
		return fmt.Errorf("vault password must be at least %d characters", minPasswordLen)
	}
	return nil
}

// Service manages per-user vaults.
type Service struct {
	db  *sqlx.DB
	kr  *Keyring
	now func() time.Time

	mu    sync.Mutex
	locks map[string]*sync.Mutex
}

func NewService(db *sqlx.DB, kr *Keyring) *Service {
	return &Service{db: db, kr: kr, now: time.Now, locks: map[string]*sync.Mutex{}}
}

// lockUser serialises vault operations per user, so parallel guesses all
// see the failure counter written by the previous one.
func (s *Service) lockUser(userID string) (unlock func()) {
	s.mu.Lock()
	m, ok := s.locks[userID]
	if !ok {
		m = &sync.Mutex{}
		s.locks[userID] = m
	}
	s.mu.Unlock()
	m.Lock()
	return m.Unlock
}

type state struct {
	Salt           *string `db:"vault_pass_salt"`
	DEK            *string `db:"vault_pass_dek"`
	FailedAttempts int     `db:"vault_failed_attempts"`
	LockedUntil    *string `db:"vault_locked_until"`
}

func (st state) configured() bool { return st.Salt != nil && st.DEK != nil }

func (st state) lockedUntil(now time.Time) (time.Time, bool) {
	if st.LockedUntil == nil {
		return time.Time{}, false
	}
	until, err := time.Parse(time.RFC3339, *st.LockedUntil)
	if err != nil || !now.Before(until) {
		return time.Time{}, false
	}
	return until, true
}

func (s *Service) load(userID string) (state, error) {
	var st state
	err := s.db.Get(&st, `
		SELECT vault_pass_salt, vault_pass_dek, vault_failed_attempts, vault_locked_until
		FROM users WHERE id=?`, userID)
	return st, err
}

// wrapFor derives a KEK for cred under a fresh salt and wraps dek with it.
func (s *Service) wrapFor(ctx context.Context, cred string, dek []byte) (saltB64, wrapped string, err error) {
	salt, err := NewSalt()
	if err != nil {
		return "", "", err
	}
	kek, err := s.kr.KEK(ctx, cred, salt)
	if err != nil {
		return "", "", err
	}
	wrapped, err = Seal(kek, dek)
	return base64.StdEncoding.EncodeToString(salt), wrapped, err
}

// store saves dek wrapped under a key derived from password.
func (s *Service) store(ctx context.Context, userID, password string, dek []byte) error {
	salt, wrapped, err := s.wrapFor(ctx, password, dek)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(
		`UPDATE users SET vault_pass_salt=?, vault_pass_dek=?, updated_at=strftime('%Y-%m-%dT%H:%M:%SZ','now') WHERE id=?`,
		salt, wrapped, userID)
	return err
}

// Setup creates the vault. The caller validates the password with
// ValidatePassword first.
func (s *Service) Setup(ctx context.Context, userID, password string) error {
	defer s.lockUser(userID)()
	st, err := s.load(userID)
	if err != nil {
		return err
	}
	if st.configured() {
		return ErrAlreadyConfigured
	}
	dek, err := NewDEK()
	if err != nil {
		return err
	}
	return s.store(ctx, userID, password, dek)
}

// Unlock verifies cred and returns the user's DEK.
func (s *Service) Unlock(ctx context.Context, userID, cred string) ([]byte, error) {
	defer s.lockUser(userID)()
	return s.unlockLocked(ctx, userID, cred)
}

// unlockLocked is Unlock without taking the user lock (caller holds it).
func (s *Service) unlockLocked(ctx context.Context, userID, cred string) ([]byte, error) {
	st, err := s.load(userID)
	if err != nil {
		return nil, err
	}
	if !st.configured() {
		return nil, ErrNotConfigured
	}
	if until, locked := st.lockedUntil(s.now()); locked {
		return nil, &LockedError{Until: until}
	}

	salt, err := base64.StdEncoding.DecodeString(*st.Salt)
	if err != nil {
		return nil, fmt.Errorf("corrupt vault salt: %w", err)
	}
	kek, err := s.kr.KEK(ctx, cred, salt)
	if err != nil {
		return nil, err
	}
	dek, err := Open(kek, *st.DEK)
	if err != nil {
		return nil, s.registerFailure(userID, st.FailedAttempts+1)
	}
	if st.FailedAttempts > 0 || st.LockedUntil != nil {
		if _, err := s.db.Exec(`UPDATE users SET vault_failed_attempts=0, vault_locked_until=NULL WHERE id=?`, userID); err != nil {
			return nil, err
		}
	}
	return dek, nil
}

// registerFailure stores the failed-attempt count. From the freeAttempts-th
// failure on, the vault is locked for 1, 2, 4, ... minutes, capped at maxLock.
// It returns the error the caller must report.
func (s *Service) registerFailure(userID string, attempts int) error {
	var lockedUntil *string
	var result error = ErrInvalidCredential
	if attempts >= freeAttempts {
		d := time.Minute << min(attempts-freeAttempts, 20)
		if d > maxLock {
			d = maxLock
		}
		until := s.now().Add(d).UTC().Truncate(time.Second)
		v := until.Format(time.RFC3339)
		lockedUntil = &v
		result = &LockedError{Until: until}
	}
	if _, err := s.db.Exec(
		`UPDATE users SET vault_failed_attempts=?, vault_locked_until=? WHERE id=?`,
		attempts, lockedUntil, userID,
	); err != nil {
		return err
	}
	return result
}

// ChangePassword replaces the vault password, authorised by the current one.
// No note needs re-encryption: the DEK is unchanged.
func (s *Service) ChangePassword(ctx context.Context, userID, current, newPassword string) error {
	defer s.lockUser(userID)()
	dek, err := s.unlockLocked(ctx, userID, current)
	if err != nil {
		return err
	}
	return s.store(ctx, userID, newPassword, dek)
}
