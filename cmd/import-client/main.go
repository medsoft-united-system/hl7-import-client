package main

import (
	"fyne.io/fyne/v2/app"

	"github.com/medsoft-united-system/hl7-import-client/internal/adapters/fake"
	"github.com/medsoft-united-system/hl7-import-client/internal/application"
	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
	"github.com/medsoft-united-system/hl7-import-client/internal/ui"
)

func main() {
	desktop := app.NewWithID("org.medsoft.hl7-import-client")
	importer := fake.NewImporter()
	service := application.NewImportService(importer)

	patient := domain.Patient{
		ExternalPatientID: "000042",
		FirstName:         "Иван",
		LastName:          "Учебный",
		Sex:               domain.SexMale,
		BirthDate:         "2000-01-15",
	}

	window := ui.NewWindow(desktop, service, patient)
	window.ShowAndRun()
}
