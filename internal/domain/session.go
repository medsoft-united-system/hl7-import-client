package domain

import "time"

// Credential requires explicit access at the transport boundary. Ordinary
// formatting and JSON diagnostics must never contain its value.
type Credential struct{ value string }

func NewCredential(value string) Credential     { return Credential{value: value} }
func (c Credential) Value() string              { return c.value }
func (c Credential) Empty() bool                { return c.value == "" }
func (Credential) String() string               { return "[скрыто]" }
func (Credential) GoString() string             { return "[скрыто]" }
func (Credential) MarshalJSON() ([]byte, error) { return []byte(`"[скрыто]"`), nil }

type Session struct {
	AccessToken           Credential
	AccessTokenExpiresAt  time.Time
	RefreshToken          Credential
	RefreshTokenExpiresAt time.Time
}

type ServiceIdentity struct {
	ServiceAccountID string
	Role             string
}
