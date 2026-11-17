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
	resultLabel := widget.NewLabel("Тестовый импорт ещё не выполнялся.")

	button := widget.NewButton("Импортировать тестового пациента", func() {
		result, err := importer.ImportPatient(context.Background(), patient)
		resultLabel.SetText(importResultText(result, err))
	})

	return container.NewVBox(
		widget.NewLabel("Демонстрационный режим: используется fake HIS"),
		widget.NewLabel("Тестовый пациент: "+patient.ExternalPatientID),
		button,
		resultLabel,
	)
}

func importResultText(result domain.ImportResult, err error) string {
	switch result.Status {
	case domain.ImportUnknown:
		return "Исход неизвестен. HIS могла сохранить пациента. Автоматическая повторная отправка не выполняется."
	case domain.ImportNotSent:
		return "Не отправлен. Данные пациента не переданы."
	}
	if err != nil {
		// A transport error may contain credentials or remote diagnostics.
		return "Не удалось завершить тестовый импорт."
	}
	text := fmt.Sprintf("Статус: %s", result.Status)
	if result.PatientID != "" {
		text += "\nТестовый UUID: " + result.PatientID
	}
	return text
}
