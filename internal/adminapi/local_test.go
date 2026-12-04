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
	req := httptest.NewRequest("GET", "/api/admin/status", nil)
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
		req := httptest.NewRequest("GET", "/api/admin/status", nil)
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
		req := httptest.NewRequest("GET", "/api/admin/status", nil)
		req.RemoteAddr = addr
		rec := httptest.NewRecorder()
		RequireDirectLocal(ok200()).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: want 200, got %d", addr, rec.Code)
		}
	}
}

func TestRequireDirectLocalRejectsNonLoopback(t *testing.T) {
	req := httptest.NewRequest("GET", "/api/admin/status", nil)
	req.RemoteAddr = "192.168.1.20:12345"
	rec := httptest.NewRecorder()
	RequireDirectLocal(ok200()).ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("want 403, got %d", rec.Code)
	}
}
