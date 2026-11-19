package ports

import (
	"context"
	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
)

type PatientReader interface {
	ReadPatients(context.Context, string, string) ([]domain.Patient, error)
}
