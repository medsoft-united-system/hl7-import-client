package fake

import (
	"context"
	"errors"
	"testing"

	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
	"github.com/medsoft-united-system/hl7-import-client/internal/ports"
)

func TestImporterRejectsRepeatedExternalID(t *testing.T) {
	var importer ports.PatientImporter = NewImporter()

	patient := domain.Patient{
		ExternalPatientID: "000042",
		FirstName:         "Иван",
		LastName:          "Учебный",
		Sex:               domain.SexMale,
		BirthDate:         "2000-01-15",
	}

	first, err := importer.ImportPatient(context.Background(), patient)
	if err != nil {
		t.Fatal(err)
	}
	if first.Status != domain.ImportAccepted {
		t.Fatalf("ожидался успех, получен статус %q", first.Status)
	}
	if first.PatientID == "" {
		t.Fatalf("успешный импорт не вернул ID пациента")
	}

	second, err := importer.ImportPatient(context.Background(), patient)
	if err != nil {
		t.Fatal(err)
	}
	if second.Status != domain.ImportDuplicate {
		t.Fatalf("ожидался дубликат, получен статус %q", second.Status)
	}
}

func TestExternalIDsKeepLeadingZerosAndHaveDifferentUUIDs(t *testing.T) {
	importer := NewImporter()
	first, err := importer.ImportPatient(context.Background(), domain.Patient{ExternalPatientID: "000042"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := importer.ImportPatient(context.Background(), domain.Patient{ExternalPatientID: "42"})
	if err != nil {
		t.Fatal(err)
	}
	if first.Status != domain.ImportAccepted || second.Status != domain.ImportAccepted || first.PatientID == second.PatientID {
		t.Fatal("different string IDs were merged or received the same UUID")
	}
}

func TestCanceledImportDoesNotRegisterPatient(t *testing.T) {
	importer := NewImporter()

	patient := domain.Patient{
		ExternalPatientID: "000042",
		FirstName:         "Иван",
		LastName:          "Учебный",
		Sex:               domain.SexMale,
		BirthDate:         "2000-01-15",
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	result, err := importer.ImportPatient(ctx, patient)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("ожидалась отмена, получена ошибка: %v", err)
	}
	if result.Status != domain.ImportNotSent {
		t.Fatalf("ожидался статус not_sent, получен %q", result.Status)
	}

	retry, err := importer.ImportPatient(context.Background(), patient)
	if err != nil {
		t.Fatal(err)
	}
	if retry.Status != domain.ImportAccepted {
		t.Fatalf("после отмены ожидался успех, получен %q", retry.Status)
	}
}
