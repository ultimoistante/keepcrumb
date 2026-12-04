package config

import (
	"strings"
	"testing"
)

func TestLoadRequiresStrongJWTSecret(t *testing.T) {
	t.Setenv("JWT_SECRET", "")
	if _, err := Load(); err == nil {
		t.Fatal("expected error when JWT_SECRET is empty")
	}
	t.Setenv("JWT_SECRET", "short")
	if _, err := Load(); err == nil {
		t.Fatal("expected error when JWT_SECRET is short")
	}
	t.Setenv("JWT_SECRET", strings.Repeat("s", 32))
	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.JWTSecret != strings.Repeat("s", 32) {
		t.Fatal("secret not loaded")
	}
}

func TestParseCIDRs(t *testing.T) {
	nets, err := parseCIDRs("127.0.0.1, 10.0.0.0/8 ,::1")
	if err != nil || len(nets) != 3 {
		t.Fatalf("nets=%v err=%v", nets, err)
	}
	if _, err := parseCIDRs("nope"); err == nil {
		t.Fatal("expected error")
	}
}
