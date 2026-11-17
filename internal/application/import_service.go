package application

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
	"github.com/medsoft-united-system/hl7-import-client/internal/ports"
)

type ImportService struct {
	importer ports.PatientImporter
	mu       sync.Mutex
	attempts []domain.ImportAttempt
}

func NewImportService(importer ports.PatientImporter) *ImportService {
	return &ImportService{
		importer: importer,
	}
}

func (s *ImportService) ImportPatient(
	ctx context.Context,
	patient domain.Patient,
) (domain.ImportResult, error) {
	result, err := s.importer.ImportPatient(ctx, patient)

	attempt := domain.ImportAttempt{
		ExternalPatientID: patient.ExternalPatientID,
		Result:            result,
		FinishedAt:        time.Now().UTC(),
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.attempts = append(s.attempts, attempt)

	return result, err
}

func (s *ImportService) Attempts() []domain.ImportAttempt {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.attempts)
}
