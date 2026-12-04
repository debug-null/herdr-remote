package app

import (
	"encoding/json"
	"net/http"
)

// adminStatusPayload builds the whitelist-only payload for /api/admin/status.
// Never copy healthz wholesale: keep secrets out by construction.
func adminStatusPayload(version, revision, instance, backend, readiness string, devicesPaired int) map[string]any {
	return map[string]any{
		"version":        version,
		"revision":       revision,
		"instance":       instance,
		"backend":        backend,
		"readiness":      readiness,
		"devices_paired": devicesPaired,
		"transport_hint": "local",
	}
}

// redirectAdminHash sends the typeable /admin path to its hash route: the
// bootstrap redirect to the versioned entry drops the path but keeps fragments.
func redirectAdminHash(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/#admin", http.StatusFound)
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

	payload := adminStatusPayload(s.version, s.revision, s.cfg.InstanceID, s.cfg.Backend, readiness, devices)

	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(payload)
}
