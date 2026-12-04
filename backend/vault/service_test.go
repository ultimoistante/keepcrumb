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
	if _, err := s.Unlock(ctx, "u1", "1234"); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("before setup: %v", err)
	}
	if err := s.Setup(ctx, "u1", PIN, "1234"); err != nil {
		t.Fatal(err)
	}
	dek, err := s.Unlock(ctx, "u1", "1234")
	if err != nil || len(dek) != 32 {
		t.Fatalf("unlock: len=%d err=%v", len(dek), err)
	}
	if _, err := s.Unlock(ctx, "u1", "9999"); !errors.Is(err, ErrInvalidCredential) {
		t.Fatalf("wrong pin: %v", err)
	}
}

func TestSetupTwiceIsRejected(t *testing.T) {
	s, _ := newTestService(t)
	if err := s.Setup(ctx, "u1", PIN, "1234"); err != nil {
		t.Fatal(err)
	}
	if err := s.Setup(ctx, "u1", Password, "another-secret"); !errors.Is(err, ErrAlreadyConfigured) {
		t.Fatalf("second setup: %v", err)
	}
}

func TestPinAndPasswordUnlockTheSameDEK(t *testing.T) {
	s, _ := newTestService(t)
	if err := s.Setup(ctx, "u1", PIN, "1234"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetCredential(ctx, "u1", "1234", Password, "long-secret"); err != nil {
		t.Fatal(err)
	}
	a, err1 := s.Unlock(ctx, "u1", "1234")
	b, err2 := s.Unlock(ctx, "u1", "long-secret")
	if err1 != nil || err2 != nil || !bytes.Equal(a, b) {
		t.Fatalf("err1=%v err2=%v equal=%v", err1, err2, bytes.Equal(a, b))
	}
	// Replacing the PIN keeps the same DEK; the old PIN stops working.
	if err := s.SetCredential(ctx, "u1", "long-secret", PIN, "5678"); err != nil {
		t.Fatal(err)
	}
	c, err := s.Unlock(ctx, "u1", "5678")
	if err != nil || !bytes.Equal(a, c) {
		t.Fatalf("new pin: err=%v", err)
	}
	if _, err := s.Unlock(ctx, "u1", "1234"); !errors.Is(err, ErrInvalidCredential) {
		t.Fatalf("old pin still works: %v", err)
	}
}

func TestSetCredentialRequiresValidCurrent(t *testing.T) {
	s, _ := newTestService(t)
	s.Setup(ctx, "u1", PIN, "1234")
	if err := s.SetCredential(ctx, "u1", "0000", Password, "long-secret"); !errors.Is(err, ErrInvalidCredential) {
		t.Fatalf("got %v", err)
	}
}

func TestLockoutAfterFiveFailures(t *testing.T) {
	s, db := newTestService(t)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	s.Setup(ctx, "u1", PIN, "1234")

	for i := 1; i <= 4; i++ {
		if _, err := s.Unlock(ctx, "u1", "0000"); !errors.Is(err, ErrInvalidCredential) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	var locked *LockedError
	if _, err := s.Unlock(ctx, "u1", "0000"); !errors.As(err, &locked) {
		t.Fatalf("attempt 5: %v, want LockedError", err)
	}
	if !locked.Until.Equal(now.Add(time.Minute)) {
		t.Fatalf("until=%v, want +1m", locked.Until)
	}
	// Correct PIN is refused while locked.
	if _, err := s.Unlock(ctx, "u1", "1234"); !errors.As(err, &locked) {
		t.Fatalf("correct pin while locked: %v", err)
	}
	// After the lock expires the correct PIN works and resets the counter.
	now = now.Add(61 * time.Second)
	if _, err := s.Unlock(ctx, "u1", "1234"); err != nil {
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
	s.Setup(ctx, "u1", PIN, "1234")
	for i := 0; i < 5; i++ {
		s.Unlock(ctx, "u1", "0000")
	}
	now = now.Add(2 * time.Minute)
	var locked *LockedError
	if _, err := s.Unlock(ctx, "u1", "0000"); !errors.As(err, &locked) || !locked.Until.Equal(now.Add(2*time.Minute)) {
		t.Fatalf("6th failure: %v", err)
	}
}

func TestConcurrentGuessesCannotBypassLockout(t *testing.T) {
	s, db := newTestService(t)
	s.Setup(ctx, "u1", PIN, "1234")
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); s.Unlock(ctx, "u1", "0000") }()
	}
	wg.Wait()
	var attempts int
	db.Get(&attempts, `SELECT vault_failed_attempts FROM users WHERE id='u1'`)
	if attempts != 5 {
		t.Fatalf("attempts=%d, want exactly 5 (the rest must hit the lock)", attempts)
	}
}

func TestValidateCredential(t *testing.T) {
	ok := []struct {
		t CredType
		c string
	}{{PIN, "1234"}, {PIN, "12345678"}, {Password, "abcdef"}}
	bad := []struct {
		t CredType
		c string
	}{{PIN, "123"}, {PIN, "123456789"}, {PIN, "12a4"}, {Password, "abc"}, {"other", "123456"}}
	for _, c := range ok {
		if err := ValidateCredential(c.t, c.c); err != nil {
			t.Errorf("%v %q: %v", c.t, c.c, err)
		}
	}
	for _, c := range bad {
		if err := ValidateCredential(c.t, c.c); err == nil {
			t.Errorf("%v %q: expected error", c.t, c.c)
		}
	}
}
