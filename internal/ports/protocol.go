package ports

import (
	"context"
	"slices"
	"time"

	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
)

const (
	ContractVersion = "C4-v1"
	HL7Version      = "2.8"
	HL7ImportRole   = "HL7Import"
	MaxPayloadBytes = 1 << 20
	MaxDiagnoses    = 100
)

// Payload can contain UAC, so it is never printable/JSON-serializable as raw
// bytes. Bytes returns a copy for explicit encoding or network I/O only.
type Payload struct{ bytes []byte }

func NewPayload(value []byte) Payload        { return Payload{bytes: slices.Clone(value)} }
func (p Payload) Bytes() []byte              { return slices.Clone(p.bytes) }
func (Payload) String() string               { return "[HL7 скрыто]" }
func (Payload) GoString() string             { return "[HL7 скрыто]" }
func (Payload) MarshalJSON() ([]byte, error) { return []byte(`"[HL7 скрыто]"`), nil }

type MessageKind string

const (
	PatientMessage MessageKind = "ADT^A28^ADT_A05"
	ProbeMessage   MessageKind = "NMD^N02^NMD_N02"
)

type Message struct {
	// Preview contains only a redacted display projection, never the raw UAC.
	Preview   string
	ControlID string
	Kind      MessageKind
	Body      Payload
}

type AcknowledgementCode string

const (
	AckAccepted AcknowledgementCode = "AA"
	AckError    AcknowledgementCode = "AE"
	AckRejected AcknowledgementCode = "AR"
)

// Text is decoded MSA-3 (UUID/CONNECTED or a safe profile error).
type Acknowledgement struct {
	// Preview contains validated fields and normalized error diagnostics.
	Preview       string
	Code          AcknowledgementCode
	CorrelationID string
	Text          string
}

type HL7Codec interface {
	EncodePatient(domain.Patient, domain.Credential, string, time.Time) (Message, error)
	EncodeProbe(domain.Credential, string, time.Time) (Message, error)
	DecodeAck(Payload, Message) (Acknowledgement, error)
}

type Transmission uint8

const (
	TransmissionNotStarted Transmission = iota
	TransmissionStarted
	TransmissionComplete
)

type CertificateInfo struct {
	Subject, Issuer, SerialNumber, SHA256Fingerprint string
	DNSNames                                         []string
	IPAddresses                                      []string
	NotBefore, NotAfter                              time.Time
}

type ExchangeResult struct {
	Reply           Payload
	Transmission    Transmission
	PeerCertificate CertificateInfo
}

// MLLPClient is bound to one mTLS profile, executes one exchange, and never
// retries. An error after transmission starts cannot establish non-delivery.
type MLLPClient interface {
	Exchange(context.Context, Message) (ExchangeResult, error)
}
