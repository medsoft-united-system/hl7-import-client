package domain

import "time"

type ImportAttempt struct {
	ExternalPatientID string
	Result            ImportResult
	FinishedAt        time.Time
}
