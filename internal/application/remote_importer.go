package application

import (
	"context"
	"crypto/rand"
	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
	"github.com/medsoft-united-system/hl7-import-client/internal/ports"
	"strings"
	"time"
)

type RemoteImporter struct {
	connections *ConnectionService
	codec       ports.HL7Codec
}

func NewRemoteImporter(connections *ConnectionService, codec ports.HL7Codec) *RemoteImporter {
	return &RemoteImporter{connections: connections, codec: codec}
}
func (r *RemoteImporter) ImportPatient(ctx context.Context, p domain.Patient) (domain.ImportResult, error) {
	result := domain.ImportResult{Status: domain.ImportNotSent, Message: "Не отправлен."}
	start := time.Now()
	if e := domain.ValidatePatient(p); e != nil {
		result.Message = e.Error()
		return result, e
	}
	err := r.connections.WithSession(ctx, func(ctx context.Context, key domain.Credential, transport ports.MLLPClient) error {
		message, e := r.codec.EncodePatient(p, key, "import-"+rand.Text(), time.Now().UTC())
		if e != nil {
			return e
		}
		result.ControlID = message.ControlID
		exchange, e := transport.Exchange(ctx, message)
		result.CertificateSHA256 = exchange.PeerCertificate.SHA256Fingerprint
		if exchange.Transmission != ports.TransmissionNotStarted {
			result.RequestHL7 = message.Preview
			result.Status = domain.ImportUnknown
			result.Message = "Исход неизвестен: нет достоверного ACK. Автоматический повтор не выполняется."
		}
		if e != nil {
			return e
		}
		ack, e := r.codec.DecodeAck(exchange.Reply, message)
		if e != nil {
			return e
		}
		result.ResponseHL7 = ack.Preview
		result.ACKCode = string(ack.Code)
		switch ack.Code {
		case ports.AckAccepted:
			result.Status = domain.ImportAccepted
			result.PatientID = ack.Text
			result.Message = "Пациент импортирован."
		case ports.AckError:
			result.Status = domain.ImportRejected
			result.Message = ack.Text
			if strings.HasPrefix(ack.Text, "DUPLICATE:") {
				result.Status = domain.ImportDuplicate
			}
		case ports.AckRejected:
			result.Status = domain.ImportRejected
			result.Message = ack.Text
			if strings.HasPrefix(ack.Text, "AUTH:") {
				return domain.ConnectionError{Code: domain.Unauthorized}
			}
			return domain.ConnectionError{Code: domain.InvalidProtocol}
		}
		return nil
	})
	if err != nil {
		r.connections.Invalidate()
	}
	result.Duration = time.Since(start)
	if err != nil && result.Status == domain.ImportNotSent {
		result.Message = settingsSafeError(err)
	}
	return result, err
}
func settingsSafeError(err error) string { return publicError(err, domain.InvalidProtocol).Error() }
