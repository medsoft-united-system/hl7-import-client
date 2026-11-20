package hl7

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
	"github.com/medsoft-united-system/hl7-import-client/internal/ports"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

type Codec struct{}

func NewCodec() *Codec { return &Codec{} }
func invalid() error   { return domain.ConnectionError{Code: domain.InvalidProtocol} }

var escape = strings.NewReplacer(`\`, `\E\`, "|", `\F\`, "^", `\S\`, "~", `\R\`, "&", `\T\`)
var identifier = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)
var uuid = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func envelope(key domain.Credential, id string, at time.Time, kind ports.MessageKind) (string, error) {
	if !identifier.MatchString(id) || at.IsZero() || key.Empty() || len(key.Value()) > 16384 {
		return "", invalid()
	}
	for _, r := range key.Value() {
		if r < 33 || r > 126 {
			return "", invalid()
		}
	}
	stamp := at.Format("20060102150405-0700")
	return "MSH|^~\\&|MEDSOFT_IMPORT|LAB4_XML|HIS|MEDSOFT|" + stamp + "||" + string(kind) + "|" + id + "|P|2.8||||||UNICODE UTF-8\rUAC|JWT^JSON Web Token^99MEDSOFT|MedSoftDesktop^application^jwt^Base64^" + base64.StdEncoding.EncodeToString([]byte(key.Value())) + "\r", nil
}
func (c *Codec) EncodePatient(p domain.Patient, key domain.Credential, id string, at time.Time) (ports.Message, error) {
	var m ports.Message
	if e := domain.ValidatePatient(p); e != nil {
		return m, e
	}
	text, e := envelope(key, id, at, ports.PatientMessage)
	if e != nil {
		return m, e
	}
	text += "EVN||" + at.Format("20060102150405-0700") + "\rPID|||" + escape.Replace(p.ExternalPatientID) + "^^^LAB4_XML^PI||" + escape.Replace(p.LastName) + "^" + escape.Replace(p.FirstName) + "^" + escape.Replace(p.MiddleName) + "||" + strings.ReplaceAll(p.BirthDate, "-", "") + "|" + string(p.Sex) + "\rPV1||N\r"
	for i, d := range p.Diagnoses {
		text += fmt.Sprintf("DG1|%d||%s^%s^I10||%s|U^Unspecified^99MEDSOFT\r", i+1, escape.Replace(d.Code), escape.Replace(d.Title), d.DiagnosedAt.Format("20060102150405-0700"))
	}
	if len(text) > ports.MaxPayloadBytes {
		return m, invalid()
	}
	return ports.Message{ControlID: id, Kind: ports.PatientMessage, Body: ports.NewPayload([]byte(text)), Preview: requestPreview(text)}, nil
}
func (c *Codec) EncodeProbe(key domain.Credential, id string, at time.Time) (ports.Message, error) {
	text, e := envelope(key, id, at, ports.ProbeMessage)
	if e != nil {
		return ports.Message{}, e
	}
	text += "NCK|" + at.Format("20060102150405-0700") + "\r"
	return ports.Message{ControlID: id, Kind: ports.ProbeMessage, Body: ports.NewPayload([]byte(text)), Preview: requestPreview(text)}, nil
}
func (c *Codec) DecodeAck(payload ports.Payload, request ports.Message) (ports.Acknowledgement, error) {
	var ack ports.Acknowledgement
	b := payload.Bytes()
	if len(b) == 0 || len(b) > ports.MaxPayloadBytes || b[len(b)-1] != '\r' || !utf8.Valid(b) || bytes.HasPrefix(b, []byte{239, 187, 191}) || bytes.ContainsAny(b, "\x00\x0b\x1c\n") {
		return ack, invalid()
	}
	segments := strings.Split(strings.TrimSuffix(string(b), "\r"), "\r")
	if len(segments) < 2 || len(segments) > 3 {
		return ack, invalid()
	}
	msh := strings.Split(segments[0], "|")
	if len(msh) != 18 {
		return ack, invalid()
	}
	trigger := "A28"
	if request.Kind == ports.ProbeMessage {
		trigger = "N02"
	} else if request.Kind != ports.PatientMessage {
		return ack, invalid()
	}
	expected := map[int]string{0: "MSH", 1: `^~\&`, 2: "HIS", 3: "MEDSOFT", 4: "MEDSOFT_IMPORT", 5: "LAB4_XML", 8: "ACK^" + trigger + "^ACK", 10: "P", 11: "2.8", 14: "", 15: "", 17: "UNICODE UTF-8"}
	for i, v := range expected {
		if msh[i] != v {
			return ack, invalid()
		}
	}
	if !identifier.MatchString(msh[9]) || msh[9] == request.ControlID {
		return ack, invalid()
	}
	if _, e := time.Parse("20060102150405-0700", msh[6]); e != nil {
		return ack, invalid()
	}
	msa := strings.Split(segments[1], "|")
	if len(msa) != 4 || msa[0] != "MSA" || msa[2] != request.ControlID {
		return ack, invalid()
	}
	ack = ports.Acknowledgement{Code: ports.AcknowledgementCode(msa[1]), CorrelationID: msa[2]}
	if len(segments) == 3 && !strings.HasPrefix(segments[2], "ERR|") {
		return ports.Acknowledgement{}, invalid()
	}
	switch ack.Code {
	case ports.AckAccepted:
		if len(segments) != 2 {
			return ack, invalid()
		}
		if trigger == "N02" {
			if msa[3] != "CONNECTED" {
				return ack, invalid()
			}
		} else if !uuid.MatchString(msa[3]) || msa[3] == "00000000-0000-0000-0000-000000000000" {
			return ack, invalid()
		}
		ack.Text = msa[3]
	case ports.AckError, ports.AckRejected:
		prefix, _, ok := strings.Cut(msa[3], ":")
		if !ok {
			return ack, invalid()
		}
		switch prefix {
		case "DUPLICATE":
			ack.Text = "DUPLICATE: пациент уже импортирован"
		case "VALIDATION":
			ack.Text = "VALIDATION: HIS отклонила данные пациента"
		case "INTERNAL":
			ack.Text = "INTERNAL: импорт не выполнен"
		case "AUTH":
			if ack.Code != ports.AckRejected || len(segments) != 3 {
				return ack, invalid()
			}
			ack.Text = "AUTH: доступ запрещён"
		case "PROTOCOL":
			ack.Text = "PROTOCOL: несовместимое сообщение"
		default:
			return ack, errors.New("Некорректная категория ACK.")
		}
	default:
		return ack, invalid()
	}
	ack.Preview = acknowledgementPreview(msh, ack, len(segments) == 3)
	return ack, nil
}
