package app

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/0cv/herdr-mobile-relay/internal/deviceauth"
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

func (s *Server) handleAdminStatus(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	ready := s.ready
	s.mu.RUnlock()

	inventory := s.state.InventoryStatus()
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

	payload := adminStatusPayload(s.version, s.revision, s.cfg.InstanceID, s.cfg.Backend, readiness, devices, s.cfg.PublicURL)

	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(payload)
}
