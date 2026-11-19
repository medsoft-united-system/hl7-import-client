package ports

import (
	"context"
	"errors"

	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
)

var ErrNotFound = errors.New("settings item not found")

type ProfileStore interface {
	Load(context.Context) (domain.ConnectionProfile, error)
	Save(context.Context, domain.ConnectionProfile) error
}
type CredentialStore interface {
	Get(context.Context, string) (domain.StoredCredential, error)
	Put(context.Context, string, domain.StoredCredential) error
	Delete(context.Context, string) error
}
type AuthPeer interface {
	AuthClient
	Certificate() CertificateInfo
	Close()
}
type MLLPProber interface {
	Probe(context.Context, domain.Credential) (CertificateInfo, error)
}
type PreparedConnection struct {
	Profile   domain.ConnectionProfile
	Binding   string
	Auth      AuthPeer
	MLLP      MLLPProber
	Transport MLLPClient
}
type ConnectionFactory interface {
	Prepare(context.Context, domain.ConnectionProfile) (PreparedConnection, error)
}
