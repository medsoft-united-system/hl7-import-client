package main

import (
	"context"
	"os"
	"path/filepath"

	"fyne.io/fyne/v2/app"

	"github.com/medsoft-united-system/hl7-import-client/internal/adapters/connection"
	"github.com/medsoft-united-system/hl7-import-client/internal/adapters/fake"
	"github.com/medsoft-united-system/hl7-import-client/internal/adapters/settings"
	"github.com/medsoft-united-system/hl7-import-client/internal/application"
	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
	"github.com/medsoft-united-system/hl7-import-client/internal/ui"
)

func main() {
	desktop := app.NewWithID("org.medsoft.hl7-import-client")
	importer := fake.NewImporter()
	service := application.NewImportService(importer)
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

	patient := domain.Patient{
		ExternalPatientID: "000042",
		FirstName:         "Иван",
		LastName:          "Учебный",
		Sex:               domain.SexMale,
		BirthDate:         "2000-01-15",
	}

	window := ui.NewWindow(desktop, service, patient, connections)
	if loadError != nil {
		ui.ShowSettingsError(window, loadError)
	}
	window.ShowAndRun()
}
