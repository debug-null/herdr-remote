package adminapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func ok200() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
}

func TestRequireDirectLocalRejectsCloudflareForwarded(t *testing.T) {
	req := httptest.NewRequest("GET", "http://127.0.0.1:8377/api/admin/status", nil)
	req.RemoteAddr = "127.0.0.1:12345"
	req.Header.Set("Cf-Connecting-Ip", "1.2.3.4")
	rec := httptest.NewRecorder()
	RequireDirectLocal(ok200()).ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("want 403, got %d", rec.Code)
	}
}

func TestRequireDirectLocalRejectsOtherCloudflareHeaders(t *testing.T) {
	for _, h := range []string{"Cf-Ray", "Cf-Visitor", "Cf-Worker", "Cf-Ipcountry"} {
		req := httptest.NewRequest("GET", "http://127.0.0.1:8377/api/admin/status", nil)
		req.RemoteAddr = "127.0.0.1:12345"
		req.Header.Set(h, "x")
		rec := httptest.NewRecorder()
		RequireDirectLocal(ok200()).ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s: want 403, got %d", h, rec.Code)
		}
	}
}

func TestRequireDirectLocalAllowsPlainLoopback(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:12345", "[::1]:12345"} {
		req := httptest.NewRequest("GET", "http://127.0.0.1:8377/api/admin/status", nil)
		req.RemoteAddr = addr
		rec := httptest.NewRecorder()
		RequireDirectLocal(ok200()).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: want 200, got %d", addr, rec.Code)
		}
	}
}

func TestRequireDirectLocalRejectsNonLoopback(t *testing.T) {
	req := httptest.NewRequest("GET", "http://127.0.0.1:8377/api/admin/status", nil)
	req.RemoteAddr = "192.168.1.20:12345"
	rec := httptest.NewRecorder()
	RequireDirectLocal(ok200()).ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("want 403, got %d", rec.Code)
	}
}

func TestRequireDirectLocalRejectsForeignHost(t *testing.T) {
	for _, host := range []string{"evil.com", "attacker.example:8377", "192.168.1.5:8377"} {
		req := httptest.NewRequest("GET", "http://127.0.0.1:8377/api/admin/status", nil)
		req.RemoteAddr = "127.0.0.1:12345"
		req.Host = host
		rec := httptest.NewRecorder()
		RequireDirectLocal(ok200()).ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s: want 403, got %d", host, rec.Code)
		}
	}
}

func TestRequireDirectLocalAllowsLocalHosts(t *testing.T) {
	for _, host := range []string{"127.0.0.1:8377", "localhost:8377", "[::1]:8377", "127.0.0.1", "localhost"} {
		req := httptest.NewRequest("GET", "http://127.0.0.1:8377/api/admin/status", nil)
		req.RemoteAddr = "127.0.0.1:12345"
		req.Host = host
		rec := httptest.NewRecorder()
		RequireDirectLocal(ok200()).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: want 200, got %d", host, rec.Code)
		}
	}
}

func TestRequireDirectLocalPostRequiresAdminHeader(t *testing.T) {
	newPost := func() *http.Request {
		req := httptest.NewRequest("POST", "/api/admin/pairing-offer", nil)
		req.RemoteAddr = "127.0.0.1:12345"
		req.Host = "127.0.0.1:8377"
		return req
	}

	rec := httptest.NewRecorder()
	RequireDirectLocal(ok200()).ServeHTTP(rec, newPost())
	if rec.Code != http.StatusForbidden {
		t.Fatalf("post without admin header: want 403, got %d", rec.Code)
	}

	req := newPost()
	req.Header.Set("X-Herdr-Admin", "1")
	rec = httptest.NewRecorder()
	RequireDirectLocal(ok200()).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("post with admin header: want 200, got %d", rec.Code)
	}

	req = newPost()
	req.Header.Set("X-Herdr-Admin", "1")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rec = httptest.NewRecorder()
	RequireDirectLocal(ok200()).ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-site post: want 403, got %d", rec.Code)
	}

	req = newPost()
	req.Header.Set("X-Herdr-Admin", "1")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	rec = httptest.NewRecorder()
	RequireDirectLocal(ok200()).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("same-origin post: want 200, got %d", rec.Code)
	}
}
