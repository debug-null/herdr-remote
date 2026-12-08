package deviceauth

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/0cv/herdr-mobile-relay/internal/transport"
)

// pairInvitation redeems an invitation the way the relay does during the
// end-to-end encryption handshake, and returns the resulting credential.
func pairInvitation(t *testing.T, store *Store, role Role) (Credential, []byte) {
	t.Helper()
	invitation, err := store.CreateInvitation("桌面", role, "zh-CN")
	if err != nil {
		t.Fatalf("create invitation: %v", err)
	}
	selector := transport.E2EEAuthSelector{
		Kind:    transport.E2EEAuthInvitation,
		ID:      invitation.InvitationID,
		Version: invitation.Version,
		Locale:  "zh-CN",
	}
	if _, err := store.ResolveE2EESecret(context.Background(), selector); err != nil {
		t.Fatalf("resolve invitation secret: %v", err)
	}
	result, err := store.CompleteE2EEAuth(context.Background(), selector, true)
	if err != nil {
		t.Fatalf("complete pairing: %v", err)
	}
	credential := Credential{
		DeviceID:     result.Identity.DeviceID,
		CredentialID: result.Identity.CredentialID,
		Name:         invitation.Name,
		Role:         Role(result.Identity.Role),
		Locale:       result.Identity.Locale,
		Version:      result.Identity.CredentialVersion,
	}
	return credential, result.CredentialSecret
}

func TestDeriveAndVerifyAdminToken(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	credential, _ := pairInvitation(t, store, RoleController)
	token, err := store.DeriveAdminToken(credential.CredentialID, credential.Version)
	if err != nil {
		t.Fatalf("derive token: %v", err)
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("token shape: %q", token)
	}
	if parts[0] != credential.CredentialID {
		t.Fatalf("token carries %q, want %q", parts[0], credential.CredentialID)
	}
	mac, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatalf("decode mac: %v", err)
	}
	resolved, ok := store.VerifyAdminToken(parts[0], credential.Version, mac)
	if !ok {
		t.Fatal("verify: refused a token it issued")
	}
	if resolved.CredentialID != credential.CredentialID {
		t.Fatalf("verified wrong credential: %q", resolved.CredentialID)
	}
}

func TestAdminTokenIsBoundToTheCredentialVersion(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	credential, _ := pairInvitation(t, store, RoleController)
	token, err := store.DeriveAdminToken(credential.CredentialID, credential.Version)
	if err != nil {
		t.Fatalf("derive token: %v", err)
	}
	parts := strings.Split(token, ".")
	mac, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatalf("decode mac: %v", err)
	}
	if _, ok := store.VerifyAdminToken(parts[0], credential.Version+1, mac); ok {
		t.Fatal("verify: accepted a token for another version")
	}
}

func TestAdminTokenRejectsATamperedTag(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	credential, _ := pairInvitation(t, store, RoleController)
	token, err := store.DeriveAdminToken(credential.CredentialID, credential.Version)
	if err != nil {
		t.Fatalf("derive token: %v", err)
	}
	parts := strings.Split(token, ".")
	mac, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatalf("decode mac: %v", err)
	}
	mac[0] ^= 0xff
	if _, ok := store.VerifyAdminToken(parts[0], credential.Version, mac); ok {
		t.Fatal("verify: accepted a tampered tag")
	}
}

func TestReaderCredentialsGetNoAdminToken(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	credential, _ := pairInvitation(t, store, RoleReader)
	if _, err := store.DeriveAdminToken(credential.CredentialID, credential.Version); err == nil {
		t.Fatal("derive: a reader credential must not get an admin token")
	}
}

func TestRevokedCredentialsLoseTheirToken(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	credential, _ := pairInvitation(t, store, RoleController)
	token, err := store.DeriveAdminToken(credential.CredentialID, credential.Version)
	if err != nil {
		t.Fatalf("derive token: %v", err)
	}
	parts := strings.Split(token, ".")
	mac, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatalf("decode mac: %v", err)
	}
	// The store keeps the last controller alive, so a second one has to
	// exist before the first can be revoked.
	spare, _ := pairInvitation(t, store, RoleController)
	if _, err := store.RevokeCredential(credential.CredentialID); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if _, ok := store.VerifyAdminToken(parts[0], credential.Version, mac); ok {
		t.Fatal("verify: a revoked credential still holds a working token")
	}
	if _, err := store.DeriveAdminToken(credential.CredentialID, credential.Version); err == nil {
		t.Fatal("derive: a revoked credential must not get a new token")
	}
	if _, err := store.DeriveAdminToken(spare.CredentialID, spare.Version); err != nil {
		t.Fatalf("derive: the remaining controller lost its token: %v", err)
	}
}
