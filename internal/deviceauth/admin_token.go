package deviceauth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strconv"
)

// AdminTokenLabel is a public domain separation label, not a secret. The
// credential secret stays the key; this label keeps the admin token derived
// from it distinct from every end-to-end encryption tag made with the same
// secret, so holding an admin token never reveals the encryption key.
const AdminTokenLabel = "herdr-admin-v1"

// ErrNotController reports that a credential may not drive the admin API.
var ErrNotController = errors.New("device credential is not a controller")

// DeriveAdminToken returns the admin bearer token for a controller
// credential. The token is derived on demand, so revoking the credential
// invalidates every token derived from it immediately.
func (s *Store) DeriveAdminToken(credentialID string, version uint64) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := s.credentialIndex(credentialID)
	if index < 0 {
		return "", ErrNotFound
	}
	record := s.state.Credentials[index]
	if record.Revoked {
		return "", ErrRevoked
	}
	if record.Version != version {
		return "", ErrNotFound
	}
	if record.Role != RoleController {
		return "", ErrNotController
	}
	secret, err := decodeStoredSecret(record.Secret)
	if err != nil {
		return "", err
	}
	defer clear(secret)
	mac := adminTokenMAC(secret, credentialID, version)
	return formatAdminToken(credentialID, version, mac), nil
}

// VerifyAdminToken checks a presented admin token and returns the credential
// it belongs to. A revoked credential, a stale version, a reader role, or a
// mismatched tag all fail.
func (s *Store) VerifyAdminToken(credentialID string, version uint64, mac []byte) (Credential, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := s.credentialIndex(credentialID)
	if index < 0 {
		return Credential{}, false
	}
	record := s.state.Credentials[index]
	if record.Revoked || record.Version != version || record.Role != RoleController {
		return Credential{}, false
	}
	secret, err := decodeStoredSecret(record.Secret)
	if err != nil {
		return Credential{}, false
	}
	defer clear(secret)
	want := adminTokenMAC(secret, credentialID, version)
	if !hmac.Equal(want, mac) {
		return Credential{}, false
	}
	return record.Credential, true
}

func adminTokenMAC(secret []byte, credentialID string, version uint64) []byte {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(AdminTokenLabel))
	mac.Write([]byte("|"))
	mac.Write([]byte(credentialID))
	mac.Write([]byte("|"))
	mac.Write([]byte(strconv.FormatUint(version, 10)))
	return mac.Sum(nil)
}

func formatAdminToken(credentialID string, version uint64, mac []byte) string {
	return credentialID + "." + strconv.FormatUint(version, 10) + "." + base64.RawURLEncoding.EncodeToString(mac)
}
