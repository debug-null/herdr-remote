package adminapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/0cv/herdr-mobile-relay/internal/deviceauth"
)

// CredentialChecker verifies admin bearer tokens against the device store.
type CredentialChecker interface {
	VerifyAdminToken(credentialID string, version uint64, mac []byte) (deviceauth.Credential, bool)
}

type controllerContextKey struct{}

// ControllerFrom returns the controller credential that authorized the
// request. It is absent for requests admitted as local browser traffic.
func ControllerFrom(ctx context.Context) (deviceauth.Credential, bool) {
	credential, ok := ctx.Value(controllerContextKey{}).(deviceauth.Credential)
	return credential, ok
}

// RequireController admits two callers: a browser running on this computer,
// and a paired controller device reaching the relay from somewhere else.
// Everything else is refused, so a reader-role phone or an unauthenticated
// visitor can look at the status but never change how the relay is set up.
//
// The bearer token is derived from the credential secret, so revoking a
// credential invalidates every token derived from it at once.
func RequireController(devices CredentialChecker, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if localAdminRequest(r) {
			next.ServeHTTP(w, r)
			return
		}
		credential, ok := controllerFromRequest(r, devices)
		if !ok {
			writeAdminError(w, http.StatusForbidden, "controller_required",
				"只有本机浏览器或已配对的控制设备可以执行这个操作。")
			return
		}
		ctx := context.WithValue(r.Context(), controllerContextKey{}, credential)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// controllerFromRequest reads the bearer token and checks it against the
// device store. A token for a reader credential is not a controller.
func controllerFromRequest(r *http.Request, devices CredentialChecker) (deviceauth.Credential, bool) {
	if devices == nil {
		return deviceauth.Credential{}, false
	}
	header := r.Header.Get("Authorization")
	if len(header) < len("bearer ") || !strings.EqualFold(header[:len("bearer ")], "bearer ") {
		return deviceauth.Credential{}, false
	}
	parts := strings.Split(strings.TrimSpace(header[len("bearer "):]), ".")
	if len(parts) != 3 {
		return deviceauth.Credential{}, false
	}
	version, err := strconv.ParseUint(parts[1], 10, 64)
	if err != nil {
		return deviceauth.Credential{}, false
	}
	mac, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return deviceauth.Credential{}, false
	}
	return devices.VerifyAdminToken(parts[0], version, mac)
}

func writeAdminError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code, "message": message})
}
