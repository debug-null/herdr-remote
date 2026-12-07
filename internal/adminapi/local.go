// Package adminapi holds the localhost-only admin API helpers for the relay.
// Remote traffic forwarded by cloudflared also arrives from 127.0.0.1, so
// loopback alone is never proof of a local browser: Cloudflare edge headers
// must be absent too.
package adminapi

import (
	"encoding/json"
	"net"
	"net/http"
	"strings"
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

// hostIsLocal accepts only loopback Host values, so DNS-rebinding pages
// served from attacker-controlled names cannot reach the admin API.
func hostIsLocal(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
	}
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// RequireDirectLocal wraps next so only direct loopback requests pass.
// State-changing methods additionally require the X-Herdr-Admin header:
// cross-origin simple requests cannot carry it, and browsers never answer
// the preflight its presence would force, which keeps cross-site POSTs out.
func RequireDirectLocal(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reject := func() {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "local_only"})
		}
		if !IsDirectLocal(r) || !hostIsLocal(r.Host) {
			reject()
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if r.Header.Get("X-Herdr-Admin") != "1" || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
				reject()
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
