package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"github.com/medsoft-united-system/hl7-import-client/internal/application"
)

func NewDesktop(desktop fyne.App, batch *application.BatchService, connections *application.ConnectionService) fyne.Window {
	window := desktop.NewWindow("HL7 Import Client")
	window.Resize(fyne.NewSize(1100, 760))
	settings := newConnectionSettings(connections, window, fyne.Do)
	journal := newBatchJournal(batch)
	var tabs *container.AppTabs
	view := newBatchView(batch, window, connections.Snapshot, fyne.Do, func(busy bool) { settings.importBusy = busy; settings.controls() }, func() { journal.batchID = batch.Snapshot().ID; journal.refresh(); tabs.SelectIndex(2) })
	tabs = container.NewAppTabs(container.NewTabItem("Импорт", view.root), container.NewTabItem("Настройки", settings.root), container.NewTabItem("Журнал", journal.root))
	tabs.OnSelected = func(item *container.TabItem) {
		if item.Text == "Журнал" {
			journal.refresh()
		}
	}
	window.SetContent(tabs)
	window.SetOnClosed(func() { view.close(); settings.close() })
	return window
}
