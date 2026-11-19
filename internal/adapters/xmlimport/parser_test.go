package xmlimport

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
	"os"
	"strings"
	"testing"
	"time"
)

func source(t *testing.T) string {
	t.Helper()
	b, e := os.ReadFile("../../../tests/fixtures/lab4/patients.xml")
	if e != nil {
		t.Fatal(e)
	}
	return string(b)
}
func TestTeacherXMLPreservesEveryValue(t *testing.T) {
	p, e := Parse(context.Background(), strings.NewReader(source(t)), "Europe/Moscow")
	if e != nil {
		t.Fatal(e)
	}
	var golden struct {
		Patients []struct {
			ExternalPatientId, FirstName, LastName, MiddleName, Sex, BirthDate string
			Diagnoses                                                          []struct{ Code, Title, DiagnosedAt string }
		}
	}
	raw, _ := os.ReadFile("../../../tests/fixtures/lab4/normalized-patients.json")
	if e = json.Unmarshal(raw, &golden); e != nil {
		t.Fatal(e)
	}
	var want []domain.Patient
	for _, g := range golden.Patients {
		x := domain.Patient{ExternalPatientID: g.ExternalPatientId, FirstName: g.FirstName, LastName: g.LastName, MiddleName: g.MiddleName, BirthDate: g.BirthDate, Sex: domain.SexMale}
		if g.Sex == "Female" {
			x.Sex = domain.SexFemale
		}
		for _, d := range g.Diagnoses {
			at, _ := time.Parse(time.RFC3339, d.DiagnosedAt)
			x.Diagnoses = append(x.Diagnoses, domain.Diagnosis{Code: d.Code, Title: d.Title, DiagnosedAt: at})
		}
		want = append(want, x)
	}
	if len(p) != 50 {
		t.Fatal("not 50 patients")
	}
	codes := map[string]bool{}
	count := 0
	for i := range p {
		actual, _ := json.Marshal(p[i])
		expected, _ := json.Marshal(want[i])
		if !bytes.Equal(actual, expected) {
			t.Fatalf("patient %d differs from C4 normalized DTO", i)
		}
		for _, d := range p[i].Diagnoses {
			count++
			codes[d.Code] = true
		}
	}
	if count != 100 || len(codes) != 25 {
		t.Fatal("wrong diagnosis counts")
	}
}
func TestRejectUnsafeOrInvalidXML(t *testing.T) {
	base := source(t)
	cases := []string{strings.Replace(base, "<Patients>", "<Patients xmlns=\"urn:bad\">", 1), "<!DOCTYPE Patients [<!ENTITY x SYSTEM \"file:///etc/passwd\">]>" + base, strings.Replace(base, "UTF-8", "windows-1251", 1), strings.Replace(base, "904512", "347821", 1), strings.Replace(base, "2023-05-14T10:20:00", "2023-02-30T10:20:00", 1), strings.Replace(base, "<sex>М</sex>", "<sex>X</sex>", 1), base + "<extra/>", base[:len(base)/2], strings.Repeat(" ", MaxFileBytes+1)}
	for i, v := range cases {
		if p, e := Parse(context.Background(), strings.NewReader(v), "Europe/Moscow"); e == nil || len(p) != 0 {
			t.Fatalf("invalid case %d accepted or returned partial data", i)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := Parse(ctx, strings.NewReader(base), "UTC"); e == nil {
		t.Fatal("canceled parser succeeded")
	}
}
func TestLocalTimeAndLeadingZeros(t *testing.T) {
	for _, text := range []string{"2024-03-31T02:30:00", "2024-10-27T02:30:00"} {
		if _, e := LocalTime(text, "Europe/Berlin"); e == nil {
			t.Fatal("ambiguous or nonexistent time accepted")
		}
	}
	xml := `<Patients><Patient><id>000042</id><firstName>Тест</firstName><lastName>Тест</lastName><patronymicName/><sex>Ж</sex><birthDate>2000-02-29</birthDate><diagnoses><diagnosis><diagnosed_at>2023-05-14T10:20:00</diagnosed_at><icdCode>I10</icdCode><icdTitle>Первый</icdTitle></diagnosis><diagnosis><diagnosed_at>2024-05-14T10:20:00</diagnosed_at><icdCode>I10</icdCode><icdTitle>Первый</icdTitle></diagnosis></diagnoses></Patient></Patients>`
	p, e := Parse(context.Background(), strings.NewReader(xml), "Europe/Moscow")
	if e != nil || len(p) != 1 || p[0].ExternalPatientID != "000042" || len(p[0].Diagnoses) != 2 {
		t.Fatal("values lost")
	}
}
