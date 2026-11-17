package ports

import (
	"context"

	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
)

// AuthClient is bound to one HTTPS profile by its constructor. Changing a
// profile must create a new client/session; credentials are not global.
type AuthClient interface {
	Token(context.Context, domain.Credential) (domain.Session, error)
	Refresh(context.Context, domain.Credential) (domain.Session, error)
	TestConnection(context.Context, domain.Credential) (domain.ServiceIdentity, error)
}
