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
	if !utf8.ValidString(s) || utf16Length(strings.TrimSpace(s)) > max || (required && strings.TrimSpace(s) == "") {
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
	if !validText(p.FirstName, 64, true) {
		return bad("firstName")
	}
	if !validText(p.LastName, 64, true) {
		return bad("lastName")
	}
	if !validText(p.MiddleName, 64, false) {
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
		if !diagnosisCode.MatchString(d.Code) || !validText(d.Title, 256, true) || utf16Length(strings.TrimSpace(d.Title)) < 3 || d.DiagnosedAt.IsZero() {
			return bad("diagnosis: код или icdTitle (3–256 единиц UTF-16)")
		}
		if err := ValidateClinicalTimeOffset(d.DiagnosedAt); err != nil {
			return err
		}
	}
	return nil
}

// Match System.String.Length in HIS: supplementary Unicode characters use two UTF-16 units.
func utf16Length(s string) int {
	n := 0
	for _, r := range s {
		n++
		if r > 0xffff {
			n++
		}
	}
	return n
}
func ValidateClinicalTimeOffset(at time.Time) error {
	_, offset := at.Zone()
	if offset%60 != 0 {
		return errors.New("Поле diagnosed_at: смещение SourceTimeZone содержит секунды и не представимо в HL7 C4. Выберите совместимую зону или исправьте исходные данные.")
	}
	return nil
}
