package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"

	"github.com/medsoft-united-system/hl7-import-client/internal/application"
	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
)

func NewWindow(
	desktop fyne.App,
	service *application.ImportService,
	patient domain.Patient,
	connections ConnectionController,
) fyne.Window {
	window := desktop.NewWindow("HL7 Import Client")
	window.Resize(fyne.NewSize(900, 600))

	importView := newImportView(service, patient)

	settings := newConnectionSettings(connections, window, fyne.Do)

	journalView := newJournalView(service.Attempts)

	tabs := container.NewAppTabs(
		container.NewTabItem("Импорт", importView),
		container.NewTabItem("Настройки", settings.root),
		container.NewTabItem("Журнал", journalView),
	)

	window.SetContent(tabs)
	window.SetOnClosed(settings.close)

	return window
}
