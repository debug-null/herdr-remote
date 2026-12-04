// Package adminapi holds the localhost-only admin API helpers for the relay.
// Remote traffic forwarded by cloudflared also arrives from 127.0.0.1, so
// loopback alone is never proof of a local browser: Cloudflare edge headers
// must be absent too.
package adminapi

import (
	"encoding/json"
	"net"
	"net/http"
)

var cloudflareHeaders = []string{
	"Cf-Connecting-Ip",
	"Cf-Ray",
	"Cf-Visitor",
	"Cf-Worker",
	"Cf-Ipcountry",
}

// IsDirectLocal reports whether the request comes straight from a loopback
// client without any Cloudflare edge header.
func IsDirectLocal(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return false
	}
	for _, h := range cloudflareHeaders {
		if r.Header.Get(h) != "" {
			return false
		}
	}
	return true
}

// RequireDirectLocal wraps next so only direct loopback requests pass.
func RequireDirectLocal(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !IsDirectLocal(r) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "local_only"})
			return
		}
		next.ServeHTTP(w, r)
	})
}
