package ui

import (
	"context"
	"errors"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/medsoft-united-system/hl7-import-client/internal/adapters/fake"
	"github.com/medsoft-united-system/hl7-import-client/internal/application"
	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
)

func demoPatient() domain.Patient {
	return domain.Patient{ExternalPatientID: "000042", FirstName: "Иван", LastName: "Учебный", Sex: domain.SexMale, BirthDate: "2000-01-15"}
}

func TestWindowImportAndJournal(t *testing.T) {
	app := test.NewApp()
	t.Cleanup(app.Quit)
	service := application.NewImportService(fake.NewImporter())
	window := NewWindow(app, service, demoPatient(), nil)
	window.Show()
	t.Cleanup(window.Close)
	tabs := window.Content().(*container.AppTabs)
	if len(tabs.Items) != 3 {
		t.Fatal("expected import, settings and journal tabs")
	}
	journal := tab(t, tabs, "Журнал")
	if !strings.Contains(visibleText(journal.Content), "Попыток импорта пока нет") {
		t.Fatal("empty journal is unclear")
	}
	importTab := tab(t, tabs, "Импорт")
	button := buttonByText(t, importTab.Content, "Импортировать тестового пациента")
	for range 2 {
		test.Tap(button)
	}
	attempts := service.Attempts()
	if len(attempts) != 2 || attempts[0].Result.Status != domain.ImportAccepted || attempts[1].Result.Status != domain.ImportDuplicate {
		t.Fatal("UI did not execute the import service twice")
	}
	tabs.Select(journal)
	refresh := buttonByText(t, journal.Content, "Обновить журнал")
	test.Tap(refresh)
	text := visibleText(journal.Content)
	for _, want := range []string{"000042", "accepted", "duplicate", attempts[0].Result.PatientID, attempts[0].FinishedAt.Format("02.01.2006 15:04:05 UTC")} {
		if !strings.Contains(text, want) {
			t.Fatalf("journal omitted %q", want)
		}
	}
	test.Tap(refresh)
	if len(service.Attempts()) != 2 {
		t.Fatal("refresh performed another import")
	}
}

type outcomeImporter struct {
	result domain.ImportResult
	err    error
	calls  int
}

func (i *outcomeImporter) ImportPatient(context.Context, domain.Patient) (domain.ImportResult, error) {
	i.calls++
	return i.result, i.err
}

func TestImportViewPreservesErrorOutcome(t *testing.T) {
	for _, tc := range []struct {
		status domain.ImportStatus
		want   string
	}{
		{domain.ImportUnknown, "Исход неизвестен"},
		{domain.ImportNotSent, "Не отправлен"},
	} {
		t.Run(string(tc.status), func(t *testing.T) {
			app := test.NewApp()
			t.Cleanup(app.Quit)
			importer := &outcomeImporter{result: domain.ImportResult{Status: tc.status}, err: errors.New("SECRET-TEST-ONLY raw transport error")}
			view := newImportView(importer, demoPatient())
			test.Tap(buttonByText(t, view, "Импортировать тестового пациента"))
			text := visibleText(view)
			if !strings.Contains(text, tc.want) || strings.Contains(text, "SECRET-TEST-ONLY") || importer.calls != 1 {
				t.Fatal("UI hid the delivery outcome, exposed raw error or repeated the operation")
			}
		})
	}
}

func tab(t *testing.T, tabs *container.AppTabs, name string) *container.TabItem {
	t.Helper()
	for _, item := range tabs.Items {
		if item.Text == name {
			return item
		}
	}
	t.Fatalf("tab %q missing", name)
	return nil
}

func buttonByText(t *testing.T, root fyne.CanvasObject, name string) *widget.Button {
	t.Helper()
	for _, object := range test.LaidOutObjects(root) {
		if button, ok := object.(*widget.Button); ok && button.Text == name {
			return button
		}
	}
	t.Fatalf("button %q missing", name)
	return nil
}

func visibleText(root fyne.CanvasObject) string {
	var parts []string
	for _, object := range test.LaidOutObjects(root) {
		if label, ok := object.(*widget.Label); ok {
			parts = append(parts, label.Text)
		}
	}
	return strings.Join(parts, "\n")
}
