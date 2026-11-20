package ui

import (
	"context"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"github.com/medsoft-united-system/hl7-import-client/internal/adapters/fake"
	"github.com/medsoft-united-system/hl7-import-client/internal/adapters/xmlimport"
	"github.com/medsoft-united-system/hl7-import-client/internal/application"
	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
	"strings"
	"testing"
	"time"
)

func TestBatchUIValidateImportJournalAndNew(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()
	w := app.NewWindow("batch")
	defer w.Close()
	batch := application.NewBatchService(xmlimport.FileReader{}, fake.NewImporter())
	events := make(chan func(), 256)
	locked := false
	opened := false
	v := newBatchView(batch, w, func() application.ConnectionSnapshot {
		return application.ConnectionSnapshot{Profile: domain.ConnectionProfile{SourceTimeZone: "Europe/Moscow"}, Report: application.ConnectionReport{Connected: true}}
	}, func(fn func()) { events <- fn }, func(b bool) { locked = b }, func() { opened = true })
	defer v.close()
	w.SetContent(v.root)
	w.Resize(fyne.NewSize(900, 600))
	w.Show()
	v.selectFile("../../tests/fixtures/lab4/patients.xml")
	finish := func() {
		t.Helper()
		deadline := time.After(6 * time.Second)
		for v.busy {
			select {
			case fn := <-events:
				fn()
			case <-deadline:
				t.Fatal("UI operation stalled")
			}
		}
	}
	test.Tap(v.verifyButton)
	if !locked || !v.startButton.Disabled() {
		t.Fatal("verify did not lock controls")
	}
	finish()
	if len(batch.Snapshot().Rows) != 50 || locked {
		t.Fatal("preview not loaded")
	}
	test.Tap(v.startButton)
	finish()
	if batch.Snapshot().Accepted != 50 || v.progress.Value != 1 {
		t.Fatal("UI did not import all rows")
	}
	test.Tap(v.journalButton)
	if !opened {
		t.Fatal("journal not opened")
	}
	test.Tap(v.newButton)
	if batch.Snapshot().Total != 0 || len(batch.Journal()) != 50 {
		t.Fatal("reset lost history")
	}
}

type journalPreviewImporter struct{}

func (journalPreviewImporter) ImportPatient(context.Context, domain.Patient) (domain.ImportResult, error) {
	return domain.ImportResult{Status: domain.ImportAccepted, RequestHL7: "MSH|request\nUAC|[скрыто]\nPID|demo", ResponseHL7: "MSH|ack\nMSA|AA|request|uuid"}, nil
}
func TestJournalDisplaysRequestAndACK(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()
	service := application.NewBatchService(xmlimport.FileReader{}, journalPreviewImporter{})
	if e := service.Prepare(context.Background(), "../../examples/demo/01-success.xml", "Europe/Moscow"); e != nil {
		t.Fatal(e)
	}
	if e := service.Run(context.Background(), func() {}); e != nil {
		t.Fatal(e)
	}
	journal := newBatchJournal(service)
	text := visibleText(journal.root)
	for _, want := range []string{"HL7-запрос", "HL7-ответ", "MSH|request", "MSA|AA|request|uuid", "UAC|[скрыто]"} {
		if !strings.Contains(text, want) {
			t.Fatalf("journal missing %q", want)
		}
	}
}
