package application

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medsoft-united-system/hl7-import-client/internal/adapters/connection"
	"github.com/medsoft-united-system/hl7-import-client/internal/adapters/settings"
	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
	"github.com/medsoft-united-system/hl7-import-client/internal/ports"
	"github.com/medsoft-united-system/hl7-import-client/internal/testsupport"
	"github.com/medsoft-united-system/hl7-import-client/internal/testsupport/fakehis"
)

func connectedService(t *testing.T) (*ConnectionService, *fakehis.Server, *settings.ProfileStore, *testsupport.MemoryCredentials) {
	t.Helper()
	server := fakehis.Start(t, fakehis.Config{})
	store := settings.NewProfileStore(filepath.Join(t.TempDir(), "profile.json"))
	keys := testsupport.NewMemoryCredentials()
	service := NewConnectionService(store, keys, connection.NewFactory())
	t.Cleanup(service.Invalidate)
	if err := service.Save(context.Background(), testsupport.Profile(t, server), server.APIKey()); err != nil {
		t.Fatal(err)
	}
	if err := service.Connect(context.Background()); err != nil {
		t.Fatal(err)
	}
	return service, server, store, keys
}

func TestConnectionRestoresProfileWithoutPersistingTokens(t *testing.T) {
	s, server, store, keys := connectedService(t)
	status := s.Snapshot()
	if !status.Report.Connected || !status.Report.HTTPS.OK || !status.Report.MLLP.OK {
		t.Fatal("both channels not checked")
	}
	if status.Report.HTTPS.Certificate.SHA256Fingerprint == "" || status.Report.MLLP.Certificate.SHA256Fingerprint == "" {
		t.Fatal("certificate metadata absent")
	}
	p, err := store.Load(context.Background())
	if err != nil || p.CredentialRef == "" {
		t.Fatal("profile not persisted")
	}
	restarted := NewConnectionService(store, keys, connection.NewFactory())
	defer restarted.Invalidate()
	if err = restarted.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	if restarted.Snapshot().Report.Connected {
		t.Fatal("restart incorrectly restored connected status")
	}
	if err = restarted.Connect(context.Background()); err != nil {
		t.Fatal(err)
	}
	if keys.Count() != 1 || server.Snapshot().CommittedPatients != 0 {
		t.Fatal("restart created a key or patient")
	}
}

func TestTamperedProfileCannotReuseKeyAtAnotherAddress(t *testing.T) {
	s, _, store, keys := connectedService(t)
	p := s.Snapshot().Profile
	other := fakehis.Start(t, fakehis.Config{})
	p.HTTPSURL = other.HTTPSURL()
	if err := store.Save(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	restarted := NewConnectionService(store, keys, connection.NewFactory())
	defer restarted.Invalidate()
	if err := restarted.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	err := restarted.Connect(context.Background())
	if err == nil || other.Snapshot().TokenRequests != 0 {
		t.Fatal("old key was sent to another address")
	}
}

func TestSaveNewKeyInvalidatesSessionWithoutAutomaticFallback(t *testing.T) {
	s, server, _, keys := connectedService(t)
	if err := s.Save(context.Background(), s.Snapshot().Profile, domain.NewCredential("replacement-invalid-key")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Access(context.Background()); err == nil {
		t.Fatal("old access remained usable")
	}
	if keys.Count() != 1 {
		t.Fatal("old Keychain reference not cleaned up")
	}
	before := server.Snapshot().TokenRequests
	if s.Connect(context.Background()) == nil || s.Snapshot().Report.Connected {
		t.Fatal("invalid key accepted")
	}
	if server.Snapshot().TokenRequests != before+1 {
		t.Fatal("connection retried or fell back")
	}
}

func TestRefreshRotatesAtomicallyAndFailureRequiresReconnect(t *testing.T) {
	s, server, _, _ := connectedService(t)
	old := s.session
	s.now = func() time.Time { return old.AccessTokenExpiresAt.Add(-10 * time.Second) }
	access, err := s.Access(context.Background())
	if err != nil || access.Value() == old.AccessToken.Value() || s.session.RefreshToken.Value() == old.RefreshToken.Value() {
		t.Fatal("refresh pair not replaced")
	}
	if server.Snapshot().RefreshRequests != 1 || server.Snapshot().TokenRequests != 1 {
		t.Fatal("unexpected fallback")
	}
	// Another explicit login rotates the fake session, invalidating this refresh.
	prepared, err := connection.NewFactory().Prepare(context.Background(), s.Snapshot().Profile)
	if err != nil {
		t.Fatal(err)
	}
	defer prepared.Auth.Close()
	if _, err = prepared.Auth.Token(context.Background(), server.APIKey()); err != nil {
		t.Fatal(err)
	}
	current := s.session
	s.now = func() time.Time { return current.AccessTokenExpiresAt.Add(-10 * time.Second) }
	if _, err = s.Access(context.Background()); err == nil {
		t.Fatal("revoked refresh accepted")
	}
	if !s.session.AccessToken.Empty() || s.Snapshot().Report.Connected {
		t.Fatal("failed refresh retained session")
	}
	before := server.Snapshot().TokenRequests
	if _, err = s.Access(context.Background()); err == nil || server.Snapshot().TokenRequests != before {
		t.Fatal("automatic API-key login after refresh failure")
	}
}

func TestHTTPSAndMLLPResultsRemainSeparate(t *testing.T) {
	server := fakehis.Start(t, fakehis.Config{})
	p := testsupport.Profile(t, server)
	other := testsupport.Profile(t, fakehis.Start(t, fakehis.Config{}))
	p.MLLPCAFile = other.MLLPCAFile
	s := NewConnectionService(settings.NewProfileStore(filepath.Join(t.TempDir(), "profile.json")), testsupport.NewMemoryCredentials(), connection.NewFactory())
	defer s.Invalidate()
	if err := s.Save(context.Background(), p, server.APIKey()); err != nil {
		t.Fatal(err)
	}
	if s.Connect(context.Background()) == nil {
		t.Fatal("untrusted MLLP accepted")
	}
	report := s.Snapshot().Report
	if !report.HTTPS.OK || report.MLLP.OK || !report.MLLP.Checked || report.Connected {
		t.Fatal("channel statuses collapsed")
	}
}

type failingProfileStore struct{ ports.ProfileStore }

func (f failingProfileStore) Save(context.Context, domain.ConnectionProfile) error {
	return errors.New("private storage detail")
}

func TestFailedSaveKeepsPreviousProfileAndRemovesCandidateKey(t *testing.T) {
	s, _, store, keys := connectedService(t)
	old := s.Snapshot().Profile
	s.profiles = failingProfileStore{store}
	err := s.Save(context.Background(), old, domain.NewCredential("another-key"))
	if err == nil || strings.Contains(err.Error(), "private") || keys.Count() != 1 {
		t.Fatal("failed save leaked detail or candidate key")
	}
	got, _ := store.Load(context.Background())
	if got != old {
		t.Fatal("failed save changed persisted profile")
	}
}

func TestProfileJSONContainsNoCredentials(t *testing.T) {
	server := fakehis.Start(t, fakehis.Config{})
	file := filepath.Join(t.TempDir(), "profile.json")
	s := NewConnectionService(settings.NewProfileStore(file), testsupport.NewMemoryCredentials(), connection.NewFactory())
	defer s.Invalidate()
	if err := s.Save(context.Background(), testsupport.Profile(t, server), server.APIKey()); err != nil {
		t.Fatal(err)
	}
	if err := s.Connect(context.Background()); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(file)
	for _, secret := range []string{server.APIKey().Value(), s.session.AccessToken.Value(), s.session.RefreshToken.Value()} {
		if strings.Contains(string(raw), secret) {
			t.Fatal("profile includes credentials")
		}
	}
}

func TestCosmeticProfileChangesReuseKeyButInvalidateSession(t *testing.T) {
	s, server, _, keys := connectedService(t)
	p := s.Snapshot().Profile
	p.Name = "Переименованная клиника"
	p.SourceTimeZone = "UTC"
	before := server.Snapshot().TokenRequests
	if err := s.Save(context.Background(), p, domain.Credential{}); err != nil {
		t.Fatal("unchanged destination unexpectedly required a new API key")
	}
	if keys.Count() != 1 || server.Snapshot().TokenRequests != before {
		t.Fatal("save replaced a key or performed automatic login")
	}
	if _, err := s.Access(context.Background()); err == nil {
		t.Fatal("profile change retained session")
	}
	if err := s.Connect(context.Background()); err != nil {
		t.Fatal(err)
	}
}
