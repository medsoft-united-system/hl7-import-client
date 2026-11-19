package connection

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
	"github.com/medsoft-united-system/hl7-import-client/internal/ports"
)

type mllpProbe struct {
	address string
	tls     *tls.Config
}

func (p *mllpProbe) Probe(ctx context.Context, access domain.Credential) (ports.CertificateInfo, error) {
	var peer ports.CertificateInfo
	if !validCredential(access) {
		return peer, failure(domain.Unauthorized)
	}
	dialer := tls.Dialer{NetDialer: &net.Dialer{Timeout: 10 * time.Second}, Config: p.tls}
	raw, err := dialer.DialContext(ctx, "tcp", p.address)
	if err != nil {
		return peer, classify(err)
	}
	conn := raw.(*tls.Conn)
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	peer = certificateInfo(conn.ConnectionState())
	deadline := time.Now().Add(30 * time.Second)
	if end, ok := ctx.Deadline(); ok && end.Before(deadline) {
		deadline = end
	}
	if conn.SetDeadline(deadline) != nil {
		return peer, failure(domain.NetworkFailure)
	}
	id := "probe-" + rand.Text()
	now := time.Now().UTC().Format("20060102150405-0700")
	credential := base64.StdEncoding.EncodeToString([]byte(access.Value()))
	text := "MSH|^~\\&|MEDSOFT_IMPORT|LAB4_XML|HIS|MEDSOFT|" + now + "||NMD^N02^NMD_N02|" + id + "|P|2.8||||||UNICODE UTF-8\rUAC|JWT^JSON Web Token^99MEDSOFT|MedSoftDesktop^application^jwt^Base64^" + credential + "\rNCK|" + now + "\r"
	frame := append(append([]byte{0x0b}, []byte(text)...), 0x1c, 0x0d)
	if _, err = io.Copy(conn, bytes.NewReader(frame)); err != nil {
		return peer, probeIOError(ctx, err)
	}
	reply, err := readACK(conn)
	if err != nil {
		return peer, probeIOError(ctx, err)
	}
	return peer, validateProbeACK(reply, id)
}

func probeIOError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return classify(ctx.Err())
	}
	var known domain.ConnectionError
	if errors.As(err, &known) {
		return known
	}
	return classify(err)
}

func readACK(input io.Reader) ([]byte, error) {
	reader := bufio.NewReader(input)
	start, err := reader.ReadByte()
	if err != nil {
		return nil, err
	}
	if start != 0x0b {
		return nil, failure(domain.InvalidProtocol)
	}
	var payload []byte
	for {
		b, err := reader.ReadByte()
		if err != nil {
			return nil, err
		}
		if b == 0x1c {
			return finishACK(reader, payload)
		}
		if b == 0 || b == 0x0b || b == '\n' || len(payload) >= ports.MaxPayloadBytes {
			return nil, failure(domain.InvalidProtocol)
		}
		payload = append(payload, b)
	}
}
func finishACK(reader *bufio.Reader, payload []byte) ([]byte, error) {
	end, err := reader.ReadByte()
	if err != nil {
		return nil, err
	}
	if end != 0x0d || len(payload) == 0 || payload[len(payload)-1] != '\r' || !utf8.Valid(payload) || bytes.HasPrefix(payload, []byte{0xef, 0xbb, 0xbf}) {
		return nil, failure(domain.InvalidProtocol)
	}
	return payload, nil
}
func validateProbeACK(payload []byte, id string) error {
	segments := strings.Split(strings.TrimSuffix(string(payload), "\r"), "\r")
	if len(segments) < 2 || len(segments) > 3 {
		return failure(domain.InvalidProtocol)
	}
	msh := strings.Split(segments[0], "|")
	if len(msh) < 18 {
		return failure(domain.InvalidProtocol)
	}
	fields := map[int]string{0: "MSH", 1: "^~\\&", 2: "HIS", 3: "MEDSOFT", 4: "MEDSOFT_IMPORT", 5: "LAB4_XML", 8: "ACK^N02^ACK", 10: "P", 11: ports.HL7Version, 17: "UNICODE UTF-8"}
	for index, want := range fields {
		if msh[index] != want {
			return failure(domain.InvalidProtocol)
		}
	}
	if msh[9] == "" || msh[9] == id {
		return failure(domain.InvalidProtocol)
	}
	msa := strings.Split(segments[1], "|")
	if len(msa) != 4 || msa[0] != "MSA" || msa[2] != id {
		return failure(domain.InvalidProtocol)
	}
	if len(segments) == 3 && !strings.HasPrefix(segments[2], "ERR|") {
		return failure(domain.InvalidProtocol)
	}
	if msa[1] == "AR" && strings.HasPrefix(msa[3], "AUTH:") {
		return failure(domain.Unauthorized)
	}
	if msa[1] != "AA" || msa[3] != "CONNECTED" {
		return failure(domain.InvalidProtocol)
	}
	if len(segments) != 2 {
		return failure(domain.InvalidProtocol)
	}
	return nil
}
