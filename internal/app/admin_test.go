package app

import (
	"strings"
	"testing"
)

func TestAdminStatusPayloadWhitelistsFields(t *testing.T) {
	payload := adminStatusPayload("0.28.0", "abc123", "inst1", "hc", "ready", 2)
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
