package settings

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
)

func TestProfileFileIsPrivateAndRoundTrips(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config", "profile.json")
	store := NewProfileStore(file)
	p := domain.ConnectionProfile{Name: "Clinic", HTTPSURL: "https://localhost:5201", CredentialRef: "opaque-reference"}
	if err := store.Save(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	got, err := store.Load(context.Background())
	if err != nil || got != p {
		t.Fatal("profile did not round trip")
	}
	info, _ := os.Stat(file)
	if info.Mode().Perm() != 0600 {
		t.Fatal("profile permissions are not private")
	}
	raw, _ := os.ReadFile(file)
	if strings.Contains(string(raw), "apiKey") || strings.Contains(string(raw), "accessToken") {
		t.Fatal("profile schema includes secrets")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if store.Save(ctx, domain.ConnectionProfile{Name: "changed"}) == nil {
		t.Fatal("canceled save succeeded")
	}
	got, err = store.Load(context.Background())
	if err != nil || got != p {
		t.Fatal("canceled save changed profile")
	}
}

func TestMalformedProfileDoesNotExposeInput(t *testing.T) {
	file := filepath.Join(t.TempDir(), "profile.json")
	if err := os.WriteFile(file, []byte(`{"apiKey":"private-test-only"}`), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := NewProfileStore(file).Load(context.Background())
	if err == nil || strings.Contains(err.Error(), "private-test-only") {
		t.Fatal("malformed profile accepted or reflected")
	}
}
