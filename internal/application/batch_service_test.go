package application

import (
	"context"
	"github.com/medsoft-united-system/hl7-import-client/internal/adapters/xmlimport"
	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
	"github.com/medsoft-united-system/hl7-import-client/internal/testsupport/fakehis"
	"testing"
)

func TestBatchFullRepeatAndNewKeepJournal(t *testing.T) {
	r, _, _ := remote(t, fakehis.Accept)
	b := NewBatchService(xmlimport.FileReader{}, r)
	for run := 0; run < 2; run++ {
		if e := b.Prepare(context.Background(), "../../tests/fixtures/lab4/patients.xml", "Europe/Moscow"); e != nil {
			t.Fatal(e)
		}
		if e := b.Run(context.Background(), func() {}); e != nil {
			t.Fatal(e)
		}
		v := b.Snapshot()
		if v.Total != 50 || v.Processed != 50 || v.Errors != 0 {
			t.Fatal("wrong totals")
		}
		if run == 0 && v.Accepted != 50 || run == 1 && v.Duplicates != 50 {
			t.Fatal("wrong acceptance/duplicate totals")
		}
		b.Reset()
	}
	if len(b.Journal()) != 100 {
		t.Fatal("new batch lost journal")
	}
}
func TestBatchStopsAtUnknownAndPreservesRemaining(t *testing.T) {
	r, server, _ := remote(t, fakehis.Accept)
	server.SetScenario(fakehis.WrongCorrelation)
	b := NewBatchService(xmlimport.FileReader{}, r)
	if e := b.Prepare(context.Background(), "../../tests/fixtures/lab4/patients.xml", "Europe/Moscow"); e != nil {
		t.Fatal(e)
	}
	if b.Run(context.Background(), func() {}) == nil {
		t.Fatal("bad ACK did not stop batch")
	}
	v := b.Snapshot()
	if v.Unknown != 1 || v.NotSent != 49 || len(b.Journal()) != 50 {
		t.Fatal("inaccurate outcomes")
	}
	if v.Rows[0].Result.Status != domain.ImportUnknown {
		t.Fatal("outcome lost")
	}
}

func TestCanceledBatchCannotAccidentallyRunAgain(t *testing.T) {
	r, _, _ := remote(t, fakehis.Accept)
	b := NewBatchService(xmlimport.FileReader{}, r)
	if e := b.Prepare(context.Background(), "../../tests/fixtures/lab4/patients.xml", "Europe/Moscow"); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if b.Run(ctx, func() {}) == nil {
		t.Fatal("cancellation ignored")
	}
	if b.Run(context.Background(), func() {}) == nil {
		t.Fatal("ended batch restarted without explicit new/validation")
	}
	if len(b.Journal()) != 50 {
		t.Fatal("duplicate journal rows")
	}
}

type mixedImporter struct{ calls int }

func (m *mixedImporter) ImportPatient(ctx context.Context, p domain.Patient) (domain.ImportResult, error) {
	m.calls++
	switch m.calls {
	case 1:
		return domain.ImportResult{Status: domain.ImportAccepted, PatientID: "10000000-0000-4000-8000-000000000001", ACKCode: "AA"}, nil
	case 2:
		return domain.ImportResult{Status: domain.ImportDuplicate, ACKCode: "AE"}, nil
	case 3:
		return domain.ImportResult{Status: domain.ImportRejected, ACKCode: "AE"}, nil
	default:
		return domain.ImportResult{Status: domain.ImportUnknown}, domain.ConnectionError{Code: domain.NetworkFailure}
	}
}
func TestMixedBatchPreservesAllOutcomes(t *testing.T) {
	importer := &mixedImporter{}
	b := NewBatchService(xmlimport.FileReader{}, importer)
	if e := b.Prepare(context.Background(), "../../tests/fixtures/lab4/patients.xml", "Europe/Moscow"); e != nil {
		t.Fatal(e)
	}
	if b.Run(context.Background(), func() {}) == nil {
		t.Fatal("system error ignored")
	}
	v := b.Snapshot()
	if v.Accepted != 1 || v.Duplicates != 1 || v.Errors != 1 || v.Unknown != 1 || v.NotSent != 46 || v.Processed != 4 || importer.calls != 4 || len(b.Journal()) != 50 {
		t.Fatal("mixed outcomes collapsed")
	}
}
