package vault

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

var ctx = context.Background()

func TestSetupAndUnlock(t *testing.T) {
	s, _ := newTestService(t)
	if _, err := s.Unlock(ctx, "u1", "right-secret"); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("before setup: %v", err)
	}
	if err := s.Setup(ctx, "u1", "right-secret"); err != nil {
		t.Fatal(err)
	}
	dek, err := s.Unlock(ctx, "u1", "right-secret")
	if err != nil || len(dek) != 32 {
		t.Fatalf("unlock: len=%d err=%v", len(dek), err)
	}
	if _, err := s.Unlock(ctx, "u1", "wrong-secret"); !errors.Is(err, ErrInvalidCredential) {
		t.Fatalf("wrong password: %v", err)
	}
}

func TestSetupTwiceIsRejected(t *testing.T) {
	s, _ := newTestService(t)
	if err := s.Setup(ctx, "u1", "right-secret"); err != nil {
		t.Fatal(err)
	}
	if err := s.Setup(ctx, "u1", "another-secret"); !errors.Is(err, ErrAlreadyConfigured) {
		t.Fatalf("second setup: %v", err)
	}
}

func TestChangePasswordKeepsTheDEK(t *testing.T) {
	s, _ := newTestService(t)
	if err := s.Setup(ctx, "u1", "first-secret"); err != nil {
		t.Fatal(err)
	}
	a, err := s.Unlock(ctx, "u1", "first-secret")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ChangePassword(ctx, "u1", "first-secret", "second-secret"); err != nil {
		t.Fatal(err)
	}
	b, err := s.Unlock(ctx, "u1", "second-secret")
	if err != nil || !bytes.Equal(a, b) {
		t.Fatalf("new password: err=%v equal=%v", err, bytes.Equal(a, b))
	}
	if _, err := s.Unlock(ctx, "u1", "first-secret"); !errors.Is(err, ErrInvalidCredential) {
		t.Fatalf("old password still works: %v", err)
	}
}

func TestChangePasswordRequiresValidCurrent(t *testing.T) {
	s, _ := newTestService(t)
	s.Setup(ctx, "u1", "right-secret")
	if err := s.ChangePassword(ctx, "u1", "wrong-secret", "long-secret"); !errors.Is(err, ErrInvalidCredential) {
		t.Fatalf("got %v", err)
	}
}

func TestLockoutAfterFiveFailures(t *testing.T) {
	s, db := newTestService(t)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	s.Setup(ctx, "u1", "right-secret")

	for i := 1; i <= 4; i++ {
		if _, err := s.Unlock(ctx, "u1", "wrong-secret"); !errors.Is(err, ErrInvalidCredential) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	var locked *LockedError
	if _, err := s.Unlock(ctx, "u1", "wrong-secret"); !errors.As(err, &locked) {
		t.Fatalf("attempt 5: %v, want LockedError", err)
	}
	if !locked.Until.Equal(now.Add(time.Minute)) {
		t.Fatalf("until=%v, want +1m", locked.Until)
	}
	// Correct password is refused while locked.
	if _, err := s.Unlock(ctx, "u1", "right-secret"); !errors.As(err, &locked) {
		t.Fatalf("correct password while locked: %v", err)
	}
	// After the lock expires the correct password works and resets the counter.
	now = now.Add(61 * time.Second)
	if _, err := s.Unlock(ctx, "u1", "right-secret"); err != nil {
		t.Fatalf("after lock: %v", err)
	}
	var attempts int
	db.Get(&attempts, `SELECT vault_failed_attempts FROM users WHERE id='u1'`)
	if attempts != 0 {
		t.Fatalf("attempts=%d, want 0", attempts)
	}
}

func TestLockoutDoubles(t *testing.T) {
	s, _ := newTestService(t)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	s.Setup(ctx, "u1", "right-secret")
	for i := 0; i < 5; i++ {
		s.Unlock(ctx, "u1", "wrong-secret")
	}
	now = now.Add(2 * time.Minute)
	var locked *LockedError
	if _, err := s.Unlock(ctx, "u1", "wrong-secret"); !errors.As(err, &locked) || !locked.Until.Equal(now.Add(2*time.Minute)) {
		t.Fatalf("6th failure: %v", err)
	}
}

func TestConcurrentGuessesCannotBypassLockout(t *testing.T) {
	s, db := newTestService(t)
	s.Setup(ctx, "u1", "right-secret")
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); s.Unlock(ctx, "u1", "wrong-secret") }()
	}
	wg.Wait()
	var attempts int
	db.Get(&attempts, `SELECT vault_failed_attempts FROM users WHERE id='u1'`)
	if attempts != 5 {
		t.Fatalf("attempts=%d, want exactly 5 (the rest must hit the lock)", attempts)
	}
}

func TestValidatePassword(t *testing.T) {
	for _, p := range []string{"abcdef", "123456", "a much longer passphrase"} {
		if err := ValidatePassword(p); err != nil {
			t.Errorf("%q: %v", p, err)
		}
	}
	for _, p := range []string{"", "1234", "abcde"} {
		if err := ValidatePassword(p); err == nil {
			t.Errorf("%q: expected error", p)
		}
	}
}
