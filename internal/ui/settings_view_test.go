package ui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/medsoft-united-system/hl7-import-client/internal/adapters/connection"
	"github.com/medsoft-united-system/hl7-import-client/internal/adapters/settings"
	"github.com/medsoft-united-system/hl7-import-client/internal/application"
	"github.com/medsoft-united-system/hl7-import-client/internal/testsupport"
	"github.com/medsoft-united-system/hl7-import-client/internal/testsupport/fakehis"
)

func settingsFixture(t *testing.T, scenario fakehis.Scenario) (*connectionSettings, *application.ConnectionService, *fakehis.Server, chan func()) {
	t.Helper()
	app := test.NewApp()
	t.Cleanup(app.Quit)
	server := fakehis.Start(t, fakehis.Config{Scenario: scenario})
	service := application.NewConnectionService(settings.NewProfileStore(filepath.Join(t.TempDir(), "profile.json")), testsupport.NewMemoryCredentials(), connection.NewFactory())
	t.Cleanup(service.Invalidate)
	window := app.NewWindow("settings test")
	t.Cleanup(window.Close)
	events := make(chan func(), 2)
	view := newConnectionSettings(service, window, func(fn func()) { events <- fn })
	t.Cleanup(view.close)
	window.SetContent(view.root)
	window.Resize(fyne.NewSize(900, 600))
	window.Show()
	p := testsupport.Profile(t, server)
	for label, value := range map[string]string{"Название": p.Name, "HTTPS URL": p.HTTPSURL, "MLLP host": p.MLLPHost, "MLLP port": portText(p.MLLPPort), "CA HTTPS": p.HTTPSCAFile, "CA MLLP": p.MLLPCAFile, "Client certificate": p.ClientCertFile, "Private key": p.ClientKeyFile, "SourceTimeZone": p.SourceTimeZone} {
		view.fields[label].SetText(value)
	}
	view.key.SetText(server.APIKey().Value())
	return view, service, server, events
}

func finishSettingsOperation(t *testing.T, events <-chan func()) {
	t.Helper()
	select {
	case fn := <-events:
		fn()
	case <-time.After(3 * time.Second):
		t.Fatal("settings operation did not finish")
	}
}

func TestSettingsSaveAndTwoChannelDiagnostics(t *testing.T) {
	v, service, server, events := settingsFixture(t, fakehis.Accept)
	if !v.key.Password {
		t.Fatal("API key entry is not masked")
	}
	test.Tap(v.saveButton)
	if !v.saveButton.Disabled() || !v.fields["HTTPS URL"].Disabled() {
		t.Fatal("editing not locked during save")
	}
	finishSettingsOperation(t, events)
	if v.key.Text != "" || v.checkButton.Disabled() || service.Snapshot().Profile.CredentialRef == "" {
		t.Fatal("save did not clear key or enable check")
	}
	test.Tap(v.checkButton)
	finishSettingsOperation(t, events)
	if !service.Snapshot().Report.Connected || !strings.Contains(v.httpsStatus.Text, "подтверждено") || !strings.Contains(v.mllpStatus.Text, "подтверждено") {
		t.Fatal("connection diagnostics incomplete")
	}
	if !strings.Contains(v.message.Text, "Готово к импорту пациентов в HIS") || strings.Contains(v.message.Text, "демонстрацион") {
		t.Fatal("success misrepresents real import")
	}
	if v.message.Importance != widget.SuccessImportance {
		t.Fatal("overall status must turn green only after both channels succeed")
	}
	if !strings.Contains(v.httpsCertificate.Text, "SHA-256") || !strings.Contains(v.mllpCertificate.Text, "SHA-256") {
		t.Fatal("certificate diagnostics absent")
	}
	if strings.Contains(v.message.Text, server.APIKey().Value()) {
		t.Fatal("API key appeared in status")
	}
	v.fields["MLLP port"].SetText("2575")
	if service.Snapshot().Report.Connected || !v.checkButton.Disabled() {
		t.Fatal("draft edit retained connected status")
	}
	if v.message.Importance == widget.SuccessImportance {
		t.Fatal("edited profile still has a green status")
	}
}

func TestSettingsCancelStopsNetworkOperation(t *testing.T) {
	v, service, server, events := settingsFixture(t, fakehis.NoACK)
	test.Tap(v.saveButton)
	finishSettingsOperation(t, events)
	test.Tap(v.checkButton)
	deadline := time.Now().Add(2 * time.Second)
	for server.Snapshot().Messages == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if server.Snapshot().Messages != 1 {
		t.Fatal("probe not sent")
	}
	test.Tap(v.dialogCancel)
	finishSettingsOperation(t, events)
	if service.Snapshot().Report.Connected || v.saveButton.Disabled() || !strings.Contains(v.message.Text, "отменена") {
		t.Fatal("cancel left stale status or locked UI")
	}
	if v.message.Importance == widget.SuccessImportance {
		t.Fatal("canceled check has a green status")
	}
}

func TestSettingsInvalidPortDoesNotStartBackgroundIO(t *testing.T) {
	v, _, server, _ := settingsFixture(t, fakehis.Accept)
	v.fields["MLLP port"].SetText("not-a-port")
	test.Tap(v.saveButton)
	if server.Snapshot().TokenRequests != 0 || !strings.Contains(v.message.Text, "MLLP") {
		t.Fatal("invalid draft sent credentials")
	}
}
