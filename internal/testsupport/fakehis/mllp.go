package fakehis

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/medsoft-united-system/hl7-import-client/internal/ports"
)

var errFrame = errors.New("invalid synthetic MLLP frame")

// This bounded reader is a test-peer implementation. The production MLLP
// adapter will be implemented/tested independently in T5.
func readFrame(r io.Reader) ([]byte, error) {
	reader := bufio.NewReader(r)
	start, err := reader.ReadByte()
	if err != nil || start != 0x0b {
		return nil, errFrame
	}
	var payload []byte
	for {
		b, err := reader.ReadByte()
		if err != nil {
			return nil, errFrame
		}
		switch b {
		case 0x1c:
			return finishFrame(reader, payload)
		case 0, 0x0b, '\n':
			return nil, errFrame
		}
		if len(payload) >= ports.MaxPayloadBytes {
			return nil, errFrame
		}
		payload = append(payload, b)
	}
}

func finishFrame(reader *bufio.Reader, payload []byte) ([]byte, error) {
	end, err := reader.ReadByte()
	if err != nil || end != 0x0d {
		return nil, errFrame
	}
	if len(payload) == 0 || payload[len(payload)-1] != '\r' || !utf8.Valid(payload) || bytes.HasPrefix(payload, []byte{0xef, 0xbb, 0xbf}) {
		return nil, errFrame
	}
	return payload, nil
}

type incoming struct{ controlID, kind, access, patientID string }

// Only the agreed envelope is inspected here. No real patient/diagnosis
// validation, production JWT validation or XML mapping is implemented.
func parseEnvelope(payload []byte) (incoming, string) {
	segments := strings.Split(strings.TrimSuffix(string(payload), "\r"), "\r")
	result, rejection := parseHeader(segments[0])
	if rejection != "" {
		return result, rejection
	}
	if len(segments) < 2 {
		return result, "AUTH"
	}
	var ok bool
	result.access, ok = decodeCredential(segments[1])
	if !ok {
		return result, "AUTH"
	}
	if !supportedStructure(segments, result.kind) {
		return result, "PROTOCOL"
	}
	if result.kind == string(ports.PatientMessage) {
		pid := strings.Split(segments[3], "|")
		if len(pid) > 3 {
			result.patientID = strings.Split(pid[3], "^")[0]
		}
	}
	return result, ""
}

func readableControlID(msh []string) bool {
	return len(msh) >= 12 && msh[0] == "MSH" && msh[9] != "" && len(msh[9]) <= 128 && !strings.ContainsAny(msh[9], "^~\\&")
}

func parseHeader(segment string) (incoming, string) {
	msh := strings.Split(segment, "|")
	if !readableControlID(msh) {
		return incoming{}, "PROTOCOL"
	}
	result := incoming{controlID: msh[9], kind: msh[8]}
	required := []struct {
		index int
		value string
	}{
		{1, "^~\\&"}, {2, "MEDSOFT_IMPORT"}, {3, "LAB4_XML"}, {4, "HIS"}, {5, "MEDSOFT"},
		{10, "P"}, {11, ports.HL7Version}, {14, ""}, {15, ""}, {17, "UNICODE UTF-8"},
	}
	for _, field := range required {
		if len(msh) <= field.index || msh[field.index] != field.value {
			return result, "PROTOCOL"
		}
	}
	if _, err := time.Parse("20060102150405-0700", msh[6]); err != nil {
		return result, "PROTOCOL"
	}
	return result, ""
}

func decodeCredential(segment string) (string, bool) {
	uac := strings.Split(segment, "|")
	if len(uac) != 3 || uac[0] != "UAC" || uac[1] != "JWT^JSON Web Token^99MEDSOFT" {
		return "", false
	}
	ed := strings.Split(uac[2], "^")
	if len(ed) != 5 || strings.Join(ed[:4], "^") != "MedSoftDesktop^application^jwt^Base64" {
		return "", false
	}
	decoded, err := base64.StdEncoding.Strict().DecodeString(ed[4])
	if err != nil || len(decoded) == 0 || !utf8.Valid(decoded) {
		return "", false
	}
	return string(decoded), true
}

func supportedStructure(segments []string, kind string) bool {
	if kind == string(ports.ProbeMessage) {
		return len(segments) == 3 && strings.HasPrefix(segments[2], "NCK|")
	}
	if kind != string(ports.PatientMessage) || len(segments) < 5 || len(segments)-5 > ports.MaxDiagnoses {
		return false
	}
	for index, prefix := range []string{"EVN|", "PID|", "PV1|"} {
		if !strings.HasPrefix(segments[index+2], prefix) {
			return false
		}
	}
	for _, segment := range segments[5:] {
		if !strings.HasPrefix(segment, "DG1|") {
			return false
		}
	}
	return true
}

func (s *Server) serveConnection(conn *tls.Conn) {
	_ = conn.SetDeadline(time.Now().Add(s.config.IOTimeout))
	if conn.HandshakeContext(s.ctx) != nil {
		return
	}
	payload, err := readFrame(conn)
	if err != nil {
		return
	}
	frame := s.processPayload(payload, conn.ConnectionState())
	if frame != nil {
		s.writeReply(conn, frame)
	}
}

func (s *Server) processPayload(payload []byte, state tls.ConnectionState) []byte {
	if len(state.VerifiedChains) == 0 || len(state.PeerCertificates) == 0 {
		return nil
	}
	fingerprint := sha256.Sum256(state.PeerCertificates[0].Raw)
	s.mu.Lock()
	s.stats.Messages++
	s.stats.ClientCertificateSHA256 = hex.EncodeToString(fingerprint[:])
	s.mu.Unlock()
	message, rejection := parseEnvelope(payload)
	if message.controlID == "" {
		return nil
	}
	s.mu.Lock()
	s.stats.LastControlID = message.controlID
	s.mu.Unlock()
	if rejection == "" && !s.authorized(message.access) {
		rejection = "AUTH"
	}
	return s.replyFrame(message, rejection)
}

func (s *Server) authorized(access string) bool {
	return s.config.Role == ports.HL7ImportRole && s.currentScenario() != RejectAccess && s.validAccess(access)
}

func (s *Server) commitsPatient(message incoming, rejection string) bool {
	return rejection == "" && message.kind == string(ports.PatientMessage) && (s.currentScenario() == Accept || s.currentScenario() == NoACK)
}

func (s *Server) replyFrame(message incoming, rejection string) []byte {
	code, text := s.response(message, rejection)
	if s.commitsPatient(message, rejection) {
		s.mu.Lock()
		committed := true
		if s.config.TrackPatients {
			if s.patients == nil {
				s.patients = map[string]string{}
			}
			if _, exists := s.patients[message.patientID]; exists {
				code, text = "AE", "DUPLICATE: пациент уже импортирован"
				committed = false
			} else {
				text = fmt.Sprintf("10000000-0000-4000-8000-%012d", s.stats.CommittedPatients+1)
				s.patients[message.patientID] = text
			}
		}
		if committed {
			s.stats.CommittedPatients++
		}
		s.mu.Unlock()
		if committed {
			s.commitOnce.Do(func() { close(s.committed) })
		}
	}
	s.mu.Lock()
	noACK := s.noACKNext && message.kind == string(ports.PatientMessage)
	if noACK {
		s.noACKNext = false
	}
	s.mu.Unlock()
	if (s.currentScenario() == NoACK || noACK) && rejection == "" {
		<-s.ctx.Done()
		return nil
	}
	correlation := message.controlID
	if s.currentScenario() == WrongCorrelation && rejection == "" {
		correlation = "different-control-id"
	}
	return ackFrame(message, code, correlation, text, rejection == "AUTH")
}

func (s *Server) writeReply(conn *tls.Conn, frame []byte) {
	if s.config.FragmentReply {
		for _, b := range frame {
			if _, err := conn.Write([]byte{b}); err != nil {
				return
			}
		}
		return
	}
	_, _ = io.Copy(conn, bytes.NewReader(frame))
}

func (s *Server) response(message incoming, rejection string) (string, string) {
	if rejection == "AUTH" {
		return "AR", "AUTH: доступ запрещён"
	}
	if rejection != "" {
		return "AR", "PROTOCOL: неподдерживаемое сообщение"
	}
	if message.kind == string(ports.ProbeMessage) {
		if s.currentScenario() == InvalidResult {
			return "AA", "NOT_CONNECTED"
		}
		return "AA", "CONNECTED"
	}
	switch s.currentScenario() {
	case Duplicate:
		return "AE", "DUPLICATE: пациент уже импортирован"
	case Validation:
		return "AE", "VALIDATION: недопустимые данные"
	case InternalError:
		return "AE", "INTERNAL: импорт не выполнен"
	case InvalidResult:
		return "AA", "not-a-uuid"
	default:
		return "AA", "10000000-0000-4000-8000-000000000001"
	}
}

func ackFrame(message incoming, code, correlation, text string, authError bool) []byte {
	trigger := "A28"
	if parts := strings.Split(message.kind, "^"); len(parts) == 3 && parts[1] != "" {
		trigger = parts[1]
	}
	now := time.Now().UTC().Format("20060102150405-0700")
	payload := fmt.Sprintf("MSH|^~\\&|HIS|MEDSOFT|MEDSOFT_IMPORT|LAB4_XML|%s||ACK^%s^ACK|ack-%s|P|2.8||||||UNICODE UTF-8\rMSA|%s|%s|%s\r", now, trigger, correlation, code, correlation, text)
	if authError {
		payload += "ERR|||207^Application internal error^HL70357|E|||Доступ запрещён\r"
	}
	return append(append([]byte{0x0b}, []byte(payload)...), 0x1c, 0x0d)
}
