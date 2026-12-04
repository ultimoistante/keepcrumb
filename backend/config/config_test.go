package config

import (
	"strings"
	"testing"
)

func TestLoadRequiresStrongJWTSecret(t *testing.T) {
	t.Setenv("VAULT_PEPPER", strings.Repeat("p", 32))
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

func TestIsOriginAllowed(t *testing.T) {
	c := &Config{FrontendURL: "https://notes.example.com", AdditionalAllowedOrigins: "http://localhost:5174"}
	cases := map[string]bool{
		"https://notes.example.com":      true,
		"HTTPS://NOTES.EXAMPLE.COM":      true,
		"https://notes.example.com/":     true,
		"capacitor://localhost":          true,
		"http://localhost":               true,
		"https://localhost":              true,
		"http://localhost:5174":          true,
		"http://localhost:9999":          false,
		"http://localhost.evil.com":      false,
		"capacitor://localhost.evil.com": false,
		"https://notes.example.com.evil": false,
		"https://user@notes.example.com": false,
		"https://notes.example.com/x":    false,
		"null":                           false,
		"":                               false,
	}
	for origin, want := range cases {
		if got := c.IsOriginAllowed(nil, origin); got != want {
			t.Errorf("IsOriginAllowed(%q)=%v, want %v", origin, got, want)
		}
	}
}

func TestLoadRequiresVaultPepper(t *testing.T) {
	t.Setenv("JWT_SECRET", strings.Repeat("s", 32))
	t.Setenv("VAULT_PEPPER", "")
	if _, err := Load(); err == nil {
		t.Fatal("expected error when VAULT_PEPPER is empty")
	}
	t.Setenv("VAULT_PEPPER", strings.Repeat("p", 32))
	cfg, err := Load()
	if err != nil || cfg.VaultPepper != strings.Repeat("p", 32) {
		t.Fatalf("cfg=%v err=%v", cfg, err)
	}
}
