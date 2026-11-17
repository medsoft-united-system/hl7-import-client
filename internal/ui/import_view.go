package ui

import (
	"context"
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
	"github.com/medsoft-united-system/hl7-import-client/internal/ports"
)

func newImportView(
	importer ports.PatientImporter,
	patient domain.Patient,
) fyne.CanvasObject {
	resultLabel := widget.NewLabel("Тестовый импорт еще не выполнялся.")

	button := widget.NewButton("Импортировать тестового пациента", func() {
		result, err := importer.ImportPatient(context.Background(), patient)
		if err != nil {
			resultLabel.SetText("Не удалось завершить тестовый импорт.")
			return
		}

		text := fmt.Sprintf("Статус: %s", result.Status)
		if result.PatientID != "" {
			text += "\nТестовый UUID: " + result.PatientID
		}

		resultLabel.SetText(text)
	})

	return container.NewVBox(
		widget.NewLabel("Демонстрационный режим: используется fake HIS"),
		widget.NewLabel("Тестовый пациент: "+patient.ExternalPatientID),
		button,
		resultLabel,
	)
}
