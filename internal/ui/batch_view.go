package ui

import (
	"context"
	"fmt"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	"github.com/medsoft-united-system/hl7-import-client/internal/application"
	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
	"strings"
	"sync/atomic"
)

type batchView struct {
	service                                                                       *application.BatchService
	window                                                                        fyne.Window
	profile                                                                       func() application.ConnectionSnapshot
	dispatch                                                                      func(func())
	lock                                                                          func(bool)
	root                                                                          fyne.CanvasObject
	file                                                                          string
	fileLabel, message, summary                                                   *widget.Label
	chooseButton, verifyButton, startButton, stopButton, newButton, journalButton *widget.Button
	progress                                                                      *widget.ProgressBar
	rows                                                                          *widget.List
	busy                                                                          bool
	cancel                                                                        context.CancelFunc
	closed, pending                                                               atomic.Bool
}

func newBatchView(service *application.BatchService, window fyne.Window, profile func() application.ConnectionSnapshot, dispatch func(func()), lock func(bool), openJournal func()) *batchView {
	v := &batchView{service: service, window: window, profile: profile, dispatch: dispatch, lock: lock}
	v.fileLabel = widget.NewLabel("XML-файл не выбран.")
	v.fileLabel.Wrapping = fyne.TextWrapWord
	v.message = widget.NewLabel("Подключитесь к HIS в настройках, выберите XML и проверьте файл.")
	v.message.Wrapping = fyne.TextWrapWord
	v.summary = widget.NewLabel("")
	v.summary.Wrapping = fyne.TextWrapWord
	v.progress = widget.NewProgressBar()
	v.chooseButton = widget.NewButton("Выбрать XML", v.choose)
	v.verifyButton = widget.NewButton("Проверить файл", v.verify)
	v.startButton = widget.NewButton("Начать импорт", v.run)
	v.stopButton = widget.NewButton("Остановить", v.stop)
	v.newButton = widget.NewButton("Новый импорт", func() {
		if v.busy {
			return
		}
		service.Reset()
		v.file = ""
		v.fileLabel.SetText("XML-файл не выбран.")
		v.status("Выберите следующий XML-файл. Предыдущие результаты сохранены в журнале.", widget.MediumImportance)
		v.render()
	})
	v.journalButton = widget.NewButton("Открыть журнал", openJournal)
	v.rows = widget.NewList(func() int { return len(service.Snapshot().Rows) }, func() fyne.CanvasObject { l := widget.NewLabel("\n\n\n"); l.Wrapping = fyne.TextTruncate; return l }, func(i widget.ListItemID, item fyne.CanvasObject) {
		snapshot := service.Snapshot()
		if i >= len(snapshot.Rows) {
			return
		}
		r := snapshot.Rows[i]
		state := resultText(r.Result)
		if r.Sending {
			state = "Отправляется…"
		} else if !r.FinishedAt.IsZero() {
			state += " · " + r.FinishedAt.Format("15:04:05 UTC")
		}
		item.(*widget.Label).SetText(fmt.Sprintf("%s · %s %s %s · диагнозов: %d\n%s\n%s\nUUID: %s · ACK: %s", r.Patient.ExternalPatientID, r.Patient.LastName, r.Patient.FirstName, r.Patient.MiddleName, len(r.Patient.Diagnoses), state, r.Result.Message, valueOrDash(r.Result.PatientID), valueOrDash(r.Result.ACKCode)))
	})
	top := container.NewVBox(v.message, v.fileLabel, container.NewHBox(v.chooseButton, v.verifyButton, v.startButton, v.stopButton), v.progress, v.summary)
	v.root = container.NewBorder(top, container.NewHBox(v.newButton, v.journalButton), nil, nil, v.rows)
	v.render()
	return v
}
func valueOrDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}
func resultText(r domain.ImportResult) string {
	switch r.Status {
	case domain.ImportAccepted:
		return "Успешно"
	case domain.ImportDuplicate:
		return "Дубликат"
	case domain.ImportRejected:
		return "Ошибка HIS"
	case domain.ImportUnknown:
		return "Исход неизвестен"
	default:
		return "Не отправлен"
	}
}
func (v *batchView) status(text string, importance widget.Importance) {
	v.message.Importance = importance
	v.message.SetText(text)
}
func enable(item fyne.Disableable, on bool) {
	if on {
		item.Enable()
	} else {
		item.Disable()
	}
}
func (v *batchView) render() {
	s := v.service.Snapshot()
	v.summary.SetText(fmt.Sprintf("Обработано: %d/%d · успешно: %d · дубликатов: %d · ошибок: %d · неизвестно: %d · не отправлено: %d\nSourceTimeZone: %s", s.Processed, s.Total, s.Accepted, s.Duplicates, s.Errors, s.Unknown, s.NotSent, s.SourceTimeZone))
	fraction := 0.0
	if s.Total > 0 {
		fraction = float64(s.Processed) / float64(s.Total)
	}
	v.progress.SetValue(fraction)
	v.rows.Refresh()
	enable(v.chooseButton, !v.busy)
	enable(v.verifyButton, !v.busy && v.file != "")
	enable(v.startButton, !v.busy && !s.Completed && s.Total > 0 && s.Processed == 0)
	enable(v.stopButton, v.busy)
	enable(v.newButton, !v.busy)
	enable(v.journalButton, !v.busy)
}
func (v *batchView) choose() {
	if v.busy {
		return
	}
	dialog.ShowFileOpen(func(reader fyne.URIReadCloser, err error) {
		if v.closed.Load() {
			if reader != nil {
				reader.Close()
			}
			return
		}
		if err != nil {
			v.status("Не удалось выбрать XML-файл.", widget.DangerImportance)
			return
		}
		if reader == nil {
			return
		}
		defer reader.Close()
		if reader.URI().Scheme() != "file" {
			v.status("Выберите локальный файл.", widget.DangerImportance)
			return
		}
		v.selectFile(reader.URI().Path())
	}, v.window)
}
func (v *batchView) verify() {
	if v.busy || v.file == "" {
		return
	}
	file, zone := v.file, v.profile().Profile.SourceTimeZone
	v.start(func(ctx context.Context) error { return v.service.Prepare(ctx, file, zone) }, "XML проверен. Просмотрите пациентов и запустите импорт.")
}
func (v *batchView) run() {
	if v.busy {
		return
	}
	profile := v.profile()
	if !profile.Report.Connected {
		v.status("Сначала проверьте HTTPS и MLLP в настройках.", widget.WarningImportance)
		return
	}
	if profile.Profile.SourceTimeZone != v.service.Snapshot().SourceTimeZone {
		v.status("Часовой пояс изменился. Проверьте XML-файл заново.", widget.WarningImportance)
		return
	}
	v.start(func(ctx context.Context) error { return v.service.Run(ctx, v.publish) }, "Импорт завершён. Результат каждой записи доступен в журнале.")
}
func (v *batchView) publish() {
	if !v.pending.CompareAndSwap(false, true) {
		return
	}
	v.dispatch(func() {
		v.pending.Store(false)
		if !v.closed.Load() {
			v.render()
		}
	})
}
func (v *batchView) start(work func(context.Context) error, success string) {
	ctx, cancel := context.WithCancel(context.Background())
	v.cancel = cancel
	v.busy = true
	v.lock(true)
	v.status("Выполняется операция…", widget.MediumImportance)
	v.render()
	go func() {
		err := work(ctx)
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
			v.lock(false)
			if err != nil {
				v.status(err.Error(), widget.DangerImportance)
			} else {
				v.status(success, widget.SuccessImportance)
			}
			v.render()
		})
	}()
}
func (v *batchView) stop() {
	if v.cancel != nil {
		v.cancel()
	}
	v.status("Остановка… Уже отправленная запись ожидает честного результата.", widget.WarningImportance)
}
func (v *batchView) close() {
	if v.closed.Swap(true) {
		return
	}
	if v.cancel != nil {
		v.cancel()
	}
}

type batchJournal struct {
	root    fyne.CanvasObject
	refresh func()
	batchID string
}

func newBatchJournal(service *application.BatchService) *batchJournal {
	v := &batchJournal{}
	text := widget.NewLabel("")
	text.TextStyle = fyne.TextStyle{Monospace: true}
	text.Wrapping = fyne.TextWrapWord
	v.refresh = func() {
		var b strings.Builder
		for _, e := range service.Journal() {
			if v.batchID != "" && v.batchID != e.BatchID {
				continue
			}
			fmt.Fprintf(&b, "%s · пакет %s · ID XML: %s\n%s · UUID: %s · ACK: %s\n%s\nControl ID: %s · %s · %s\nUAC: [скрыто] · SHA-256: %s\n\n", e.FinishedAt.Format("02.01.2006 15:04:05 UTC"), e.BatchID, e.ExternalPatientID, resultText(e.Result), valueOrDash(e.Result.PatientID), valueOrDash(e.Result.ACKCode), e.Result.Message, valueOrDash(e.Result.ControlID), "ADT^A28^ADT_A05", e.Result.Duration, valueOrDash(e.Result.CertificateSHA256))
			if e.Result.RequestHL7 != "" {
				fmt.Fprintf(&b, "HL7-запрос (попытка отправки; JWT, ФИО и дата рождения скрыты):\n%s\n\n", e.Result.RequestHL7)
			}
			if e.Result.ResponseHL7 != "" {
				fmt.Fprintf(&b, "HL7-ответ ACK (проверенные поля; техническая диагностика скрыта):\n%s\n\n", e.Result.ResponseHL7)
			} else if e.Result.RequestHL7 != "" {
				b.WriteString("HL7-ответ: достоверный ACK не получен.\n\n")
			}
		}
		if b.Len() == 0 {
			b.WriteString("Попыток импорта пока нет.")
		}
		text.SetText(b.String())
	}
	v.root = container.NewBorder(container.NewHBox(widget.NewButton("Обновить журнал", v.refresh), widget.NewButton("Показать все пакеты", func() { v.batchID = ""; v.refresh() })), nil, nil, nil, container.NewVScroll(text))
	v.refresh()
	return v
}

func (v *batchView) selectFile(file string) {
	if v.busy {
		return
	}
	v.service.Reset()
	v.file = file
	v.fileLabel.SetText(file)
	v.status("Файл выбран. Нажмите «Проверить файл».", widget.MediumImportance)
	v.render()
}
