package xmlimport

import (
	"context"
	"fmt"
	"github.com/medsoft-united-system/hl7-import-client/internal/adapters/hl7"
	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
	"strings"
	"testing"
	"time"
)

func TestHISFieldBoundaries(t *testing.T) {
	for _, tc := range []struct {
		field, value string
		ok           bool
	}{{"firstName", strings.Repeat("Я", 64), true}, {"firstName", strings.Repeat("Я", 65), false}, {"lastName", strings.Repeat("A", 64), true}, {"lastName", strings.Repeat("A", 65), false}, {"patronymicName", strings.Repeat("A", 64), true}, {"patronymicName", strings.Repeat("A", 65), false}, {"firstName", strings.Repeat("😀", 32), true}, {"firstName", strings.Repeat("😀", 33), false}, {"icdTitle", "AA", false}, {"icdTitle", "АБВ", true}, {"icdTitle", strings.Repeat("Я", 256), true}, {"icdTitle", strings.Repeat("Я", 257), false}, {"icdTitle", strings.Repeat("😀", 128), true}, {"icdTitle", strings.Repeat("😀", 129), false}} {
		t.Run(fmt.Sprintf("%s-%d", tc.field, len(tc.value)), func(t *testing.T) {
			xml := source(t)
			start := "<" + tc.field + ">"
			a := strings.Index(xml, start) + len(start)
			b := strings.Index(xml[a:], "</"+tc.field+">") + a
			xml = xml[:a] + tc.value + xml[b:]
			p, e := Parse(context.Background(), strings.NewReader(xml), "Europe/Moscow")
			if tc.ok {
				if e != nil {
					t.Fatal(e)
				}
				for _, patient := range p {
					if _, e := hl7.NewCodec().EncodePatient(patient, domain.NewCredential("test-access"), "test-001", time.Now().UTC()); e != nil {
						t.Fatal(e)
					}
				}
			} else if e == nil || len(p) != 0 {
				t.Fatal("invalid XML accepted")
			}
		})
	}
	for _, title := range []string{"AA", strings.Repeat("A", 257)} {
		p := domain.Patient{ExternalPatientID: "1", FirstName: "Иван", LastName: "Иванов", Sex: domain.SexMale, BirthDate: "1980-01-01", Diagnoses: []domain.Diagnosis{{Code: "I10", Title: title, DiagnosedAt: time.Now()}}}
		if domain.ValidatePatient(p) == nil {
			t.Fatal("domain accepted bad title")
		}
		if _, e := hl7.NewCodec().EncodePatient(p, domain.NewCredential("access"), "test", time.Now()); e == nil {
			t.Fatal("codec accepted bad title")
		}
	}
}
func TestClinicalOffsetRepresentability(t *testing.T) {
	if _, e := LocalTime("1900-01-01T12:00:00", "Europe/Moscow"); e == nil {
		t.Fatal("second offset accepted")
	}
	p := domain.Patient{ExternalPatientID: "1", FirstName: "Иван", LastName: "Иванов", Sex: domain.SexMale, BirthDate: "1880-01-01", Diagnoses: []domain.Diagnosis{{Code: "I10", Title: "Гипертензия", DiagnosedAt: time.Date(1900, 1, 1, 12, 0, 0, 0, time.FixedZone("historical", 9017))}}}
	if _, e := hl7.NewCodec().EncodePatient(p, domain.NewCredential("access"), "test", time.Now()); e == nil {
		t.Fatal("codec silently truncated offset")
	}
	at, e := LocalTime("2023-05-14T10:20:00", "Europe/Moscow")
	if e != nil {
		t.Fatal(e)
	}
	p.Diagnoses[0].DiagnosedAt = at
	m, e := hl7.NewCodec().EncodePatient(p, domain.NewCredential("access"), "test", time.Now())
	if e != nil {
		t.Fatal(e)
	}
	for _, segment := range strings.Split(string(m.Body.Bytes()), "\r") {
		if strings.HasPrefix(segment, "DG1|") {
			stamp := strings.Split(segment, "|")[5]
			decoded, e := time.Parse("20060102150405-0700", stamp)
			if e != nil || !decoded.Equal(at) {
				t.Fatal("clinical instant shifted")
			}
		}
	}
	xml := strings.Replace(source(t), "2023-05-14T10:20:00", "1900-01-01T12:00:00", 1)
	if rows, e := Parse(context.Background(), strings.NewReader(xml), "Europe/Moscow"); e == nil || len(rows) != 0 || !strings.Contains(e.Error(), "diagnosed_at") {
		t.Fatal("XML did not reject unrepresentable clinical time")
	}
}
