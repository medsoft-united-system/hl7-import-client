package main

import (
	"context"
	"os"
	"path/filepath"

	"fyne.io/fyne/v2/app"

	"github.com/medsoft-united-system/hl7-import-client/internal/adapters/connection"
	"github.com/medsoft-united-system/hl7-import-client/internal/adapters/hl7"
	"github.com/medsoft-united-system/hl7-import-client/internal/adapters/settings"
	"github.com/medsoft-united-system/hl7-import-client/internal/adapters/xmlimport"
	"github.com/medsoft-united-system/hl7-import-client/internal/application"
	"github.com/medsoft-united-system/hl7-import-client/internal/ui"
)

func main() {
	desktop := app.NewWithID("org.medsoft.hl7-import-client")
	configDir, err := os.UserConfigDir()
	if err != nil {
		configDir = ""
	}
	profileFile := ""
	if configDir != "" {
		profileFile = filepath.Join(configDir, "org.medsoft.hl7-import-client", "profile.json")
	}
	connections := application.NewConnectionService(settings.NewProfileStore(profileFile), settings.NewKeychainStore(), connection.NewFactory())
	loadError := connections.Load(context.Background())
	defer connections.Invalidate()

	importer := application.NewRemoteImporter(connections, hl7.NewCodec())
	batch := application.NewBatchService(xmlimport.FileReader{}, importer)
	window := ui.NewDesktop(desktop, batch, connections)
	if loadError != nil {
		ui.ShowSettingsError(window, loadError)
	}
	window.ShowAndRun()
}
