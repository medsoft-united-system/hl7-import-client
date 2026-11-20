package domain

import "time"

type ImportStatus string

const (
	ImportAccepted  ImportStatus = "accepted"
	ImportDuplicate ImportStatus = "duplicate"
	ImportRejected  ImportStatus = "rejected"
	ImportUnknown   ImportStatus = "unknown"
	ImportNotSent   ImportStatus = "not_sent"
)

type ImportResult struct {
	// Redacted display text only; raw payloads and credentials are never stored.
	RequestHL7, ResponseHL7 string
	Status                  ImportStatus
	PatientID               string
	Message                 string
	ACKCode                 string
	ControlID               string
	CertificateSHA256       string
	Duration                time.Duration
}
