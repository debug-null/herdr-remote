package relayenv

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeEnv(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "relay.env")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write env: %v", err)
	}
	return path
}

func TestSetAddsAndReplaces(t *testing.T) {
	path := writeEnv(t, "# a comment\nHERDR_RELAY_PORT=8377\n")
	if err := Set(path, "HERDR_TAILSCALE_PORT", "8444"); err != nil {
		t.Fatalf("set: %v", err)
	}
	if err := Set(path, "HERDR_RELAY_PORT", "8375"); err != nil {
		t.Fatalf("replace: %v", err)
	}
	values, err := Values(path)
	if err != nil {
		t.Fatalf("values: %v", err)
	}
	if values["HERDR_TAILSCALE_PORT"] != "8444" {
		t.Fatalf("tailscale port: got %q", values["HERDR_TAILSCALE_PORT"])
	}
	if values["HERDR_RELAY_PORT"] != "8375" {
		t.Fatalf("relay port: got %q", values["HERDR_RELAY_PORT"])
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !strings.Contains(string(data), "# a comment") {
		t.Fatalf("comment lost: %q", string(data))
	}
	if strings.Count(string(data), "HERDR_RELAY_PORT=") != 1 {
		t.Fatalf("key assigned twice: %q", string(data))
	}
}

func TestUnsetRemovesOnlyThatKey(t *testing.T) {
	path := writeEnv(t, "HERDR_RELAY_PORT=8377\nHERDR_TAILSCALE_PORT=8444\n")
	if err := Unset(path, "HERDR_TAILSCALE_PORT"); err != nil {
		t.Fatalf("unset: %v", err)
	}
	values, err := Values(path)
	if err != nil {
		t.Fatalf("values: %v", err)
	}
	if _, ok := values["HERDR_TAILSCALE_PORT"]; ok {
		t.Fatal("tailscale port still set")
	}
	if values["HERDR_RELAY_PORT"] != "8377" {
		t.Fatalf("relay port: got %q", values["HERDR_RELAY_PORT"])
	}
}

func TestSetKeepsOwnerOnlyPermissions(t *testing.T) {
	path := writeEnv(t, "HERDR_RELAY_PORT=8377\n")
	if err := Set(path, "HERDR_RELAY_PORT", "8375"); err != nil {
		t.Fatalf("set: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("permissions: want 0600, got %o", info.Mode().Perm())
	}
}

func TestSetRefusesValuesThatWouldReadBackDifferently(t *testing.T) {
	path := writeEnv(t, "HERDR_RELAY_PORT=8377\n")
	if err := Set(path, "HERDR_PUBLIC_URL", "https://a'b.example"); err == nil {
		t.Fatal("want error for a value with a quote")
	}
	if err := Set(path, "HERDR_PUBLIC_URL", "https://$HOST.example"); err == nil {
		t.Fatal("want error for a value with a reference")
	}
	values, err := Values(path)
	if err != nil {
		t.Fatalf("values: %v", err)
	}
	if _, ok := values["HERDR_PUBLIC_URL"]; ok {
		t.Fatal("refused value was written anyway")
	}
}

func TestValuesOnMissingFileIsEmpty(t *testing.T) {
	values, err := Values(filepath.Join(t.TempDir(), "absent.env"))
	if err != nil {
		t.Fatalf("values: %v", err)
	}
	if len(values) != 0 {
		t.Fatalf("want empty, got %v", values)
	}
}
