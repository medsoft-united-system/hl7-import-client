package connection

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
	"github.com/medsoft-united-system/hl7-import-client/internal/testsupport"
	"github.com/medsoft-united-system/hl7-import-client/internal/testsupport/fakehis"
)

func TestRealHTTPSAndMLLPProbe(t *testing.T) {
	s := fakehis.Start(t, fakehis.Config{})
	p := testsupport.Profile(t, s)
	prepared, err := NewFactory().Prepare(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	first, err := prepared.Auth.Token(context.Background(), s.APIKey())
	if err != nil {
		t.Fatal(err)
	}
	identity, err := prepared.Auth.TestConnection(context.Background(), first.AccessToken)
	if err != nil || identity.Role != "HL7Import" {
		t.Fatal("HTTPS identity not checked")
	}
	cert := prepared.Auth.Certificate()
	if cert.SHA256Fingerprint == "" || len(cert.IPAddresses) == 0 {
		t.Fatal("HTTPS certificate metadata missing")
	}
	peer, err := prepared.MLLP.Probe(context.Background(), first.AccessToken)
	if err != nil || peer.SHA256Fingerprint == "" {
		t.Fatal("mTLS probe failed")
	}
	if s.Snapshot().CommittedPatients != 0 {
		t.Fatal("probe imported a patient")
	}
	rotated, err := prepared.Auth.Refresh(context.Background(), first.RefreshToken)
	if err != nil || rotated.AccessToken.Value() == first.AccessToken.Value() {
		t.Fatal("refresh did not rotate")
	}
	_, err = prepared.Auth.TestConnection(context.Background(), first.AccessToken)
	var failure domain.ConnectionError
	if !errors.As(err, &failure) || failure.Code != domain.Unauthorized {
		t.Fatal("old access accepted")
	}
}

func TestProfileRejectsPrivateKeyPermissionsAndMismatchedPair(t *testing.T) {
	s := fakehis.Start(t, fakehis.Config{})
	p := testsupport.Profile(t, s)
	if err := os.Chmod(p.ClientKeyFile, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := NewFactory().Prepare(context.Background(), p); err == nil {
		t.Fatal("world-readable key accepted")
	}
	if err := os.Chmod(p.ClientKeyFile, 0600); err != nil {
		t.Fatal(err)
	}
	other := testsupport.Profile(t, fakehis.Start(t, fakehis.Config{}))
	p.ClientKeyFile = other.ClientKeyFile
	if _, err := NewFactory().Prepare(context.Background(), p); err == nil {
		t.Fatal("mismatched key accepted")
	}
}

func TestProbeRejectsBadACKAndTimeout(t *testing.T) {
	for _, scenario := range []fakehis.Scenario{fakehis.WrongCorrelation, fakehis.InvalidResult, fakehis.RejectAccess, fakehis.NoACK} {
		s := fakehis.Start(t, fakehis.Config{Scenario: scenario})
		prepared, err := NewFactory().Prepare(context.Background(), testsupport.Profile(t, s))
		if err != nil {
			t.Fatal(err)
		}
		session, err := prepared.Auth.Token(context.Background(), s.APIKey())
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		_, err = prepared.MLLP.Probe(ctx, session.AccessToken)
		cancel()
		if err == nil {
			t.Fatal("bad probe accepted")
		}
	}
}

func TestCAFileAllowsTrailingWhitespace(t *testing.T) {
	s := fakehis.Start(t, fakehis.Config{})
	p := testsupport.Profile(t, s)
	raw, err := os.ReadFile(p.HTTPSCAFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.HTTPSCAFile, append(raw, []byte("\n \t\n")...), 0600); err != nil {
		t.Fatal(err)
	}
	prepared, err := NewFactory().Prepare(context.Background(), p)
	if err != nil {
		t.Fatal("valid PEM with trailing whitespace rejected")
	}
	defer prepared.Auth.Close()
	if _, err := prepared.Auth.Token(context.Background(), s.APIKey()); err != nil {
		t.Fatal(err)
	}
}
