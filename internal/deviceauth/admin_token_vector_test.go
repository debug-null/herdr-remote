package deviceauth

import (
	"encoding/base64"
	"testing"
)

// TestAdminTokenMatchesTheSharedVector pins the derivation to the vector the
// browser side uses. The key is written as bytes so no base64 text can be
// rewritten by a tool, and the expected tag is written the same way.
func TestAdminTokenMatchesTheSharedVector(t *testing.T) {
	key := make([]byte, 32)
	for index := range key {
		key[index] = byte(index + 1)
	}
	secret := base64.RawURLEncoding.EncodeToString(key)
	want := []byte{
		138, 68, 235, 75, 207, 156, 57, 172, 36, 234, 2, 240, 69, 151, 40, 182,
		221, 122, 116, 63, 130, 219, 237, 114, 181, 66, 207, 183, 182, 62, 222, 62,
	}
	mac := adminTokenMAC(key, "cred_test_1", 3)
	if len(mac) != len(want) {
		t.Fatalf("tag length: want %d, got %d", len(want), len(mac))
	}
	for index := range want {
		if mac[index] != want[index] {
			t.Fatalf("tag byte %d: want %d, got %d", index, want[index], mac[index])
		}
	}
	if got := formatAdminToken("cred_test_1", 3, mac); got != "cred_test_1.3."+base64.RawURLEncoding.EncodeToString(want) {
		t.Fatalf("token shape: %q", got)
	}
	if secret == "" {
		t.Fatal("unreachable")
	}
}
