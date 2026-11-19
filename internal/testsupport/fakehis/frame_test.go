package fakehis

import (
	"bytes"
	"crypto/tls"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/medsoft-united-system/hl7-import-client/internal/ports"
)

func framed(payload []byte) []byte { return append(append([]byte{0x0b}, payload...), 0x1c, 0x0d) }

func TestFrameLimitsAndMalformedInputs(t *testing.T) {
	valid := []byte("MSH|test\r")
	for _, tc := range []struct {
		name  string
		frame []byte
	}{
		{"missing-start", []byte("MSH|test\r\x1c\r")},
		{"missing-final-cr", append([]byte{0x0b}, append(valid, 0x1c)...)},
		{"empty", framed(nil)},
		{"null", framed([]byte("MSH|\x00\r"))},
		{"newline", framed([]byte("MSH|test\n\r"))},
		{"invalid-utf8", framed([]byte{0xff, '\r'})},
		{"bom", framed(append([]byte{0xef, 0xbb, 0xbf}, valid...))},
		{"oversize", framed(append(bytes.Repeat([]byte{'x'}, ports.MaxPayloadBytes), '\r'))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := readFrame(bytes.NewReader(tc.frame)); err == nil {
				t.Fatal("malformed frame accepted")
			}
		})
	}
	limit := append(bytes.Repeat([]byte{'x'}, ports.MaxPayloadBytes-1), '\r')
	decoded, err := readFrame(bytes.NewReader(framed(limit)))
	if err != nil || !bytes.Equal(decoded, limit) {
		t.Fatal("exact payload limit rejected or changed")
	}
}

func TestUnsupportedTriggerKeepsACKEvent(t *testing.T) {
	s := Start(t, Config{})
	payload := requestPayload(token(t, s).AccessToken, "unsupported-trigger", true)
	payload = []byte(strings.Replace(string(payload), "NMD^N02^NMD_N02", "NMD^N01^NMD_N01", 1))
	ack, err := exchange(t, s, s.ClientTLSConfig(), payload)
	if err != nil || !bytes.Contains(ack, []byte("ACK^N01^ACK")) || !bytes.Contains(ack, []byte("MSA|AR|unsupported-trigger|PROTOCOL:")) || s.Snapshot().CommittedPatients != 0 {
		t.Fatal("unsupported event received an unrelated ACK or mutated patients")
	}
}

func TestIncompleteTLSFrameDoesNotGenerateACK(t *testing.T) {
	s := Start(t, Config{})
	conn, err := tls.Dial("tcp", s.MLLPAddress(), s.ClientTLSConfig())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(time.Second))
	if _, err = conn.Write([]byte("\x0bMSH|incomplete\r\x1c")); err != nil {
		t.Fatal(err)
	}
	if err = conn.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	ack, err := io.ReadAll(conn)
	if err != nil || len(ack) != 0 || s.Snapshot().Messages != 0 {
		t.Fatal("incomplete frame received an ACK or reached handler")
	}
}
