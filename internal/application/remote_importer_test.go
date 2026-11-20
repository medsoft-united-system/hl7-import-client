package application

import (
	"context"
	"github.com/medsoft-united-system/hl7-import-client/internal/adapters/connection"
	"github.com/medsoft-united-system/hl7-import-client/internal/adapters/hl7"
	"github.com/medsoft-united-system/hl7-import-client/internal/adapters/settings"
	"github.com/medsoft-united-system/hl7-import-client/internal/adapters/xmlimport"
	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
	"github.com/medsoft-united-system/hl7-import-client/internal/testsupport"
	"github.com/medsoft-united-system/hl7-import-client/internal/testsupport/fakehis"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func remote(t *testing.T, scenario fakehis.Scenario) (*RemoteImporter, *fakehis.Server, []domain.Patient) {
	t.Helper()
	server := fakehis.Start(t, fakehis.Config{TrackPatients: true, FragmentReply: true})
	service := NewConnectionService(settings.NewProfileStore(filepath.Join(t.TempDir(), "profile.json")), testsupport.NewMemoryCredentials(), connection.NewFactory())
	t.Cleanup(service.Invalidate)
	if e := service.Save(context.Background(), testsupport.Profile(t, server), server.APIKey()); e != nil {
		t.Fatal(e)
	}
	if e := service.Connect(context.Background()); e != nil {
		t.Fatal(e)
	}
	f, e := os.Open("../../tests/fixtures/lab4/patients.xml")
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	p, e := xmlimport.Parse(context.Background(), f, "Europe/Moscow")
	if e != nil {
		t.Fatal(e)
	}
	server.SetScenario(scenario)
	return NewRemoteImporter(service, hl7.NewCodec()), server, p
}
func TestFullXMLThroughRealMTLSAndRepeat(t *testing.T) {
	r, server, patients := remote(t, fakehis.Accept)
	for _, p := range patients {
		v, e := r.ImportPatient(context.Background(), p)
		if e != nil || v.Status != domain.ImportAccepted || v.PatientID == "" || v.ACKCode != "AA" {
			t.Fatal("full import failed")
		}
	}
	if server.Snapshot().CommittedPatients != 50 {
		t.Fatal("not 50 commits")
	}
	for _, p := range patients {
		v, e := r.ImportPatient(context.Background(), p)
		if e != nil || v.Status != domain.ImportDuplicate {
			t.Fatal("repeat not duplicate")
		}
	}
	if server.Snapshot().CommittedPatients != 50 {
		t.Fatal("repeat wrote patients")
	}
}
func TestUnknownOutcomeNeverRetriesAndMasksErrors(t *testing.T) {
	for _, scenario := range []fakehis.Scenario{fakehis.WrongCorrelation, fakehis.InvalidResult} {
		r, server, p := remote(t, scenario)
		before := server.Snapshot().Messages
		v, e := r.ImportPatient(context.Background(), p[0])
		if e == nil || v.Status != domain.ImportUnknown || server.Snapshot().Messages != before+1 {
			t.Fatal("invalid ACK lost unknown or retried")
		}
		if strings.Contains(v.Message, server.APIKey().Value()) {
			t.Fatal("secret in diagnostics")
		}
	}
}
func TestCancelAfterWriteIsUnknown(t *testing.T) {
	r, server, p := remote(t, fakehis.Accept)
	server.NoACKForNextPatient()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	v, e := r.ImportPatient(ctx, p[0])
	if e == nil || v.Status != domain.ImportUnknown {
		t.Fatal("timeout after commit must be unknown")
	}
	if server.Snapshot().CommittedPatients != 1 {
		t.Fatal("not committed exactly once")
	}
}

func TestAuthRejectionClearsConnectionStatus(t *testing.T) {
	r, server, p := remote(t, fakehis.Accept)
	server.SetScenario(fakehis.RejectAccess)
	result, e := r.ImportPatient(context.Background(), p[0])
	if e == nil || result.Status != domain.ImportRejected {
		t.Fatal("auth rejection lost")
	}
	if r.connections.Snapshot().Report.Connected {
		t.Fatal("auth rejection retained connected status")
	}
}

func TestActualExchangePreviewsReachImportResult(t *testing.T) {
	r, _, patients := remote(t, fakehis.Accept)
	result, e := r.ImportPatient(context.Background(), patients[0])
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(result.RequestHL7, "MSH|") || !strings.Contains(result.RequestHL7, "UAC|") || !strings.Contains(result.ResponseHL7, "MSA|AA|") {
		t.Fatal("exchange text missing from result")
	}
	if strings.Contains(result.RequestHL7, r.connections.session.AccessToken.Value()) {
		t.Fatal("access leaked into preview")
	}
}
