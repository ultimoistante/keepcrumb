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

type CredType string

const (
	PIN      CredType = "pin"
	Password CredType = "password"
)

var (
	ErrNotConfigured     = errors.New("vault not configured")
	ErrAlreadyConfigured = errors.New("vault already configured")
	ErrNeedsMigration    = errors.New("vault needs migration")
	ErrNotLegacy         = errors.New("vault does not need migration")
	ErrInvalidCredential = errors.New("invalid vault credential")
	ErrUndecryptable     = errors.New("some secret notes cannot be decrypted with the supplied credentials")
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

// ValidateCredential enforces the format of a credential of type t.
func ValidateCredential(t CredType, c string) error {
	switch t {
	case PIN:
		if len(c) < 4 || len(c) > 8 {
			return errors.New("PIN must be 4-8 digits")
		}
		for _, r := range c {
			if r < '0' || r > '9' {
				return errors.New("PIN must be numeric")
			}
		}
	case Password:
		if len(c) < 6 {
			return errors.New("vault password must be at least 6 characters")
		}
	default:
		return errors.New("type must be 'pin' or 'password'")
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
	PinSalt        *string `db:"vault_pin_salt"`
	PinDEK         *string `db:"vault_pin_dek"`
	PassSalt       *string `db:"vault_pass_salt"`
	PassDEK        *string `db:"vault_pass_dek"`
	LegacySalt     *string `db:"vault_salt"`
	LegacyPinHash  *string `db:"vault_pin_hash"`
	LegacyPassHash *string `db:"vault_pass_hash"`
	FailedAttempts int     `db:"vault_failed_attempts"`
	LockedUntil    *string `db:"vault_locked_until"`
}

func (st state) configured() bool { return st.PinDEK != nil || st.PassDEK != nil }
func (st state) legacy() bool     { return !st.configured() && st.LegacySalt != nil }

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
		SELECT vault_pin_salt, vault_pin_dek, vault_pass_salt, vault_pass_dek,
		       vault_salt, vault_pin_hash, vault_pass_hash,
		       vault_failed_attempts, vault_locked_until
		FROM users WHERE id=?`, userID)
	return st, err
}

// slotColumns returns the (salt, wrapped DEK) columns for a credential type.
// The values are constants, never user input, so formatting them into SQL is safe.
func slotColumns(t CredType) (saltCol, dekCol string) {
	if t == PIN {
		return "vault_pin_salt", "vault_pin_dek"
	}
	return "vault_pass_salt", "vault_pass_dek"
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

func (s *Service) storeSlot(q sqlx.Execer, userID string, t CredType, saltB64, wrapped string) error {
	saltCol, dekCol := slotColumns(t)
	_, err := q.Exec(fmt.Sprintf(
		`UPDATE users SET %s=?, %s=?, updated_at=strftime('%%Y-%%m-%%dT%%H:%%M:%%SZ','now') WHERE id=?`,
		saltCol, dekCol), saltB64, wrapped, userID)
	return err
}

// Setup creates the vault with its first credential. The caller validates
// the credential with ValidateCredential first.
func (s *Service) Setup(ctx context.Context, userID string, t CredType, cred string) error {
	defer s.lockUser(userID)()
	st, err := s.load(userID)
	if err != nil {
		return err
	}
	switch {
	case st.legacy():
		return ErrNeedsMigration
	case st.configured():
		return ErrAlreadyConfigured
	}
	dek, err := NewDEK()
	if err != nil {
		return err
	}
	salt, wrapped, err := s.wrapFor(ctx, cred, dek)
	if err != nil {
		return err
	}
	return s.storeSlot(s.db, userID, t, salt, wrapped)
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
	if st.legacy() {
		return nil, ErrNeedsMigration
	}
	if !st.configured() {
		return nil, ErrNotConfigured
	}
	if until, locked := st.lockedUntil(s.now()); locked {
		return nil, &LockedError{Until: until}
	}

	for _, slot := range [][2]*string{{st.PinSalt, st.PinDEK}, {st.PassSalt, st.PassDEK}} {
		if slot[0] == nil || slot[1] == nil {
			continue
		}
		salt, err := base64.StdEncoding.DecodeString(*slot[0])
		if err != nil {
			return nil, fmt.Errorf("corrupt vault salt: %w", err)
		}
		kek, err := s.kr.KEK(ctx, cred, salt)
		if err != nil {
			return nil, err
		}
		if dek, err := Open(kek, *slot[1]); err == nil {
			if st.FailedAttempts > 0 || st.LockedUntil != nil {
				if _, err := s.db.Exec(`UPDATE users SET vault_failed_attempts=0, vault_locked_until=NULL WHERE id=?`, userID); err != nil {
					return nil, err
				}
			}
			return dek, nil
		}
	}
	return nil, s.registerFailure(userID, st.FailedAttempts+1)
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

// SetCredential sets or replaces the credential of type t. It is authorised
// by any current credential. No note needs re-encryption: the DEK is unchanged.
func (s *Service) SetCredential(ctx context.Context, userID, current string, t CredType, newCred string) error {
	defer s.lockUser(userID)()
	dek, err := s.unlockLocked(ctx, userID, current)
	if err != nil {
		return err
	}
	salt, wrapped, err := s.wrapFor(ctx, newCred, dek)
	if err != nil {
		return err
	}
	return s.storeSlot(s.db, userID, t, salt, wrapped)
}
