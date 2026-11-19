package connection

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"

	"errors"
	"github.com/medsoft-united-system/hl7-import-client/internal/adapters/hl7"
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
	codec := hl7.NewCodec()
	message, err := codec.EncodeProbe(access, "probe-"+rand.Text(), time.Now().UTC())
	if err != nil {
		return ports.CertificateInfo{}, err
	}
	result, err := p.Exchange(ctx, message)
	if err != nil {
		return result.PeerCertificate, err
	}
	ack, err := codec.DecodeAck(result.Reply, message)
	if err == nil && ack.Code != ports.AckAccepted {
		if strings.HasPrefix(ack.Text, "AUTH:") {
			err = failure(domain.Unauthorized)
		} else {
			err = failure(domain.InvalidProtocol)
		}
	}
	return result.PeerCertificate, err
}
func (p *mllpProbe) Exchange(ctx context.Context, message ports.Message) (ports.ExchangeResult, error) {
	var result ports.ExchangeResult
	payload := message.Body.Bytes()
	if len(payload) == 0 || len(payload) > ports.MaxPayloadBytes || bytes.ContainsAny(payload, "\x00\x0b\x1c\n") || payload[len(payload)-1] != '\r' {
		return result, failure(domain.InvalidProtocol)
	}
	dialer := tls.Dialer{NetDialer: &net.Dialer{Timeout: 10 * time.Second}, Config: p.tls}
	raw, err := dialer.DialContext(ctx, "tcp", p.address)
	if err != nil {
		return result, classify(err)
	}
	conn := raw.(*tls.Conn)
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	result.PeerCertificate = certificateInfo(conn.ConnectionState())
	deadline := time.Now().Add(30 * time.Second)
	if end, ok := ctx.Deadline(); ok && end.Before(deadline) {
		deadline = end
	}
	if conn.SetDeadline(deadline) != nil {
		return result, failure(domain.NetworkFailure)
	}
	if ctx.Err() != nil {
		return result, classify(ctx.Err())
	}
	frame := append(append([]byte{0x0b}, payload...), 0x1c, 0x0d)
	// Once Write is attempted, a transport error cannot prove non-delivery.
	result.Transmission = ports.TransmissionStarted
	for len(frame) > 0 {
		n, e := conn.Write(frame)
		frame = frame[n:]
		if e != nil {
			return result, probeIOError(ctx, e)
		}
		if n == 0 {
			return result, failure(domain.NetworkFailure)
		}
	}
	result.Transmission = ports.TransmissionComplete
	reply, err := readACK(conn)
	if err != nil {
		return result, probeIOError(ctx, err)
	}
	result.Reply = ports.NewPayload(reply)
	return result, nil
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
