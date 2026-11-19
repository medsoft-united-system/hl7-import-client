package application

import (
	"context"
	"crypto/rand"
	"errors"
	"sync"
	"time"

	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
	"github.com/medsoft-united-system/hl7-import-client/internal/ports"
)

type ChannelReport struct {
	Checked, OK bool
	Certificate ports.CertificateInfo
	Error       error
}
type ConnectionReport struct {
	HTTPS, MLLP ChannelReport
	Connected   bool
	Error       error
}
type ConnectionSnapshot struct {
	Profile    domain.ConnectionProfile
	Report     ConnectionReport
	Warning    error
	Generation uint64
}

type ConnectionService struct {
	profiles   ports.ProfileStore
	keys       ports.CredentialStore
	factory    ports.ConnectionFactory
	operations sync.Mutex
	mu         sync.Mutex
	profile    domain.ConnectionProfile
	report     ConnectionReport
	warning    error
	session    domain.Session
	connection *ports.PreparedConnection
	cancel     context.CancelFunc
	generation uint64
	now        func() time.Time
}

func NewConnectionService(profiles ports.ProfileStore, keys ports.CredentialStore, factory ports.ConnectionFactory) *ConnectionService {
	return &ConnectionService{profiles: profiles, keys: keys, factory: factory, now: time.Now, profile: domain.ConnectionProfile{Name: "Клиника", HTTPSURL: "https://localhost:5201", MLLPHost: "localhost", MLLPPort: 2575, SourceTimeZone: "Europe/Moscow"}}
}
func (*ConnectionService) String() string   { return "[connection service; credentials hidden]" }
func (*ConnectionService) GoString() string { return "[connection service; credentials hidden]" }

func publicError(err error, fallback domain.ConnectionErrorCode) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) {
		return domain.ConnectionError{Code: domain.OperationCanceled}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return domain.ConnectionError{Code: domain.RequestTimeout}
	}
	var known domain.ConnectionError
	if errors.As(err, &known) {
		return known
	}
	return domain.ConnectionError{Code: fallback}
}

func (s *ConnectionService) Load(ctx context.Context) error {
	s.operations.Lock()
	defer s.operations.Unlock()
	p, err := s.profiles.Load(ctx)
	if errors.Is(err, ports.ErrNotFound) {
		return nil
	}
	if err != nil {
		return publicError(err, domain.StorageUnavailable)
	}
	s.Invalidate()
	s.mu.Lock()
	s.profile = p
	s.mu.Unlock()
	return nil
}

func cloneCertificate(info ports.CertificateInfo) ports.CertificateInfo {
	info.DNSNames = append([]string(nil), info.DNSNames...)
	info.IPAddresses = append([]string(nil), info.IPAddresses...)
	return info
}
func (s *ConnectionService) Snapshot() ConnectionSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	report := s.report
	report.HTTPS.Certificate = cloneCertificate(report.HTTPS.Certificate)
	report.MLLP.Certificate = cloneCertificate(report.MLLP.Certificate)
	return ConnectionSnapshot{Profile: s.profile, Report: report, Warning: s.warning, Generation: s.generation}
}
func (s *ConnectionService) Invalidate() {
	s.mu.Lock()
	cancel := s.cancel
	connection := s.connection
	s.generation++
	s.session = domain.Session{}
	s.connection = nil
	s.report = ConnectionReport{}
	s.warning = nil
	s.cancel = nil
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if connection != nil {
		connection.Auth.Close()
	}
}

func (s *ConnectionService) Save(ctx context.Context, p domain.ConnectionProfile, key domain.Credential) error {
	s.Invalidate()
	s.operations.Lock()
	defer s.operations.Unlock()
	prepared, err := s.factory.Prepare(ctx, p)
	if err != nil {
		return publicError(err, domain.InvalidProfile)
	}
	defer prepared.Auth.Close()
	old := s.Snapshot().Profile
	ref, created, err := s.keyForSave(ctx, old.CredentialRef, prepared.Binding, key)
	if err != nil {
		return err
	}
	p = prepared.Profile
	p.CredentialRef = ref
	if err = s.profiles.Save(ctx, p); err != nil {
		if created {
			_ = s.keys.Delete(context.Background(), ref)
		}
		return publicError(err, domain.StorageUnavailable)
	}
	var warning error
	if created && old.CredentialRef != "" && old.CredentialRef != ref {
		if s.keys.Delete(context.Background(), old.CredentialRef) != nil {
			warning = domain.ConnectionError{Code: domain.StorageUnavailable, Field: "Устаревшая запись Keychain"}
		}
	}
	s.mu.Lock()
	s.profile = p
	s.warning = warning
	s.mu.Unlock()
	return nil
}

func (s *ConnectionService) keyForSave(ctx context.Context, oldRef, binding string, key domain.Credential) (string, bool, error) {
	if key.Empty() {
		record, err := s.keys.Get(ctx, oldRef)
		if err != nil {
			if !errors.Is(err, ports.ErrNotFound) {
				return "", false, publicError(err, domain.StorageUnavailable)
			}
			return "", false, domain.ConnectionError{Code: domain.CredentialMissing}
		}
		if record.Binding != binding {
			return "", false, domain.ConnectionError{Code: domain.ProfileBindingMismatch}
		}
		return oldRef, false, nil
	}
	ref := "key-" + rand.Text()
	if err := s.keys.Put(ctx, ref, domain.StoredCredential{Binding: binding, Key: key}); err != nil {
		return "", false, publicError(err, domain.StorageUnavailable)
	}
	return ref, true, nil
}

func (s *ConnectionService) begin(parent context.Context) (context.Context, uint64, func()) {
	s.Invalidate()
	ctx, cancel := context.WithCancel(parent)
	s.mu.Lock()
	generation := s.generation
	s.cancel = cancel
	s.mu.Unlock()
	return ctx, generation, func() {
		cancel()
		s.mu.Lock()
		if s.generation == generation {
			s.cancel = nil
		}
		s.mu.Unlock()
	}
}

func (s *ConnectionService) Connect(parent context.Context) error {
	s.operations.Lock()
	defer s.operations.Unlock()
	ctx, generation, done := s.begin(parent)
	defer done()
	prepared, err := s.factory.Prepare(ctx, s.Snapshot().Profile)
	if err != nil {
		return s.publish(generation, nil, domain.Session{}, ConnectionReport{Error: publicError(err, domain.InvalidProfile)})
	}
	keep := false
	defer func() {
		if !keep {
			prepared.Auth.Close()
		}
	}()
	record, err := s.keys.Get(ctx, prepared.Profile.CredentialRef)
	if err != nil {
		return s.publish(generation, nil, domain.Session{}, ConnectionReport{Error: publicError(err, domain.CredentialMissing)})
	}
	if record.Binding != prepared.Binding {
		return s.publish(generation, nil, domain.Session{}, ConnectionReport{Error: domain.ConnectionError{Code: domain.ProfileBindingMismatch}})
	}
	report := ConnectionReport{HTTPS: ChannelReport{Checked: true}}
	session, err := prepared.Auth.Token(ctx, record.Key)
	if err == nil {
		_, err = prepared.Auth.TestConnection(ctx, session.AccessToken)
	}
	report.HTTPS.Certificate = prepared.Auth.Certificate()
	report.HTTPS.Error = publicError(err, domain.InvalidProtocol)
	report.HTTPS.OK = err == nil
	if err != nil {
		report.Error = report.HTTPS.Error
		return s.publish(generation, nil, domain.Session{}, report)
	}
	report.MLLP.Checked = true
	report.MLLP.Certificate, err = prepared.MLLP.Probe(ctx, session.AccessToken)
	report.MLLP.Error = publicError(err, domain.InvalidProtocol)
	report.MLLP.OK = err == nil
	report.Connected = report.HTTPS.OK && report.MLLP.OK
	report.Error = report.MLLP.Error
	if report.Connected {
		err = s.publish(generation, &prepared, session, report)
		keep = err == nil
		return err
	}
	return s.publish(generation, nil, domain.Session{}, report)
}

func (s *ConnectionService) publish(generation uint64, connection *ports.PreparedConnection, session domain.Session, report ConnectionReport) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.generation != generation {
		return domain.ConnectionError{Code: domain.OperationCanceled}
	}
	s.connection = connection
	s.session = session
	s.report = report
	return report.Error
}

// Access is for the future patient transport. It never logs in with API key;
// a failed refresh requires an explicit Connect by the operator.
func (s *ConnectionService) Access(parent context.Context) (domain.Credential, error) {
	s.operations.Lock()
	defer s.operations.Unlock()
	return s.accessLocked(parent)
}
func (s *ConnectionService) accessLocked(parent context.Context) (domain.Credential, error) {
	if parent.Err() != nil {
		return domain.Credential{}, publicError(parent.Err(), domain.OperationCanceled)
	}
	s.mu.Lock()
	connection := s.connection
	session := s.session
	generation := s.generation
	s.mu.Unlock()
	if connection == nil || session.AccessToken.Empty() {
		return domain.Credential{}, domain.ConnectionError{Code: domain.NotConnected}
	}
	if session.AccessTokenExpiresAt.After(s.now().Add(30 * time.Second)) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.generation != generation {
			return domain.Credential{}, domain.ConnectionError{Code: domain.OperationCanceled}
		}
		return session.AccessToken, nil
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	s.mu.Lock()
	if s.generation != generation {
		s.mu.Unlock()
		return domain.Credential{}, domain.ConnectionError{Code: domain.OperationCanceled}
	}
	s.cancel = cancel
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		if s.generation == generation {
			s.cancel = nil
		}
		s.mu.Unlock()
	}()
	var refreshed domain.Session
	var err error
	if !session.RefreshTokenExpiresAt.After(s.now()) {
		err = domain.ConnectionError{Code: domain.Unauthorized}
	} else {
		refreshed, err = connection.Auth.Refresh(ctx, session.RefreshToken)
	}
	if err == nil {
		_, err = connection.Auth.TestConnection(ctx, refreshed.AccessToken)
	}
	if err != nil {
		failure := publicError(err, domain.InvalidProtocol)
		s.mu.Lock()
		if s.generation == generation {
			s.session = domain.Session{}
			s.connection = nil
			s.report.Connected = false
			s.report.HTTPS.OK = false
			s.report.HTTPS.Error = failure
			s.report.Error = failure
		}
		s.mu.Unlock()
		connection.Auth.Close()
		return domain.Credential{}, failure
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.generation != generation {
		return domain.Credential{}, domain.ConnectionError{Code: domain.OperationCanceled}
	}
	s.session = refreshed
	return refreshed.AccessToken, nil
}

// WithSession pins a prepared transport and access token to one profile for a send.
// Invalidate cancels the whole exchange, including after the auth step.
func (s *ConnectionService) WithSession(parent context.Context, send func(context.Context, domain.Credential, ports.MLLPClient) error) error {
	s.operations.Lock()
	defer s.operations.Unlock()
	access, err := s.accessLocked(parent)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	s.mu.Lock()
	connection := s.connection
	generation := s.generation
	if connection == nil || connection.Transport == nil || s.session.AccessToken.Value() != access.Value() {
		s.mu.Unlock()
		return domain.ConnectionError{Code: domain.NotConnected}
	}
	s.cancel = cancel
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		if s.generation == generation {
			s.cancel = nil
		}
		s.mu.Unlock()
	}()
	return send(ctx, access, connection.Transport)
}
