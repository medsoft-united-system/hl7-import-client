package hl7

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
	"github.com/medsoft-united-system/hl7-import-client/internal/ports"
	"os"
	"testing"
	"time"
)

func fixture(t *testing.T, n string) []byte {
	t.Helper()
	b, e := os.ReadFile("../../../tests/fixtures/lab4/" + n)
	if e != nil {
		t.Fatal(e)
	}
	return b
}
func TestFixturesIntegrity(t *testing.T) {
	var m struct {
		Files map[string]struct {
			SHA256    string
			SizeBytes int
		}
	}
	if e := json.Unmarshal(fixture(t, "manifest.json"), &m); e != nil {
		t.Fatal(e)
	}
	if len(m.Files) == 0 {
		t.Fatal("no manifest entries")
	}
	for name, v := range m.Files {
		b := fixture(t, name)
		if len(b) != v.SizeBytes || fmt.Sprintf("%x", sha256.Sum256(b)) != v.SHA256 {
			t.Fatalf("fixture changed: %s", name)
		}
	}
}
func TestEncodeMatchesSharedBytes(t *testing.T) {
	var manifest struct {
		Cases []struct {
			ID, Request, Frame, RequestMessageControlId string
			NormalizedPatient                           struct {
				File  string
				Index int
			}
		}
	}
	json.Unmarshal(fixture(t, "manifest.json"), &manifest)
	at, _ := time.Parse("20060102150405-0700", "20261113120000+0000")
	c := NewCodec()
	key := domain.NewCredential("lab4-fixture-access-token-not-valid")
	for _, tc := range manifest.Cases {
		if tc.ID != "accepted-no-diagnoses" && tc.ID != "accepted-multiple-diagnoses" && tc.ID != "accepted-escaped-synthetic" {
			continue
		}
		var g struct {
			Patients []struct {
				ExternalPatientId, FirstName, LastName, MiddleName, Sex, BirthDate string
				Diagnoses                                                          []struct{ Code, Title, DiagnosedAt string }
			}
		}
		json.Unmarshal(fixture(t, tc.NormalizedPatient.File), &g)
		v := g.Patients[tc.NormalizedPatient.Index]
		p := domain.Patient{ExternalPatientID: v.ExternalPatientId, FirstName: v.FirstName, LastName: v.LastName, MiddleName: v.MiddleName, BirthDate: v.BirthDate, Sex: domain.SexMale}
		if v.Sex == "Female" {
			p.Sex = domain.SexFemale
		}
		for _, d := range v.Diagnoses {
			date, _ := time.Parse(time.RFC3339, d.DiagnosedAt)
			p.Diagnoses = append(p.Diagnoses, domain.Diagnosis{Code: d.Code, Title: d.Title, DiagnosedAt: date})
		}
		msg, e := c.EncodePatient(p, key, tc.RequestMessageControlId, at)
		if e != nil || !bytes.Equal(msg.Body.Bytes(), fixture(t, tc.Request)) {
			t.Fatalf("wire mismatch %s: %v", tc.ID, e)
		}
	}
	msg, e := c.EncodeProbe(key, "lab4-probe-001", at)
	if e != nil || !bytes.Equal(msg.Body.Bytes(), fixture(t, "probe.hl7")) {
		t.Fatal("probe mismatch")
	}
}
func TestDecodeAllSharedACKs(t *testing.T) {
	var m struct {
		Cases []struct {
			ID, Response, RequestMessageControlId string
			ExpectedAck                           struct{ Code, Text string }
		}
	}
	json.Unmarshal(fixture(t, "manifest.json"), &m)
	c := NewCodec()
	for _, tc := range m.Cases {
		if tc.Response == "" {
			continue
		}
		kind := ports.PatientMessage
		if tc.ID == "probe" {
			kind = ports.ProbeMessage
		}
		raw := fixture(t, tc.Response)
		if bytes.Contains(raw, []byte("ACK^N02")) {
			kind = ports.ProbeMessage
		}
		ack, e := c.DecodeAck(ports.NewPayload(raw), ports.Message{Kind: kind, ControlID: tc.RequestMessageControlId})
		bad := tc.ID == "ack-correlation-mismatch" || tc.ID == "ack-invalid-result" || bytes.Contains(raw, []byte("not-a-valid-uuid"))
		if tc.Response == "ack-correlation-mismatch.hl7" || tc.Response == "ack-invalid-result.hl7" {
			bad = true
		}
		if bad {
			if e == nil {
				t.Fatalf("bad ACK accepted: %s", tc.ID)
			}
			continue
		}
		if e != nil || string(ack.Code) != tc.ExpectedAck.Code {
			t.Fatalf("ACK %s: %v", tc.ID, e)
		}
	}
}
