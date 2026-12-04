package config

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	// WebDir holds the built web frontend. Empty means API only.
	WebDir string
	// ListenAddr is the interface to bind; empty means all of them.
	ListenAddr     string
	MaxUploadBytes int64
	// VaultPepper is mixed into every vault key. It must never be stored in
	// the database. Losing it makes every secret note unrecoverable.
	VaultPepper              string
	SetupToken               string
	CookieSecure             bool
	TrustedProxies           []*net.IPNet
	Port                     string
	DatabasePath             string
	AttachmentsDir           string
	JWTSecret                string
	AccessTokenTTL           int // minutes
	RefreshTokenTTL          int // days
	FrontendURL              string
	AdditionalAllowedOrigins string // comma-separated extra CORS origins (e.g. capacitor://localhost)
	AuthRateLimitPerMin      int    // requests/minute per IP on public auth endpoints
	APIRateLimitPerMin       int    // requests/minute per IP on authenticated endpoints
}

const minSecretLen = 32

func Load() (*Config, error) {
	cfg := &Config{
		WebDir:                   os.Getenv("WEB_DIR"),
		ListenAddr:               os.Getenv("LISTEN_ADDR"),
		Port:                     getEnv("PORT", "8080"),
		DatabasePath:             getEnv("DB_PATH", "./keepcrumb.db"),
		AttachmentsDir:           getEnv("ATTACHMENTS_DIR", "./attachments"),
		JWTSecret:                os.Getenv("JWT_SECRET"),
		AccessTokenTTL:           getEnvInt("ACCESS_TOKEN_TTL_MINUTES", 15),
		RefreshTokenTTL:          getEnvInt("REFRESH_TOKEN_TTL_DAYS", 7),
		FrontendURL:              getEnv("FRONTEND_URL", "http://localhost:5173"),
		AdditionalAllowedOrigins: getEnv("ADDITIONAL_ALLOWED_ORIGINS", ""),
		AuthRateLimitPerMin:      getEnvInt("AUTH_RATE_LIMIT_PER_MIN", 20),
		APIRateLimitPerMin:       getEnvInt("API_RATE_LIMIT_PER_MIN", 200),
		CookieSecure:             getEnvBool("COOKIE_SECURE", true),
		SetupToken:               os.Getenv("SETUP_TOKEN"),
		VaultPepper:              os.Getenv("VAULT_PEPPER"),
		MaxUploadBytes:           int64(getEnvInt("MAX_UPLOAD_MB", 50)) << 20,
	}
	if len(cfg.JWTSecret) < minSecretLen {
		return nil, errors.New("JWT_SECRET must be set to at least 32 characters (generate one with: openssl rand -base64 48)")
	}
	if len(cfg.VaultPepper) < minSecretLen {
		return nil, errors.New("VAULT_PEPPER must be set to at least 32 characters (generate one with: openssl rand -base64 48). Back it up: losing it makes secret notes unrecoverable")
	}
	proxies, err := parseCIDRs(os.Getenv("TRUSTED_PROXIES"))
	if err != nil {
		return nil, err
	}
	cfg.TrustedProxies = proxies
	return cfg, nil
}

// AllowedOrigins returns every CORS-allowed origin. Capacitor WebView origins
// are always included so the mobile app works out of the box:
// Android uses http(s)://localhost depending on androidScheme, iOS capacitor://localhost.
func (c *Config) AllowedOrigins() []string {
	origins := []string{c.FrontendURL, "http://localhost", "https://localhost", "capacitor://localhost"}
	for _, o := range strings.Split(c.AdditionalAllowedOrigins, ",") {
		if o = strings.TrimSpace(o); o != "" {
			origins = append(origins, o)
		}
	}
	return origins
}

// IsOriginAllowed is the AllowOriginFunc for the CORS middleware: exact
// scheme+host+port match against AllowedOrigins, nothing else.
func (c *Config) IsOriginAllowed(_ *http.Request, origin string) bool {
	o, ok := normalizeOrigin(origin)
	if !ok {
		return false
	}
	for _, a := range c.AllowedOrigins() {
		if n, ok := normalizeOrigin(a); ok && n == o {
			return true
		}
	}
	return false
}

// normalizeOrigin returns lowercase "scheme://host[:port]", rejecting values
// that carry userinfo, a path other than "/", a query or a fragment.
func normalizeOrigin(s string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || u.Scheme == "" || u.Host == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return "", false
	}
	return strings.ToLower(u.Scheme + "://" + u.Host), true
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return fallback
}

// parseCIDRs parses a comma-separated CIDR list; bare IPs get a /32 or /128.
func parseCIDRs(s string) ([]*net.IPNet, error) {
	var out []*net.IPNet
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if !strings.Contains(part, "/") {
			if ip := net.ParseIP(part); ip != nil && ip.To4() != nil {
				part += "/32"
			} else {
				part += "/128"
			}
		}
		_, n, err := net.ParseCIDR(part)
		if err != nil {
			return nil, fmt.Errorf("TRUSTED_PROXIES: invalid entry %q: %w", part, err)
		}
		out = append(out, n)
	}
	return out, nil
}

func getEnvBool(key string, fallback bool) bool {
	if v := os.Getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return fallback
}
