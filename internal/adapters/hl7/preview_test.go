package hl7

import (
	"encoding/base64"
	"encoding/json"
	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
	"github.com/medsoft-united-system/hl7-import-client/internal/ports"
	"strings"
	"testing"
	"time"
)

func TestRequestPreviewMasksUACAndDirectIdentifiers(t *testing.T) {
	secret := "synthetic-private-access-preview-test"
	p := domain.Patient{ExternalPatientID: "000042", FirstName: "Иван", LastName: "Иванов", MiddleName: "Иванович", BirthDate: "2000-01-15", Sex: domain.SexMale}
	message, e := NewCodec().EncodePatient(p, domain.NewCredential(secret), "preview-001", time.Now().UTC())
	if e != nil {
		t.Fatal(e)
	}
	for _, value := range []string{secret, base64.StdEncoding.EncodeToString([]byte(secret)), "Иванов", "20000115"} {
		if strings.Contains(message.Preview, value) {
			t.Fatal("sensitive value in request preview")
		}
	}
	for _, want := range []string{"MSH|", "UAC|JWT^JSON Web Token^99MEDSOFT", "Base64^[скрыто]", "PID|||000042", "PV1||N"} {
		if !strings.Contains(message.Preview, want) {
			t.Fatalf("request preview missing %q", want)
		}
	}
	serialized, _ := json.Marshal(message)
	if strings.Contains(string(serialized), secret) || strings.Contains(string(serialized), base64.StdEncoding.EncodeToString([]byte(secret))) {
		t.Fatal("message serialization leaks access")
	}
	if !strings.Contains(string(message.Body.Bytes()), base64.StdEncoding.EncodeToString([]byte(secret))) {
		t.Fatal("preview changed the actual wire payload")
	}
}
func TestACKPreviewKeepsOutcomeWithoutRemoteDiagnostics(t *testing.T) {
	secret := "remote-secret-that-must-not-be-saved"
	raw := strings.ReplaceAll(string(fixture(t, "ack-auth-rejected.hl7")), "Доступ запрещён", secret)
	raw = strings.ReplaceAll(raw, "AUTH: доступ запрещён", "AUTH: "+secret)
	request := ports.Message{Kind: ports.PatientMessage, ControlID: "lab4-auth-rejected-001"}
	ack, e := NewCodec().DecodeAck(ports.NewPayload([]byte(raw)), request)
	if e != nil {
		t.Fatal(e)
	}
	if strings.Contains(ack.Preview, secret) || !strings.Contains(ack.Preview, "MSA|AR|") || !strings.Contains(ack.Preview, "ERR|[диагностика скрыта]") {
		t.Fatal("unsafe or incomplete ACK preview")
	}
}
