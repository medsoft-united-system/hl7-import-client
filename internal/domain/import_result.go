package domain

type ImportStatus string

const (
	ImportAccepted  ImportStatus = "accepted"
	ImportDuplicate ImportStatus = "duplicate"
	ImportRejected  ImportStatus = "rejected"
	ImportUnknown   ImportStatus = "unknown"
	ImportNotSent   ImportStatus = "not_sent"
)

type ImportResult struct {
	Status    ImportStatus
	PatientID string
	Message   string
}
