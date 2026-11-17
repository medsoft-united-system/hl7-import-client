package domain

type Sex string

const (
	SexMale    Sex = "M"
	SexFemale  Sex = "F"
	SexUnknown Sex = "U"
)

type Patient struct {
	ExternalPatientID string
	FirstName         string
	LastName          string
	MiddleName        string
	Sex               Sex
	BirthDate         string
	Diagnoses         []Diagnosis
}
