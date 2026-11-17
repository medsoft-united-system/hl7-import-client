package domain

import "time"

type Diagnosis struct {
	Code        string
	Title       string
	DiagnosedAt time.Time
}
