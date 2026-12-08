package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/0cv/herdr-mobile-relay/internal/config"
	"github.com/0cv/herdr-mobile-relay/internal/deviceauth"
)

func TestAdminStatusPayloadWhitelistsFields(t *testing.T) {
	payload := adminStatusPayload("0.28.0", "abc123", "inst1", "hc", "ready", 2, "")
	want := map[string]bool{
		"version": true, "revision": true, "instance": true,
		"backend": true, "readiness": true, "devices_paired": true, "transport_hint": true,
	}
	for key := range payload {
		if !want[key] {
			t.Fatalf("unexpected key %q in payload", key)
		}
		if strings.Contains(strings.ToLower(key), "token") || strings.Contains(strings.ToLower(key), "secret") {
			t.Fatalf("sensitive-looking key %q in payload", key)
		}
	}
	for key := range want {
		if _, ok := payload[key]; !ok {
			t.Fatalf("missing key %q", key)
		}
	}
	if payload["devices_paired"] != 2 {
		t.Fatalf("devices_paired: want 2, got %v", payload["devices_paired"])
	}
	if payload["backend"] != "hc" {
		t.Fatalf("backend: want hc, got %v", payload["backend"])
	}
}

func TestPairingOfferReturnsUsableInvitation(t *testing.T) {
	store, err := deviceauth.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open deviceauth store: %v", err)
	}
	s := &Server{deviceAuth: store, cfg: &config.Config{Token: "0123456789abcdef0123456789abcdef"}, hostname: "test-host"}
	req := httptest.NewRequest("POST", "http://127.0.0.1:8377/api/admin/pairing-offer", nil)
	rec := httptest.NewRecorder()
	s.handlePairingOffer(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", rec.Code)
	}
	var payload struct {
		InvitationID string `json:"invitation_id"`
		Version      uint64 `json:"version"`
		Secret       string `json:"secret"`
		ExpiresAt    string `json:"expires_at"`
		Label        string `json:"label"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.InvitationID == "" || payload.Secret == "" || payload.Label == "" {
		t.Fatalf("missing fields in payload: %+v", payload)
	}
	if payload.Version < 1 {
		t.Fatalf("version: want >=1, got %d", payload.Version)
	}
	expires, err := time.Parse(time.RFC3339, payload.ExpiresAt)
	if err != nil || time.Until(expires) < time.Minute {
		t.Fatalf("expires_at not in the future: %q err=%v", payload.ExpiresAt, err)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("want no-store cache control, got %q", rec.Header().Get("Cache-Control"))
	}
}

func TestPairingOfferMethodNotAllowed(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest("GET", "http://127.0.0.1:8377/api/admin/pairing-offer", nil)
	rec := httptest.NewRecorder()
	s.handlePairingOffer(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("want 405, got %d", rec.Code)
	}
}

func TestPairingOfferTokenlessNeedsNoPairing(t *testing.T) {
	s := &Server{cfg: &config.Config{}, hostname: "test-host"}
	req := httptest.NewRequest("POST", "http://127.0.0.1:8377/api/admin/pairing-offer", nil)
	rec := httptest.NewRecorder()
	s.handlePairingOffer(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", rec.Code)
	}
	var payload struct {
		PairingRequired bool   `json:"pairing_required"`
		Label           string `json:"label"`
		Secret          string `json:"secret"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.PairingRequired {
		t.Fatal("tokenless relay must not require pairing")
	}
	if payload.Secret != "" {
		t.Fatal("tokenless response must not carry a secret")
	}
	if payload.Label != "test-host" {
		t.Fatalf("label: want test-host, got %q", payload.Label)
	}
}

func TestPairingOfferUnavailableWhenStoreBroken(t *testing.T) {
	s := &Server{cfg: &config.Config{Token: "0123456789abcdef0123456789abcdef"}, hostname: "test-host"}
	req := httptest.NewRequest("POST", "http://127.0.0.1:8377/api/admin/pairing-offer", nil)
	rec := httptest.NewRecorder()
	s.handlePairingOffer(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("want 503, got %d", rec.Code)
	}
}
