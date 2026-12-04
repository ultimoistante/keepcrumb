package middleware

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func mustCIDRs(t *testing.T, cidrs ...string) []*net.IPNet {
	t.Helper()
	var out []*net.IPNet
	for _, c := range cidrs {
		_, n, err := net.ParseCIDR(c)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, n)
	}
	return out
}

func TestRealIP(t *testing.T) {
	cases := []struct {
		name       string
		trusted    []string
		remoteAddr string
		xff        string
		xRealIP    string
		wantHost   string
	}{
		{"untrusted peer ignores XFF", nil, "203.0.113.5:1111", "1.2.3.4", "", "203.0.113.5"},
		{"untrusted peer ignores X-Real-IP", nil, "203.0.113.5:1111", "", "1.2.3.4", "203.0.113.5"},
		{"trusted proxy uses XFF", []string{"10.0.0.0/8"}, "10.0.0.2:1111", "1.2.3.4", "", "1.2.3.4"},
		{"skips trusted hops right-to-left", []string{"10.0.0.0/8"}, "10.0.0.2:1111", "6.6.6.6, 1.2.3.4, 10.0.0.3", "", "1.2.3.4"},
		{"trusted proxy falls back to X-Real-IP", []string{"10.0.0.0/8"}, "10.0.0.2:1111", "", "1.2.3.4", "1.2.3.4"},
		{"garbage XFF keeps peer", []string{"10.0.0.0/8"}, "10.0.0.2:1111", "not-an-ip", "", "10.0.0.2"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got string
			h := RealIP(mustCIDRs(t, tc.trusted...))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got, _, _ = net.SplitHostPort(r.RemoteAddr)
			}))
			req := httptest.NewRequest("GET", "/", nil)
			req.RemoteAddr = tc.remoteAddr
			if tc.xff != "" {
				req.Header.Set("X-Forwarded-For", tc.xff)
			}
			if tc.xRealIP != "" {
				req.Header.Set("X-Real-IP", tc.xRealIP)
			}
			h.ServeHTTP(httptest.NewRecorder(), req)
			if got != tc.wantHost {
				t.Fatalf("got %q, want %q", got, tc.wantHost)
			}
		})
	}
}
