package connection

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
	"github.com/medsoft-united-system/hl7-import-client/internal/ports"
)

type authClient struct {
	origin string
	http   *http.Client
	mu     sync.Mutex
	peer   ports.CertificateInfo
}

func (c *authClient) Close() { c.http.CloseIdleConnections() }

func classify(err error) error {
	if errors.Is(err, context.Canceled) {
		return failure(domain.OperationCanceled)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return failure(domain.RequestTimeout)
	}
	var cert *tls.CertificateVerificationError
	if errors.As(err, &cert) {
		return failure(domain.TLSFailure)
	}
	var network net.Error
	if errors.As(err, &network) && network.Timeout() {
		return failure(domain.RequestTimeout)
	}
	if strings.Contains(err.Error(), "tls:") {
		return failure(domain.TLSFailure)
	}
	return failure(domain.NetworkFailure)
}

func validCredential(value domain.Credential) bool {
	text := value.Value()
	if len(text) == 0 || len(text) > 16384 {
		return false
	}
	for _, r := range text {
		if r < 33 || r > 126 {
			return false
		}
	}
	return true
}

func (c *authClient) Certificate() ports.CertificateInfo {
	c.mu.Lock()
	defer c.mu.Unlock()
	result := c.peer
	result.DNSNames = append([]string(nil), result.DNSNames...)
	result.IPAddresses = append([]string(nil), result.IPAddresses...)
	return result
}

func (c *authClient) request(ctx context.Context, path string, credential domain.Credential, body any, target any) error {
	method := "GET"
	var raw []byte
	if body != nil {
		method = "POST"
		var err error
		raw, err = json.Marshal(body)
		if err != nil || len(raw) > 64<<10 {
			return failure(domain.InvalidProtocol)
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.origin+path, bytes.NewReader(raw))
	if err != nil {
		return failure(domain.InvalidProtocol)
	}
	req.GetBody = nil
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if !credential.Empty() {
		if !validCredential(credential) {
			return failure(domain.InvalidProtocol)
		}
		req.Header.Set("Authorization", "Bearer "+credential.Value())
	}
	response, err := c.http.Do(req)
	if err != nil {
		return classify(err)
	}
	defer response.Body.Close()
	if response.TLS != nil {
		c.mu.Lock()
		c.peer = certificateInfo(*response.TLS)
		c.mu.Unlock()
	}
	if response.StatusCode != 200 {
		return statusError(response.StatusCode)
	}
	contentType, _, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" {
		return failure(domain.InvalidProtocol)
	}
	raw, err = io.ReadAll(io.LimitReader(response.Body, (64<<10)+1))
	if err != nil {
		return classify(err)
	}
	if len(raw) > 64<<10 || decodeJSON(raw, target) != nil {
		return failure(domain.InvalidProtocol)
	}
	return nil
}

func statusError(status int) error {
	switch status {
	case 401:
		return failure(domain.Unauthorized)
	case 403:
		return failure(domain.Forbidden)
	case 408, 504:
		return failure(domain.RequestTimeout)
	default:
		if status >= 500 {
			return failure(domain.NetworkFailure)
		}
		return failure(domain.InvalidProtocol)
	}
}

// Reject duplicate keys and aliases of contract fields; unknown capabilities
// may be added to testConnection without breaking the client.
func decodeJSON(raw []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	opening, err := decoder.Token()
	if err != nil || opening != json.Delim('{') {
		return errors.New("object expected")
	}
	seen := map[string]bool{}
	known := []string{"accessToken", "refreshToken", "accessTokenExpiresAt", "refreshTokenExpiresAt", "status", "serviceAccountId", "role"}
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return err
		}
		name, ok := key.(string)
		if !ok || seen[name] {
			return errors.New("duplicate key")
		}
		seen[name] = true
		for _, field := range known {
			if strings.EqualFold(name, field) && name != field {
				return errors.New("field alias")
			}
		}
		var value json.RawMessage
		if decoder.Decode(&value) != nil {
			return errors.New("invalid JSON")
		}
	}
	if _, err := decoder.Token(); err != nil {
		return err
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return errors.New("trailing JSON")
	}
	return json.Unmarshal(raw, target)
}

type sessionDTO struct {
	AccessToken           string    `json:"accessToken"`
	RefreshToken          string    `json:"refreshToken"`
	AccessTokenExpiresAt  time.Time `json:"accessTokenExpiresAt"`
	RefreshTokenExpiresAt time.Time `json:"refreshTokenExpiresAt"`
}

func (c *authClient) session(ctx context.Context, path string, body any) (domain.Session, error) {
	var wire sessionDTO
	if err := c.request(ctx, path, domain.Credential{}, body, &wire); err != nil {
		return domain.Session{}, err
	}
	result := domain.Session{AccessToken: domain.NewCredential(wire.AccessToken), RefreshToken: domain.NewCredential(wire.RefreshToken), AccessTokenExpiresAt: wire.AccessTokenExpiresAt, RefreshTokenExpiresAt: wire.RefreshTokenExpiresAt}
	if !validCredential(result.AccessToken) || !validCredential(result.RefreshToken) || !result.AccessTokenExpiresAt.After(time.Now()) || !result.RefreshTokenExpiresAt.After(result.AccessTokenExpiresAt) {
		return domain.Session{}, failure(domain.InvalidProtocol)
	}
	return result, nil
}
func (c *authClient) Token(ctx context.Context, key domain.Credential) (domain.Session, error) {
	if !validCredential(key) {
		return domain.Session{}, failure(domain.CredentialMissing)
	}
	return c.session(ctx, "/api/service-auth/token", struct {
		APIKey string `json:"apiKey"`
	}{key.Value()})
}
func (c *authClient) Refresh(ctx context.Context, key domain.Credential) (domain.Session, error) {
	if !validCredential(key) {
		return domain.Session{}, failure(domain.Unauthorized)
	}
	return c.session(ctx, "/api/service-auth/refresh", struct {
		RefreshToken string `json:"refreshToken"`
	}{key.Value()})
}
func (c *authClient) TestConnection(ctx context.Context, key domain.Credential) (domain.ServiceIdentity, error) {
	var wire struct {
		Status string `json:"status"`
		ID     string `json:"serviceAccountId"`
		Role   string `json:"role"`
	}
	if err := c.request(ctx, "/api/testConnection", key, nil, &wire); err != nil {
		return domain.ServiceIdentity{}, err
	}
	if wire.Role != "HL7Import" {
		return domain.ServiceIdentity{}, failure(domain.WrongRole)
	}
	if wire.Status != "connected" || wire.ID == "" {
		return domain.ServiceIdentity{}, failure(domain.InvalidProtocol)
	}
	return domain.ServiceIdentity{ServiceAccountID: wire.ID, Role: wire.Role}, nil
}
