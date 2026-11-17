package application

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/medsoft-united-system/hl7-import-client/internal/adapters/fake"
	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
)

func TestImportServiceRecordEveryAttempt(t *testing.T) {
	service := NewImportService(fake.NewImporter())

	patient := domain.Patient{
		ExternalPatientID: "000042",
		FirstName:         "Иван",
		LastName:          "Учебный",
		Sex:               domain.SexMale,
		BirthDate:         "2000-01-15",
	}

	for i := 0; i < 2; i++ {
		_, err := service.ImportPatient(context.Background(), patient)
		if err != nil {
			t.Fatal(err)
		}
	}

	attempts := service.Attempts()
	if len(attempts) != 2 {
		t.Fatalf("ожидались две попытки, получено %d", len(attempts))
	}

	if attempts[0].Result.Status != domain.ImportAccepted {
		t.Fatal("первая попытка должна быть успешной")
	}
	if attempts[1].Result.Status != domain.ImportDuplicate {
		t.Fatal("вторая попытка должна быть дубликатом")
	}

	for _, attempt := range attempts {
		if attempt.ExternalPatientID != patient.ExternalPatientID {
			t.Fatal("в журнале потерян внешний ID пациента")
		}
		if attempt.FinishedAt.IsZero() {
			t.Fatal("в журнале отсутствует время завершения")
		}
	}
}

func TestCancellationIsRecordedWithoutRegisteringPatient(t *testing.T) {
	service := NewImportService(fake.NewImporter())
	patient := domain.Patient{ExternalPatientID: "000042"}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	result, err := service.ImportPatient(ctx, patient)
	if !errors.Is(err, context.Canceled) || string(result.Status) != "not_sent" {
		t.Fatalf("expected canceled/not_sent, got %q, %v", result.Status, err)
	}
	attempts := service.Attempts()
	if len(attempts) != 1 || attempts[0].Result != result || attempts[0].FinishedAt.IsZero() {
		t.Fatal("canceled attempt was omitted or changed")
	}
	result, err = service.ImportPatient(context.Background(), patient)
	if err != nil || result.Status != domain.ImportAccepted {
		t.Fatalf("cancellation registered a patient: %+v, %v", result, err)
	}
}

func TestAttemptsAreIndependentSnapshots(t *testing.T) {
	service := NewImportService(fake.NewImporter())
	patient := domain.Patient{ExternalPatientID: "000042"}
	if _, err := service.ImportPatient(context.Background(), patient); err != nil {
		t.Fatal(err)
	}
	first := service.Attempts()
	want := first[0]
	first[0].ExternalPatientID = "changed"
	first[0].Result.Message = "changed"
	if service.Attempts()[0] != want {
		t.Fatal("caller changed the internal journal through a snapshot")
	}
	if _, err := service.ImportPatient(context.Background(), patient); err != nil {
		t.Fatal(err)
	}
	if len(first) != 1 || len(service.Attempts()) != 2 {
		t.Fatal("snapshot changed after a new attempt")
	}
}

type uncertainImporter struct{ calls int }

var errLostACK = errors.New("synthetic ACK timeout")

func (i *uncertainImporter) ImportPatient(context.Context, domain.Patient) (domain.ImportResult, error) {
	i.calls++
	return domain.ImportResult{Status: domain.ImportUnknown, Message: "Исход неизвестен"}, errLostACK
}

func TestUnknownOutcomeIsRecordedAndNeverRetried(t *testing.T) {
	importer := &uncertainImporter{}
	service := NewImportService(importer)
	result, err := service.ImportPatient(context.Background(), domain.Patient{ExternalPatientID: "000042"})
	if !errors.Is(err, errLostACK) || result.Status != domain.ImportUnknown || importer.calls != 1 {
		t.Fatal("unknown outcome was replaced or retried")
	}
	attempts := service.Attempts()
	if len(attempts) != 1 || attempts[0].Result != result {
		t.Fatal("journal omitted the unknown outcome")
	}
}

func TestConcurrentAttemptsAndSnapshots(t *testing.T) {
	service := NewImportService(fake.NewImporter())
	var workers sync.WaitGroup
	for n := range 20 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			result, err := service.ImportPatient(context.Background(), domain.Patient{ExternalPatientID: fmt.Sprintf("%06d", n)})
			if err != nil || result.Status != domain.ImportAccepted {
				t.Errorf("import failed: %+v, %v", result, err)
			}
			_ = service.Attempts()
		}()
	}
	workers.Wait()
	if len(service.Attempts()) != 20 {
		t.Fatal("concurrent attempt was lost")
	}
}
