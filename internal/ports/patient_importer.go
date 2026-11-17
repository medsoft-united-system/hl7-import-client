package ports

import (
	"context"

	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
)

type PatientImporter interface {
	ImportPatient(
		ctx context.Context,
		patient domain.Patient,
	) (domain.ImportResult, error)
}
