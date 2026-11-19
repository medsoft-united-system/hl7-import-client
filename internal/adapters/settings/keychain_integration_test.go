//go:build darwin

package settings

import (
	"context"
	"crypto/rand"
	"os"
	"testing"

	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
)

func TestNativeKeychainRoundTrip(t *testing.T) {
	if os.Getenv("HL7_TEST_NATIVE_KEYCHAIN") != "1" {
		t.Skip("explicit opt-in for a synthetic item in the user Keychain")
	}
	store := NewKeychainStore()
	ref := "key-" + rand.Text()
	ctx := context.Background()
	want := domain.StoredCredential{Binding: "synthetic-test-binding", Key: domain.NewCredential("synthetic-test-key-" + rand.Text())}
	if err := store.Put(ctx, ref, want); err != nil {
		t.Fatal("cannot add synthetic Keychain item")
	}
	t.Cleanup(func() {
		if store.Delete(context.Background(), ref) != nil {
			t.Error("cannot delete synthetic Keychain item")
		}
	})
	got, err := store.Get(ctx, ref)
	if err != nil || got.Binding != want.Binding || got.Key.Value() != want.Key.Value() {
		t.Fatal("native Keychain round trip failed")
	}
}
