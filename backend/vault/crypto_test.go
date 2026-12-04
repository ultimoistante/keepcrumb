package vault

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestSealOpenRoundTrip(t *testing.T) {
	key, _ := NewDEK()
	sealed, err := Seal(key, []byte("hello"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := Open(key, sealed)
	if err != nil || string(got) != "hello" {
		t.Fatalf("got %q err %v", got, err)
	}
	other, _ := NewDEK()
	if _, err := Open(other, sealed); err != ErrDecrypt {
		t.Fatalf("wrong key: err=%v, want ErrDecrypt", err)
	}
	if _, err := Open(key, "!!notbase64"); err != ErrDecrypt {
		t.Fatalf("garbage: err=%v, want ErrDecrypt", err)
	}
}

func TestKEKDependsOnPepperCredentialAndSalt(t *testing.T) {
	ctx := context.Background()
	salt, _ := NewSalt()
	a := testKeyring(strings.Repeat("a", 32))
	b := testKeyring(strings.Repeat("b", 32))

	k1, _ := a.KEK(ctx, "1234", salt)
	k2, _ := a.KEK(ctx, "1234", salt)
	if !bytes.Equal(k1, k2) || len(k1) != 32 {
		t.Fatal("KEK must be deterministic and 32 bytes")
	}
	k3, _ := b.KEK(ctx, "1234", salt)
	k4, _ := a.KEK(ctx, "1235", salt)
	salt2, _ := NewSalt()
	k5, _ := a.KEK(ctx, "1234", salt2)
	for _, k := range [][]byte{k3, k4, k5} {
		if bytes.Equal(k1, k) {
			t.Fatal("KEK collision across pepper/credential/salt")
		}
	}
}

func TestKEKRespectsContextWhenSaturated(t *testing.T) {
	k := testKeyring(strings.Repeat("a", 32))
	k.sem = make(chan struct{}, 1)
	k.sem <- struct{}{} // saturate
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := k.KEK(ctx, "x", []byte("salt")); err == nil {
		t.Fatal("expected context error while semaphore is full")
	}
}
