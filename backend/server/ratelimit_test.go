package server_test

import (
	"fmt"
	"net/http"
	"testing"

	"keepcrumb/backend/config"
	"keepcrumb/backend/internal/testenv"
)

func TestAuthRateLimitCannotBeBypassedWithSpoofedHeaders(t *testing.T) {
	env := testenv.New(t, func(c *config.Config) { c.AuthRateLimitPerMin = 3 })
	body := map[string]string{"username_or_email": "nobody", "password": "x"}
	for i := 0; i < 3; i++ {
		resp := env.Do("POST", "/api/auth/login", body,
			testenv.WithHeader("X-Forwarded-For", fmt.Sprintf("198.51.100.%d", i)))
		env.ExpectStatus(resp, http.StatusUnauthorized)
	}
	resp := env.Do("POST", "/api/auth/login", body,
		testenv.WithHeader("X-Forwarded-For", "198.51.100.99"))
	env.ExpectStatus(resp, http.StatusTooManyRequests)
}
