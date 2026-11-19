package domain

import (
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var diagnosisCode = regexp.MustCompile(`^[A-Z][0-9]{2}(\.[A-Z0-9]{1,4})?$`)

func validText(s string, max int, required bool) bool {
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > max || (required && strings.TrimSpace(s) == "") {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}
func ValidatePatient(p Patient) error {
	bad := func(field string) error { return errors.New("Проверьте поле: " + field + ".") }
	if !validText(p.ExternalPatientID, 64, true) {
		return bad("id")
	}
	if !validText(p.FirstName, 128, true) {
		return bad("firstName")
	}
	if !validText(p.LastName, 128, true) {
		return bad("lastName")
	}
	if !validText(p.MiddleName, 128, false) {
		return bad("patronymicName")
	}
	d, e := time.Parse("2006-01-02", p.BirthDate)
	if e != nil || d.Format("2006-01-02") != p.BirthDate {
		return bad("birthDate")
	}
	if p.Sex != SexMale && p.Sex != SexFemale && p.Sex != SexUnknown {
		return bad("sex")
	}
	if len(p.Diagnoses) > 100 {
		return bad("diagnoses (максимум 100)")
	}
	for _, d := range p.Diagnoses {
		if !diagnosisCode.MatchString(d.Code) || !validText(d.Title, 512, true) || d.DiagnosedAt.IsZero() {
			return bad("diagnosis")
		}
	}
	return nil
}
