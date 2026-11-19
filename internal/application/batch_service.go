package application

import (
	"context"
	"crypto/rand"
	"errors"
	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
	"github.com/medsoft-united-system/hl7-import-client/internal/ports"
	"slices"
	"sync"
	"time"
)

type BatchRow struct {
	Patient    domain.Patient
	Result     domain.ImportResult
	Sending    bool
	FinishedAt time.Time
}
type BatchEntry struct {
	BatchID, ExternalPatientID string
	Result                     domain.ImportResult
	FinishedAt                 time.Time
}
type BatchSnapshot struct {
	ID, File, SourceTimeZone                                         string
	Rows                                                             []BatchRow
	Completed                                                        bool
	Running, Preparing                                               bool
	Total, Processed, Accepted, Duplicates, Errors, Unknown, NotSent int
	Error                                                            error
}
type BatchService struct {
	mu       sync.Mutex
	reader   ports.PatientReader
	importer ports.PatientImporter
	current  BatchSnapshot
	journal  []BatchEntry
}

func NewBatchService(reader ports.PatientReader, importer ports.PatientImporter) *BatchService {
	return &BatchService{reader: reader, importer: importer}
}
func cloneRows(rows []BatchRow) []BatchRow {
	copy := slices.Clone(rows)
	for i := range copy {
		copy[i].Patient.Diagnoses = slices.Clone(copy[i].Patient.Diagnoses)
	}
	return copy
}
func (b *BatchService) Snapshot() BatchSnapshot {
	b.mu.Lock()
	defer b.mu.Unlock()
	v := b.current
	v.Rows = cloneRows(v.Rows)
	v.Total = len(v.Rows)
	for _, r := range v.Rows {
		if !r.FinishedAt.IsZero() {
			v.Processed++
		}
		switch r.Result.Status {
		case domain.ImportAccepted:
			v.Accepted++
		case domain.ImportDuplicate:
			v.Duplicates++
		case domain.ImportRejected:
			v.Errors++
		case domain.ImportUnknown:
			v.Unknown++
		default:
			v.NotSent++
		}
	}
	return v
}
func (b *BatchService) Journal() []BatchEntry {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.journal)
}
func (b *BatchService) Prepare(ctx context.Context, file, zone string) error {
	b.mu.Lock()
	if b.current.Running || b.current.Preparing {
		b.mu.Unlock()
		return errors.New("Операция уже выполняется.")
	}
	b.current = BatchSnapshot{ID: rand.Text(), File: file, SourceTimeZone: zone, Preparing: true}
	b.mu.Unlock()
	patients, err := b.reader.ReadPatients(ctx, file, zone)
	b.mu.Lock()
	defer b.mu.Unlock()
	b.current.Preparing = false
	b.current.Error = err
	if err != nil {
		return err
	}
	for _, p := range patients {
		b.current.Rows = append(b.current.Rows, BatchRow{Patient: p, Result: domain.ImportResult{Status: domain.ImportNotSent, Message: "Не отправлен."}})
	}
	return nil
}
func (b *BatchService) Reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.current.Running && !b.current.Preparing {
		b.current = BatchSnapshot{}
	}
}
func (b *BatchService) Run(ctx context.Context, changed func()) error {
	b.mu.Lock()
	if b.current.Completed || b.current.Running || b.current.Preparing || len(b.current.Rows) == 0 {
		b.mu.Unlock()
		return errors.New("Сначала проверьте XML-файл.")
	}
	for _, r := range b.current.Rows {
		if !r.FinishedAt.IsZero() {
			b.mu.Unlock()
			return errors.New("Для повторного запуска выберите «Новый импорт».")
		}
	}
	b.current.Running = true
	rows := cloneRows(b.current.Rows)
	b.mu.Unlock()
	changed()
	var failure error
	for i, r := range rows {
		if ctx.Err() != nil {
			failure = domain.ConnectionError{Code: domain.OperationCanceled}
			break
		}
		b.mu.Lock()
		b.current.Rows[i].Sending = true
		b.mu.Unlock()
		changed()
		result, err := b.importer.ImportPatient(ctx, r.Patient)
		b.mu.Lock()
		b.current.Rows[i].Sending = false
		b.current.Rows[i].Result = result
		b.current.Rows[i].FinishedAt = time.Now().UTC()
		b.mu.Unlock()
		changed()
		if err != nil {
			failure = publicError(err, domain.InvalidProtocol)
			break
		}
	}
	b.mu.Lock()
	b.current.Running = false
	b.current.Completed = true
	b.current.Error = failure
	for _, r := range b.current.Rows {
		at := r.FinishedAt
		if at.IsZero() {
			at = time.Now().UTC()
		}
		b.journal = append(b.journal, BatchEntry{BatchID: b.current.ID, ExternalPatientID: r.Patient.ExternalPatientID, Result: r.Result, FinishedAt: at})
	}
	b.mu.Unlock()
	changed()
	return failure
}
