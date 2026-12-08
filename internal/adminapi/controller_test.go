package adminapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/0cv/herdr-mobile-relay/internal/deviceauth"
)

type stubDevices struct {
	credential deviceauth.Credential
	ok         bool
}

func (s stubDevices) VerifyAdminToken(string, uint64, []byte) (deviceauth.Credential, bool) {
	return s.credential, s.ok
}

func localRequest(method, target string) *http.Request {
	req := httptest.NewRequest(method, target, nil)
	req.RemoteAddr = "127.0.0.1:54321"
	return req
}

func remoteRequest(method, target string) *http.Request {
	req := httptest.NewRequest(method, target, nil)
	req.RemoteAddr = "203.0.113.7:54321"
	req.Host = "relay.example.com"
	return req
}

func TestControllerAllowsLocalReads(t *testing.T) {
	handler := RequireController(stubDevices{}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, localRequest("GET", "http://127.0.0.1:8377/api/admin/status"))
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", rec.Code)
	}
}

func TestControllerRefusesLocalWritesWithoutProof(t *testing.T) {
	handler := RequireController(stubDevices{}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, localRequest("POST", "http://127.0.0.1:8377/api/admin/transport"))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("want 403, got %d", rec.Code)
	}
}

func TestControllerAllowsLocalWritesWithProof(t *testing.T) {
	handler := RequireController(stubDevices{}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := localRequest("POST", "http://127.0.0.1:8377/api/admin/transport")
	req.Header.Set("X-Herdr-Admin", "1")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", rec.Code)
	}
}

func TestControllerAllowsAPairedControllerPhone(t *testing.T) {
	credential := deviceauth.Credential{CredentialID: "cred_1", Role: deviceauth.RoleController, Version: 3}
	handler := RequireController(stubDevices{credential: credential, ok: true}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		found, ok := ControllerFrom(r.Context())
		if !ok {
			t.Fatal("controller missing from the request context")
		}
		if found.CredentialID != "cred_1" {
			t.Fatalf("controller: got %q", found.CredentialID)
		}
		w.WriteHeader(http.StatusOK)
	}))
	req := remoteRequest("POST", "https://relay.example.com/api/admin/transport")
	req.Header.Set("Authorization", "Bearer cred_1.3.tag")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", rec.Code)
	}
}

func TestControllerRefusesAnUnpairedVisitor(t *testing.T) {
	handler := RequireController(stubDevices{}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := remoteRequest("GET", "https://relay.example.com/api/admin/status")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("want 403, got %d", rec.Code)
	}
}

func TestControllerRefusesAReaderCredential(t *testing.T) {
	handler := RequireController(stubDevices{ok: false}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := remoteRequest("GET", "https://relay.example.com/api/admin/status")
	req.Header.Set("Authorization", "Bearer cred_2.1.tag")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("want 403, got %d", rec.Code)
	}
}

func TestControllerRefusesCloudflareForwardedTraffic(t *testing.T) {
	handler := RequireController(stubDevices{}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := localRequest("GET", "http://127.0.0.1:8377/api/admin/status")
	req.Header.Set("Cf-Connecting-Ip", "203.0.113.9")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("want 403, got %d", rec.Code)
	}
}

func TestControllerFromWithoutACredential(t *testing.T) {
	if _, ok := ControllerFrom(context.Background()); ok {
		t.Fatal("want no controller in a plain context")
	}
}
