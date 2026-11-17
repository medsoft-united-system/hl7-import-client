package fake

import (
	"context"
	"fmt"
	"sync"

	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
)

type Importer struct {
	mu       sync.Mutex
	patients map[string]string
}

func NewImporter() *Importer {
	return &Importer{
		patients: make(map[string]string),
	}
}

func (i *Importer) ImportPatient(
	ctx context.Context,
	patient domain.Patient,
) (domain.ImportResult, error) {
	i.mu.Lock()
	defer i.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return domain.ImportResult{
			Status: domain.ImportNotSent,
		}, err
	}

	if _, exists := i.patients[patient.ExternalPatientID]; exists {
		return domain.ImportResult{
			Status:  domain.ImportDuplicate,
			Message: "Пациент уже импортирован",
		}, nil
	}

	patientID := fmt.Sprintf(
		"10000000-0000-4000-8000-%012x",
		len(i.patients)+1,
	)

	i.patients[patient.ExternalPatientID] = patientID

	return domain.ImportResult{
		Status:    domain.ImportAccepted,
		PatientID: patientID,
		Message:   "Пациент принят fake-импортером",
	}, nil
}
