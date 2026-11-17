package ui

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
)

func newJournalView(
	loadAttempts func() []domain.ImportAttempt,
) fyne.CanvasObject {
	entries := widget.NewLabel("")
	entries.Wrapping = fyne.TextWrapWord

	refresh := func() {
		attempts := loadAttempts()
		text := "Попыток импорта пока нет."

		if len(attempts) > 0 {
			text = ""
		}

		for _, attempt := range attempts {
			patientID := attempt.Result.PatientID
			if patientID == "" {
				patientID = "-"
			}

			text += fmt.Sprintf(
				"%s | ID XML: %s | %s\nUUID: %s\n%s\n\n",
				attempt.FinishedAt.Format("02.01.2006 15:04:05 UTC"),
				attempt.ExternalPatientID,
				attempt.Result.Status,
				patientID,
				attempt.Result.Message,
			)
		}

		entries.SetText(text)
	}

	refresh()

	return container.NewBorder(
		widget.NewButton("Обновить журнал", refresh),
		nil, nil, nil,
		container.NewScroll(entries),
	)
}
