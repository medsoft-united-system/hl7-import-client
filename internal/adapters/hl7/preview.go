package hl7

import (
	"fmt"
	"github.com/medsoft-united-system/hl7-import-client/internal/ports"
	"strings"
	"unicode/utf8"
)

const maxPreviewBytes = 16 << 10

func limitPreview(text string) string {
	if len(text) <= maxPreviewBytes {
		return text
	}
	end := maxPreviewBytes
	for !utf8.RuneStart(text[end]) {
		end--
	}
	return text[:end] + "\n[Просмотр сокращён]"
}

// Called only with the canonical payload built by this codec. Mask before
// truncation so neither a complete nor a partial credential is retained.
func requestPreview(payload string) string {
	segments := strings.Split(strings.TrimSuffix(payload, "\r"), "\r")
	for i, segment := range segments {
		fields := strings.Split(segment, "|")
		switch fields[0] {
		case "UAC":
			segments[i] = "UAC|JWT^JSON Web Token^99MEDSOFT|MedSoftDesktop^application^jwt^Base64^[скрыто]"
		case "PID":
			fields[5] = "[фамилия]^[имя]^[отчество]"
			fields[7] = "[дата рождения скрыта]"
			segments[i] = strings.Join(fields, "|")
		}
	}
	return limitPreview(strings.Join(segments, "\n"))
}

// Project only fields already validated by DecodeAck. Never copy free remote
// text or optional MSH/ERR fields into the journal.
func acknowledgementPreview(msh []string, ack ports.Acknowledgement, hasERR bool) string {
	id := msh[9]
	if !uuid.MatchString(id) {
		id = "[ID ACK скрыт]"
	}
	text := fmt.Sprintf("MSH|^~\\&|HIS|MEDSOFT|MEDSOFT_IMPORT|LAB4_XML|%s||%s|%s|P|2.8||||||UNICODE UTF-8\nMSA|%s|%s|%s", msh[6], msh[8], id, ack.Code, ack.CorrelationID, ack.Text)
	if hasERR {
		text += "\nERR|[диагностика скрыта]"
	}
	return limitPreview(text)
}
