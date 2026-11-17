package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
	"github.com/medsoft-united-system/hl7-import-client/internal/application"
	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
)

func NewWindow(
	desktop fyne.App,
	service *application.ImportService,
	patient domain.Patient,
) fyne.Window {

	window := desktop.NewWindow("HL7 Import Client")
	window.Resize(fyne.NewSize(900, 600))

	importView := newImportView(service, patient)

	settingsView := container.NewVBox(
		widget.NewLabel("Настройки подключения"),
		widget.NewLabel("Профиль HIS пока не настроен"),
	)

	journalView := newJournalView(service.Attempts)

	tabs := container.NewAppTabs(
		container.NewTabItem("Импорт", importView),
		container.NewTabItem("Настройки", settingsView),
		container.NewTabItem("Журнал", journalView),
	)

	window.SetContent(tabs)

	return window
}
