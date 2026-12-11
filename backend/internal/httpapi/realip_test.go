package httpapi

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestTrustedRealIP(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	tests := []struct {
		name, peer, xff, want string
		trusted               []netip.Prefix
	}{
		{"no trusted proxies configured: header ignored", "203.0.113.7:4000", "6.6.6.6", "203.0.113.7:4000", nil},
		{"untrusted peer: header ignored", "203.0.113.7:4000", "6.6.6.6", "203.0.113.7:4000", trusted},
		{"trusted proxy: client taken from header", "10.1.2.3:4000", "198.51.100.9", "198.51.100.9:0", trusted},
		{"spoofed left entries are skipped", "10.1.2.3:4000", "6.6.6.6, 198.51.100.9", "198.51.100.9:0", trusted},
		{"chain of trusted proxies", "10.1.2.3:4000", "198.51.100.9, 10.9.9.9", "198.51.100.9:0", trusted},
		{"garbage header keeps peer", "10.1.2.3:4000", "not-an-ip", "10.1.2.3:4000", trusted},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got string
			h := trustedRealIP(tt.trusted)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = r.RemoteAddr }))
			req := httptest.NewRequest("GET", "/", nil)
			req.RemoteAddr = tt.peer
			req.Header.Set("X-Forwarded-For", tt.xff)
			h.ServeHTTP(httptest.NewRecorder(), req)
			if got != tt.want {
				t.Errorf("RemoteAddr = %q, want %q", got, tt.want)
			}
		})
	}
}
