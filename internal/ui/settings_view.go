package ui

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/medsoft-united-system/hl7-import-client/internal/application"
	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
	"github.com/medsoft-united-system/hl7-import-client/internal/ports"
)

type ConnectionController interface {
	Save(context.Context, domain.ConnectionProfile, domain.Credential) error
	Connect(context.Context) error
	Snapshot() application.ConnectionSnapshot
	Invalidate()
}

type connectionSettings struct {
	controller                                                          ConnectionController
	window                                                              fyne.Window
	dispatch                                                            func(func())
	root                                                                fyne.CanvasObject
	fields                                                              map[string]*widget.Entry
	key                                                                 *widget.Entry
	saveButton, checkButton, cancelButton                               *widget.Button
	dialogCancel                                                        *widget.Button
	message, httpsStatus, mllpStatus, httpsCertificate, mllpCertificate *widget.Label
	pickers                                                             []*widget.Button
	busy, dirty, loading                                                bool
	closed                                                              atomic.Bool
	cancel                                                              context.CancelFunc
}

func newConnectionSettings(controller ConnectionController, window fyne.Window, dispatch func(func())) *connectionSettings {
	v := &connectionSettings{controller: controller, window: window, dispatch: dispatch, fields: make(map[string]*widget.Entry)}
	if controller == nil {
		v.root = widget.NewLabel("Настройки подключения недоступны.")
		return v
	}
	v.message = widget.NewLabel("Сохраните профиль, затем проверьте HTTPS и MLLP.")
	v.message.Wrapping = fyne.TextWrapWord
	v.key = widget.NewPasswordEntry()
	v.key.SetPlaceHolder("Оставьте пустым для сохранённого профиля")
	form := widget.NewForm()
	for _, name := range []string{"Название", "HTTPS URL", "MLLP host", "MLLP port", "CA HTTPS", "CA MLLP", "Client certificate", "Private key", "SourceTimeZone"} {
		entry := widget.NewEntry()
		entry.SetPlaceHolder(name)
		v.fields[name] = entry
		var content fyne.CanvasObject = entry
		if isFileField(name) {
			picker := widget.NewButton("Выбрать", func() { v.chooseFile(entry) })
			v.pickers = append(v.pickers, picker)
			content = container.NewBorder(nil, nil, nil, picker, entry)
		}
		form.Append(name, content)
	}
	form.Append("API key", v.key)
	v.saveButton = widget.NewButton("Сохранить профиль", v.save)
	v.checkButton = widget.NewButton("Проверить подключение", v.check)
	v.cancelButton = widget.NewButton("Остановить проверку", v.stop)
	v.dialogCancel = widget.NewButton("Остановить проверку", v.stop)
	v.httpsStatus = widget.NewLabel("")
	v.mllpStatus = widget.NewLabel("")
	v.httpsCertificate = widget.NewLabel("")
	v.mllpCertificate = widget.NewLabel("")
	v.httpsCertificate.Wrapping = fyne.TextWrapWord
	v.mllpCertificate.Wrapping = fyne.TextWrapWord
	v.fill(controller.Snapshot().Profile)
	v.dirty = controller.Snapshot().Profile.CredentialRef == ""
	for _, entry := range v.fields {
		entry.OnChanged = func(string) { v.changed() }
	}
	v.key.OnChanged = func(string) { v.changed() }
	v.root = container.NewBorder(container.NewVBox(v.message, container.NewHBox(v.saveButton, v.checkButton, v.cancelButton)), nil, nil, nil, container.NewVScroll(form))
	v.controls()
	v.renderReport(controller.Snapshot().Report)
	return v
}

func isFileField(name string) bool {
	return name == "CA HTTPS" || name == "CA MLLP" || name == "Client certificate" || name == "Private key"
}
func portText(port int) string { return strconv.Itoa(port) }

func (v *connectionSettings) fill(p domain.ConnectionProfile) {
	v.loading = true
	defer func() { v.loading = false }()
	values := map[string]string{"Название": p.Name, "HTTPS URL": p.HTTPSURL, "MLLP host": p.MLLPHost, "MLLP port": portText(p.MLLPPort), "CA HTTPS": p.HTTPSCAFile, "CA MLLP": p.MLLPCAFile, "Client certificate": p.ClientCertFile, "Private key": p.ClientKeyFile, "SourceTimeZone": p.SourceTimeZone}
	for name, value := range values {
		v.fields[name].SetText(value)
	}
	v.key.SetText("")
}
func (v *connectionSettings) profile() (domain.ConnectionProfile, error) {
	port, err := strconv.Atoi(strings.TrimSpace(v.fields["MLLP port"].Text))
	if err != nil {
		return domain.ConnectionProfile{}, domain.ConnectionError{Code: domain.InvalidProfile, Field: "MLLP port"}
	}
	return domain.ConnectionProfile{Name: v.fields["Название"].Text, HTTPSURL: v.fields["HTTPS URL"].Text, MLLPHost: v.fields["MLLP host"].Text, MLLPPort: port, HTTPSCAFile: v.fields["CA HTTPS"].Text, MLLPCAFile: v.fields["CA MLLP"].Text, ClientCertFile: v.fields["Client certificate"].Text, ClientKeyFile: v.fields["Private key"].Text, SourceTimeZone: v.fields["SourceTimeZone"].Text}, nil
}
func (v *connectionSettings) changed() {
	if v.loading {
		return
	}
	v.controller.Invalidate()
	v.dirty = true
	v.setMessage("Настройки изменены. Сохраните профиль перед проверкой.", widget.WarningImportance)
	v.renderReport(application.ConnectionReport{})
	v.controls()
}
func (v *connectionSettings) controls() {
	for _, entry := range v.fields {
		if v.busy {
			entry.Disable()
		} else {
			entry.Enable()
		}
	}
	if v.busy {
		v.key.Disable()
		v.saveButton.Disable()
		v.checkButton.Disable()
		v.cancelButton.Enable()
	} else {
		v.key.Enable()
		v.saveButton.Enable()
		v.cancelButton.Disable()
		if v.dirty || v.controller.Snapshot().Profile.CredentialRef == "" {
			v.checkButton.Disable()
		} else {
			v.checkButton.Enable()
		}
	}
	for _, button := range v.pickers {
		if v.busy {
			button.Disable()
		} else {
			button.Enable()
		}
	}
	if v.busy {
		v.dialogCancel.Enable()
	} else {
		v.dialogCancel.Disable()
	}
}

func settingsErrorText(err error) string {
	if err == nil {
		return ""
	}
	var known domain.ConnectionError
	if errors.As(err, &known) {
		return known.Error()
	}
	return "Не удалось выполнить операцию настроек."
}
func (v *connectionSettings) setMessage(text string, importance widget.Importance) {
	v.message.Importance = importance
	v.message.SetText(text)
}
func (v *connectionSettings) showError(err error) {
	importance := widget.DangerImportance
	var known domain.ConnectionError
	if errors.As(err, &known) && known.Code == domain.OperationCanceled {
		importance = widget.WarningImportance
	}
	v.setMessage(settingsErrorText(err), importance)
}
func (v *connectionSettings) save() {
	if v.busy {
		return
	}
	p, err := v.profile()
	if err != nil {
		v.showError(err)
		return
	}
	key := domain.NewCredential(strings.TrimSpace(v.key.Text))
	v.start(func(ctx context.Context) error { return v.controller.Save(ctx, p, key) }, func(err error) {
		if err != nil {
			v.showError(err)
			return
		}
		snapshot := v.controller.Snapshot()
		v.fill(snapshot.Profile)
		v.dirty = false
		message := "Профиль сохранён. API key находится в Keychain. Токены будут получены при проверке."
		importance := widget.MediumImportance
		if snapshot.Warning != nil {
			message += " " + settingsErrorText(snapshot.Warning)
			importance = widget.WarningImportance
		}
		v.setMessage(message, importance)
	})
}

func (v *connectionSettings) check() {
	if v.busy || v.dirty {
		return
	}
	v.httpsStatus.SetText("HTTPS: проверка…")
	v.mllpStatus.SetText("MLLP: ожидание HTTPS…")
	v.httpsStatus.Importance = widget.MediumImportance
	v.mllpStatus.Importance = widget.MediumImportance
	v.httpsStatus.Refresh()
	v.mllpStatus.Refresh()
	v.httpsCertificate.SetText("Сертификат ещё не проверен.")
	v.mllpCertificate.SetText("Сертификат ещё не проверен.")
	certificates := widget.NewAccordion(widget.NewAccordionItem("Сертификат HTTPS", v.httpsCertificate), widget.NewAccordionItem("Сертификат MLLP", v.mllpCertificate))
	content := container.NewBorder(container.NewVBox(v.httpsStatus, v.mllpStatus), v.dialogCancel, nil, nil, container.NewVScroll(certificates))
	diagnostic := dialog.NewCustom("Проверка HTTPS и MLLP", "Закрыть", content, v.window)
	diagnostic.Resize(fyne.NewSize(720, 500))
	diagnostic.SetOnClosed(func() {
		if v.busy {
			v.stop()
		}
	})
	v.start(v.controller.Connect, func(err error) {
		report := v.controller.Snapshot().Report
		v.renderReport(report)
		if err != nil {
			v.showError(err)
			return
		}
		if report.Connected {
			v.setMessage("HTTPS и MLLP подтверждены. Импорт пациентов пока работает в демонстрационном режиме.", widget.SuccessImportance)
		}
	})
	diagnostic.Show()
}

// Operation never touches widgets. All completion updates go through the UI dispatcher.
func (v *connectionSettings) start(operation func(context.Context) error, complete func(error)) {
	if v.busy || v.closed.Load() {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	v.cancel = cancel
	v.busy = true
	v.setMessage("Выполняется операция…", widget.MediumImportance)
	v.controls()
	go func() {
		err := operation(ctx)
		if v.closed.Load() {
			return
		}
		v.dispatch(func() {
			if v.closed.Load() {
				return
			}
			cancel()
			v.cancel = nil
			v.busy = false
			complete(err)
			v.controls()
		})
	}()
}
func (v *connectionSettings) stop() {
	if v.cancel != nil {
		v.cancel()
	}
	v.controller.Invalidate()
	v.setMessage("Отмена операции…", widget.WarningImportance)
}
func (v *connectionSettings) close() {
	if !v.closed.CompareAndSwap(false, true) {
		return
	}
	if v.cancel != nil {
		v.cancel()
	}
	if v.controller != nil {
		v.controller.Invalidate()
	}
}
func (v *connectionSettings) chooseFile(entry *widget.Entry) {
	dialog.ShowFileOpen(func(reader fyne.URIReadCloser, err error) {
		if err != nil {
			v.setMessage("Не удалось выбрать файл.", widget.DangerImportance)
			return
		}
		if reader == nil {
			return
		}
		defer reader.Close()
		if reader.URI().Scheme() != "file" {
			v.setMessage("Выберите локальный файл.", widget.DangerImportance)
			return
		}
		entry.SetText(reader.URI().Path())
	}, v.window)
}

func (v *connectionSettings) renderReport(report application.ConnectionReport) {
	setChannelStatus(v.httpsStatus, "HTTPS", report.HTTPS)
	setChannelStatus(v.mllpStatus, "MLLP", report.MLLP)
	v.httpsCertificate.SetText(certificateText(report.HTTPS.Certificate))
	v.mllpCertificate.SetText(certificateText(report.MLLP.Certificate))
}
func setChannelStatus(label *widget.Label, name string, report application.ChannelReport) {
	label.Importance = widget.MediumImportance
	if report.Checked {
		label.Importance = widget.DangerImportance
		if report.OK {
			label.Importance = widget.SuccessImportance
		}
	}
	label.SetText(channelText(name, report))
}
func channelText(name string, report application.ChannelReport) string {
	if !report.Checked {
		return name + ": не проверен"
	}
	if report.OK {
		return name + ": подключение подтверждено"
	}
	return name + ": " + settingsErrorText(report.Error)
}
func certificateText(info ports.CertificateInfo) string {
	if info.SHA256Fingerprint == "" {
		return "Нет проверенного сертификата сервера."
	}
	return fmt.Sprintf("Subject: %s\nIssuer: %s\nSerial: %s\nSAN DNS: %s\nSAN IP: %s\nДействует: %s — %s\nSHA-256: %s", info.Subject, info.Issuer, info.SerialNumber, strings.Join(info.DNSNames, ", "), strings.Join(info.IPAddresses, ", "), info.NotBefore.UTC().Format("02.01.2006 15:04:05 UTC"), info.NotAfter.UTC().Format("02.01.2006 15:04:05 UTC"), info.SHA256Fingerprint)
}

func ShowSettingsError(window fyne.Window, err error) {
	dialog.ShowError(errors.New(settingsErrorText(err)), window)
}
