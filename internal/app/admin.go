package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/0cv/herdr-mobile-relay/internal/adminapi"
	"github.com/0cv/herdr-mobile-relay/internal/audit"
	"github.com/0cv/herdr-mobile-relay/internal/deviceauth"
	"github.com/0cv/herdr-mobile-relay/internal/setuphelper"
	"github.com/0cv/herdr-mobile-relay/internal/support"
	"github.com/0cv/herdr-mobile-relay/internal/tailscaleserve"
)

// adminStatusPayload builds the whitelist-only payload for /api/admin/status.
// Never copy healthz wholesale: keep secrets out by construction.
func adminStatusPayload(version, revision, instance, backend, readiness string, devicesPaired int, publicURL string) map[string]any {
	payload := map[string]any{
		"version":        version,
		"revision":       revision,
		"instance":       instance,
		"backend":        backend,
		"readiness":      readiness,
		"devices_paired": devicesPaired,
		"transport_hint": "local",
	}
	// Empty when no public endpoint is configured; clients then keep their
	// own address in invitations.
	if publicURL != "" {
		payload["public_url"] = publicURL
	}
	return payload
}

// redirectAdminHash sends the typeable /admin path to its hash route: the
// bootstrap redirect to the versioned entry drops the path but keeps fragments.
func redirectAdminHash(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/#admin", http.StatusFound)
}

// handlePairingOffer mints a one-use controller invitation for silent local
// pairing. It must stay behind RequireDirectLocal: the invitation is a full
// control capability until redeemed or expired. Never log the secret.
func (s *Server) handlePairingOffer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	label := s.hostname
	if label == "" {
		label = "本机"
	}
	if s.cfg.Token == "" {
		// A tokenless relay skips the E2EE handshake entirely, so a local
		// browser needs no pairing material at all.
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"pairing_required": false,
			"label":            label,
		})
		return
	}
	if s.deviceAuth == nil {
		http.Error(w, "device authentication unavailable", http.StatusServiceUnavailable)
		return
	}
	locale := "zh-CN"
	if !strings.HasPrefix(strings.ToLower(r.Header.Get("Accept-Language")), "zh") {
		locale = "en"
	}
	invitation, err := s.deviceAuth.CreateInvitation("本机浏览器", deviceauth.RoleController, locale)
	if err != nil {
		http.Error(w, "create invitation", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"pairing_required": true,
		"invitation_id":    invitation.InvitationID,
		"version":          invitation.Version,
		"secret":           invitation.Secret,
		"expires_at":       invitation.ExpiresAt.UTC().Format(time.RFC3339),
		"label":            label,
	})
}

// handleAdminStatus reports everything the console needs to explain the
// relay's current state in plain words.
func (s *Server) handleAdminStatus(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	ready := s.ready
	s.mu.RUnlock()

	inventory := map[string]any{}
	if s.state != nil {
		inventory = s.state.InventoryStatus()
	}
	readiness := "starting"
	if ready {
		switch inventory["state"] {
		case "ready":
			readiness = "ready"
		case "error":
			readiness = "degraded"
		}
	}

	devices := 0
	if s.deviceAuth != nil {
		devices = len(s.deviceAuth.ListCredentials(""))
	}

	payload := adminStatusPayload(s.version, s.revision, s.cfg.InstanceID, s.cfg.Backend, readiness, devices, s.publicURL())

	transport := s.transportState()
	installed, running := s.serviceState()
	publicURL := s.publicURL()

	options := make([]map[string]any, 0, len(transport.Options))
	for _, option := range transport.Options {
		options = append(options, map[string]any{
			"kind":      option.Kind,
			"active":    option.Active,
			"available": option.Available,
			"hint":      option.Hint,
		})
	}
	payload["transport"] = map[string]any{
		"current":        transport.Current,
		"options":        options,
		"blocked_reason": transport.BlockedReason,
	}
	payload["service"] = map[string]any{
		"installed": installed,
		"running":   running,
		"label":     s.relayInstance().launchdLabel,
	}
	payload["tunnel"] = map[string]any{
		"temporary":  transport.Current == transportTemporary,
		"public_url": publicURL,
	}
	payload["components"] = s.supportComponents()

	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(payload)
}

// supportComponents turns the support snapshot into plain booleans the
// console can colour.
func (s *Server) supportComponents() map[string]bool {
	components := map[string]bool{
		"http":        true,
		"poller":      true,
		"push":        false,
		"udp":         false,
		"persistence": false,
	}
	snapshot, err := support.Load(s.cfg.RuntimeDir)
	if err != nil {
		return components
	}
	for name, state := range snapshot.Components {
		if _, tracked := components[name]; !tracked {
			continue
		}
		components[name] = state == "running"
	}
	return components
}

// publicURL is the address the phone opens, when one is configured.
func (s *Server) publicURL() string {
	values, err := s.relayEnvValues()
	if err == nil && quickTunnelActive(values) {
		// A quick tunnel serves a different hostname than the fixed domain,
		// and the fixed tunnel is not running while it is in charge, so the
		// fixed address would not reach this relay.
		if quick := s.quickTunnelURL(); quick != "" {
			return quick
		}
	}
	if s.cfg.PublicURL != "" {
		return s.cfg.PublicURL
	}
	if err == nil && values["HERDR_PUBLIC_URL"] != "" {
		return values["HERDR_PUBLIC_URL"]
	}
	return s.quickTunnelURL()
}

// quickTunnelActive reports whether the relay is serving through a temporary
// Cloudflare tunnel.
func quickTunnelActive(values map[string]string) bool {
	return strings.TrimSpace(values["HERDR_CLOUDFLARED_QUICK"]) == "1"
}

// quickTunnelURL is the hostname of the temporary (quick) Cloudflare tunnel.
// The hostname changes on every launch, so the relay service wrapper publishes
// it to a file next to relay.env.
func (s *Server) quickTunnelURL() string {
	path := s.relayEnvPath()
	if path == "" {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(filepath.Dir(path), "tunnel-url"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// handleAdminDevices lists the paired phones.
func (s *Server) handleAdminDevices(w http.ResponseWriter, r *http.Request) {
	devices := []deviceauth.Credential{}
	if s.deviceAuth != nil {
		current := ""
		if credential, ok := adminapi.ControllerFrom(r.Context()); ok {
			current = credential.CredentialID
		}
		devices = s.deviceAuth.ListCredentials(current)
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"devices": devices})
}

// handleAdminPairingLink builds the link the phone opens to pair with this
// relay. The link carries the relay token in its fragment, so it is never
// written to the audit log and never cached.
func (s *Server) handleAdminPairingLink(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Token == "" {
		writeAdminError(w, http.StatusBadRequest, "no_token", "这个中继没有设置访问令牌，无法生成配对链接。")
		return
	}
	var request struct {
		Host string `json:"host"`
	}
	_ = json.NewDecoder(r.Body).Decode(&request)

	origin, relayURL, err := s.pairingOrigin(strings.TrimSpace(request.Host))
	if err != nil {
		writeAdminError(w, http.StatusBadRequest, "no_origin", err.Error())
		return
	}
	// The relay arms a one-use bootstrap invitation so the link pairs one
	// phone within its lifetime.
	s.armBootstrapInvitation()

	label := s.hostname
	if label == "" {
		label = "本机"
	}
	fragment := setuphelper.SetupFragment(s.cfg.Token, label, relayURL)
	link := origin + "/#" + fragment

	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"link":               link,
		"host":               strings.TrimPrefix(strings.TrimPrefix(origin, "https://"), "http://"),
		"expires_in_minutes": 10,
	})
}

// pairingOrigin works out where the phone app lives and which relay URL it
// should dial, for the transport currently in use.
func (s *Server) pairingOrigin(requested string) (string, string, error) {
	values, err := s.relayEnvValues()
	if err != nil {
		return "", "", err
	}
	instance := s.relayInstance()

	if values["HERDR_TAILSCALE_PORT"] != "" {
		address := s.tailscaleAddress()
		if address == "" {
			return "", "", errors.New("Tailscale 还没有发布地址，请先确认 Tailscale 已连上。")
		}
		host := strings.TrimPrefix(address, "https://")
		return "https://" + host, "wss://" + host, nil
	}

	host := requested
	if host == "" {
		if quickTunnelActive(values) {
			// The temporary tunnel has its own hostname; the fixed domain is
			// not serving this relay while it is in charge.
			host = s.quickTunnelURL()
		}
	}
	if host == "" {
		host = values["HERDR_PUBLIC_URL"]
	}
	if host == "" {
		config := values["CLOUDFLARED_CONFIG"]
		if config == "" {
			config = instance.cloudflaredConfig
		}
		host = cloudflaredHostname(config)
	}
	if host == "" {
		host = s.quickTunnelURL()
	}
	if host == "" {
		return "", "", errors.New("还没有公网地址：先选一种远程方式，或直接告诉我域名。")
	}
	host = strings.TrimPrefix(strings.TrimPrefix(host, "https://"), "http://")
	host = strings.TrimSuffix(host, "/")

	if strings.TrimSpace(values["HERDR_GATEWAY_URL"]) != "" {
		// A gateway-configured relay has no direct relay URL: the phone
		// finds it through the gateway, so the link only needs the app
		// origin.
		return "https://" + host, "", nil
	}
	return "https://" + host, "wss://" + host, nil
}

// tailscaleAddress asks Tailscale for the hostname it serves this relay on.
func (s *Server) tailscaleAddress() string {
	values, _ := s.relayEnvValues()
	port := s.tailscalePort(values)
	var output bytes.Buffer
	code, err := tailscaleserve.Run([]string{"address", "--port", fmt.Sprintf("%d", port)}, &output, &output)
	if err != nil || code != 0 {
		return ""
	}
	return strings.TrimSpace(output.String())
}

// cloudflaredHostname reads the ingress hostname from a cloudflared config.
// The ingress list writes the hostname as "- hostname: name", so the list
// marker is stripped before the key is looked for.
func cloudflaredHostname(path string) string {
	if path == "" {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, "-"))
		if !strings.HasPrefix(trimmed, "hostname:") {
			continue
		}
		value := strings.TrimSpace(strings.TrimPrefix(trimmed, "hostname:"))
		value = strings.Trim(value, "\"'")
		if value != "" {
			return value
		}
	}
	return ""
}

// handleAdminTransport switches how the phone reaches this computer.
func (s *Server) handleAdminTransport(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Kind string `json:"kind"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		writeAdminError(w, http.StatusBadRequest, "bad_request", "请求格式不对。")
		return
	}
	kind := strings.TrimSpace(request.Kind)
	if kind == transportTailscaleOn {
		kind = transportTailscale
	}
	switch kind {
	case transportStable, transportTemporary, transportCommunity, transportTailscale, transportTailscaleOff:
	default:
		writeAdminError(w, http.StatusBadRequest, "unknown_transport", "未知的远程方式："+kind)
		return
	}

	state := s.transportState()
	if state.BlockedReason != "" && kind != transportTailscaleOff {
		writeAdminError(w, http.StatusConflict, "transport_blocked", state.BlockedReason)
		return
	}

	values, _ := s.relayEnvValues()
	switch kind {
	case transportTailscale:
		// The Serve mapping has to exist before the relay restarts, so the
		// phone keeps a route while the new relay comes up.
		if err := s.publishTailscale(values); err != nil {
			s.recordAdminAction("transport.switch", kind, false, err.Error(), r)
			writeAdminError(w, http.StatusBadGateway, "tailscale_failed", err.Error())
			return
		}
	case transportTailscaleOff:
		if err := s.unpublishTailscale(values); err != nil {
			s.recordAdminAction("transport.switch", kind, false, err.Error(), r)
			writeAdminError(w, http.StatusBadGateway, "tailscale_failed", err.Error())
			return
		}
	}

	if err := s.applyTransport(kind); err != nil {
		s.recordAdminAction("transport.switch", kind, false, err.Error(), r)
		writeAdminError(w, http.StatusBadRequest, "switch_failed", err.Error())
		return
	}

	s.recordAdminAction("transport.switch", kind, true, "", r)
	s.respondThenAct(w, map[string]any{
		"ok":         true,
		"current":    kind,
		"restarting": true,
		"message":    "正在重启中继，几秒后生效。",
	}, func() error { return s.restartRelayService() })
}

// handleAdminService starts, stops or restarts the background relay service.
func (s *Server) handleAdminService(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Action string `json:"action"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		writeAdminError(w, http.StatusBadRequest, "bad_request", "请求格式不对。")
		return
	}
	action := strings.TrimSpace(request.Action)
	switch action {
	case "start", "stop", "restart":
	default:
		writeAdminError(w, http.StatusBadRequest, "unknown_action", "未知的操作："+action)
		return
	}
	if action == "stop" {
		values, _ := s.relayEnvValues()
		if values["HERDR_TAILSCALE_PORT"] != "" {
			if err := s.unpublishTailscale(values); err != nil {
				s.recordAdminAction("service."+action, action, false, err.Error(), r)
			}
		}
	}
	s.recordAdminAction("service."+action, action, true, "", r)
	s.respondThenAct(w, map[string]any{
		"ok":         true,
		"restarting": true,
		"message":    adminServiceMessage(action),
	}, func() error { return s.serviceAction(action) })
}

func adminServiceMessage(action string) string {
	switch action {
	case "start":
		return "正在启动中继服务。"
	case "stop":
		return "正在停止中继服务。"
	default:
		return "正在重启中继服务。"
	}
}

// respondThenAct answers the request first and acts afterwards. Restarting
// or stopping the service replaces this process, so the answer has to be on
// the wire before it happens.
func (s *Server) respondThenAct(w http.ResponseWriter, payload map[string]any, action func() error) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(payload)
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}
	go func() {
		time.Sleep(300 * time.Millisecond)
		if err := action(); err != nil {
			s.logger.Warn("admin action failed", "error", err)
		}
	}()
}

// recordAdminAction writes one audit line for an administrative change. The
// credential and the target are recorded; secrets never are.
func (s *Server) recordAdminAction(action, target string, ok bool, message string, r *http.Request) {
	if s.auditLog == nil {
		return
	}
	client := "local"
	if credential, found := adminapi.ControllerFrom(r.Context()); found {
		client = credential.CredentialID
	}
	outcome := ok
	record := audit.Record{
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Stage:     "admin",
		Action:    action,
		ClientID:  client,
		Host:      s.hostname,
		OK:        &outcome,
		Details:   map[string]any{"target": target},
	}
	if message != "" {
		record.Error = message
	}
	if err := s.auditLog.Append(record); err != nil {
		s.logger.Warn("admin audit append failed", "error", err)
	}
}

// writeAdminError answers with the console's error shape.
func writeAdminError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code, "message": message})
}
