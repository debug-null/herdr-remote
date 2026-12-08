package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0cv/herdr-mobile-relay/internal/config"
	"github.com/0cv/herdr-mobile-relay/internal/relayenv"
)

// relayServerForTest builds a server whose relay environment file is the one
// the test owns.
func relayServerForTest(t *testing.T, content string) (*Server, string) {
	t.Helper()
	directory := t.TempDir()
	envPath := filepath.Join(directory, "relay.env")
	if content != "" {
		if err := os.WriteFile(envPath, []byte(content), 0o600); err != nil {
			t.Fatalf("write relay env: %v", err)
		}
	}
	t.Setenv("HERDR_RELAY_ENV", envPath)
	return &Server{cfg: &config.Config{Backend: "hc", RuntimeDir: directory}}, envPath
}

func optionFor(state adminTransportState, kind string) adminTransportOption {
	for _, option := range state.Options {
		if option.Kind == kind {
			return option
		}
	}
	return adminTransportOption{}
}

func TestTransportStateReportsTheFixedTunnel(t *testing.T) {
	directory := t.TempDir()
	config := filepath.Join(directory, "cloudflared.yml")
	if err := os.WriteFile(config, []byte("tunnel: abc\ningress:\n  - hostname: herdr.example.com\n"), 0o600); err != nil {
		t.Fatalf("write cloudflared config: %v", err)
	}
	server, _ := relayServerForTest(t, "CLOUDFLARED_CONFIG="+config+"\n")
	state := server.transportState()
	if state.Current != transportStable {
		t.Fatalf("current: want %q, got %q", transportStable, state.Current)
	}
	if !optionFor(state, transportStable).Active {
		t.Fatal("stable option should be active")
	}
	if !optionFor(state, transportStable).Available {
		t.Fatal("stable option should be available with a cloudflared config")
	}
}

func TestTransportStateReportsTailscale(t *testing.T) {
	server, _ := relayServerForTest(t, "HERDR_TAILSCALE_PORT=8444\n")
	state := server.transportState()
	if state.Current != transportTailscaleOn {
		t.Fatalf("current: want %q, got %q", transportTailscaleOn, state.Current)
	}
	if state.BlockedReason == "" {
		t.Fatal("a Tailscale relay should explain why other transports are refused")
	}
}

func TestCommunityTransportIsRefusedOnTheCoreBackend(t *testing.T) {
	server, _ := relayServerForTest(t, "")
	if err := server.applyTransport(transportCommunity); err == nil {
		t.Fatal("want an error for the community gateway on the core backend")
	}
	if optionFor(server.transportState(), transportCommunity).Available {
		t.Fatal("the community gateway must not be offered on the core backend")
	}
}

func TestSwitchingToTheFixedTunnelClearsTheOtherTransports(t *testing.T) {
	directory := t.TempDir()
	config := filepath.Join(directory, "cloudflared.yml")
	if err := os.WriteFile(config, []byte("ingress:\n  - hostname: herdr.example.com\n"), 0o600); err != nil {
		t.Fatalf("write cloudflared config: %v", err)
	}
	server, envPath := relayServerForTest(t, "CLOUDFLARED_CONFIG="+config+"\nHERDR_TAILSCALE_PORT=8444\nHERDR_GATEWAY_URL=wss://gw.example\n")
	if err := server.applyTransport(transportStable); err != nil {
		t.Fatalf("apply stable: %v", err)
	}
	values, err := relayenv.Values(envPath)
	if err != nil {
		t.Fatalf("read relay env: %v", err)
	}
	if _, ok := values["HERDR_TAILSCALE_PORT"]; ok {
		t.Fatal("the tailscale port survived the switch")
	}
	if _, ok := values["HERDR_GATEWAY_URL"]; ok {
		t.Fatal("the gateway list survived the switch")
	}
	if values["CLOUDFLARED_CONFIG"] != config {
		t.Fatalf("the cloudflared config was dropped: %q", values["CLOUDFLARED_CONFIG"])
	}
	if server.transportState().Current != transportStable {
		t.Fatalf("current: want %q, got %q", transportStable, server.transportState().Current)
	}
}

func TestSwitchingToTheTemporaryTunnelKeepsPairedDevices(t *testing.T) {
	if lookPath("cloudflared") == "" {
		t.Skip("cloudflared is not installed on this machine")
	}
	original := quickTunnelProbe
	quickTunnelProbe = func(string, int) error { return nil }
	t.Cleanup(func() { quickTunnelProbe = original })
	server, envPath := relayServerForTest(t, "")
	if err := server.applyTransport(transportTemporary); err != nil {
		t.Fatalf("apply temporary: %v", err)
	}
	values, err := relayenv.Values(envPath)
	if err != nil {
		t.Fatalf("read relay env: %v", err)
	}
	if values["HERDR_CLOUDFLARED_QUICK"] != "1" {
		t.Fatal("the quick tunnel flag was not written")
	}
	// The quick tunnel serves a different hostname, but the devices paired on
	// the fixed domain stay in the store: re-arming the bootstrap invitation
	// is enough to pair another phone, and the old pairing works again as
	// soon as the fixed domain comes back.
	if values["HERDR_RELAY_REARM_BOOTSTRAP"] != "" {
		t.Fatal("the re-arm flag would wipe the paired devices")
	}
}

func TestTemporaryTunnelIsRefusedWhenTheProbeFails(t *testing.T) {
	if lookPath("cloudflared") == "" {
		t.Skip("cloudflared is not installed on this machine")
	}
	original := quickTunnelProbe
	quickTunnelProbe = func(string, int) error {
		return errors.New("Cloudflare 现在拒开了临时隧道（接口限流），请过几分钟再试，或者改用固定域名。")
	}
	t.Cleanup(func() { quickTunnelProbe = original })
	server, envPath := relayServerForTest(t, "")
	err := server.applyTransport(transportTemporary)
	if err == nil {
		t.Fatal("the switch went through although the tunnel could not be opened")
	}
	values, readErr := relayenv.Values(envPath)
	if readErr != nil {
		t.Fatalf("read relay env: %v", readErr)
	}
	if values["HERDR_CLOUDFLARED_QUICK"] != "" {
		t.Fatal("the quick tunnel flag was written although the probe failed")
	}
}

func TestPublicURLFollowsTheQuickTunnel(t *testing.T) {
	directory := t.TempDir()
	envPath := filepath.Join(directory, "relay.env")
	content := "HERDR_CLOUDFLARED_QUICK=1\nHERDR_PUBLIC_URL=https://herdr.example.com\n"
	if err := os.WriteFile(envPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write relay env: %v", err)
	}
	if err := os.WriteFile(filepath.Join(directory, "tunnel-url"), []byte("https://quick-abc.trycloudflare.com\n"), 0o600); err != nil {
		t.Fatalf("write tunnel url: %v", err)
	}
	t.Setenv("HERDR_RELAY_ENV", envPath)
	server := &Server{cfg: &config.Config{Backend: "hc", RuntimeDir: directory}}
	if got := server.publicURL(); got != "https://quick-abc.trycloudflare.com" {
		t.Fatalf("public url: got %q", got)
	}
}

func TestQuickTunnelProbeDropsTheProxySettings(t *testing.T) {
	env := []string{
		"PATH=/usr/bin",
		"http_proxy=http://127.0.0.1:8899",
		"https_proxy=http://127.0.0.1:8899",
		"all_proxy=socks5://127.0.0.1:8898",
		"HTTP_PROXY=http://127.0.0.1:8899",
		"HTTPS_PROXY=http://127.0.0.1:8899",
		"ALL_PROXY=socks5://127.0.0.1:8898",
		"HERDR_RELAY_PORT=8377",
	}
	got := withoutProxyEnv(env)
	for _, entry := range got {
		key, _, _ := strings.Cut(entry, "=")
		if strings.Contains(strings.ToLower(key), "proxy") {
			t.Fatalf("proxy setting survived: %s", entry)
		}
	}
	if len(got) != 2 {
		t.Fatalf("kept %d entries, want 2: %v", len(got), got)
	}
}

func TestCloudflaredHostnameReadsTheIngress(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(path, []byte("tunnel: abc\ningress:\n  - hostname: herdr.example.com\n    service: http://localhost:8377\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	if got := cloudflaredHostname(path); got != "herdr.example.com" {
		t.Fatalf("hostname: got %q", got)
	}
	if got := cloudflaredHostname(""); got != "" {
		t.Fatalf("hostname of no config: got %q", got)
	}
}
