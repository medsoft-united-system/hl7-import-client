// Package fakehis supplies an explicitly synthetic HTTPS and mTLS test peer.
// It is not a production HIS, JWT validator, clinical codec or persistence layer.
package fakehis

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
)

type Scenario uint8

const (
	Accept Scenario = iota
	Duplicate
	Validation
	InternalError
	RejectAccess
	WrongCorrelation
	InvalidResult
	NoACK
)

type Config struct {
	TrackPatients                 bool
	HTTPSHandler                  http.Handler
	RequestHTTPSClientCertificate bool
	Scenario                      Scenario
	FragmentReply                 bool
	ClientCommonName              string
	ClientExpired, ClientWrongEKU bool
	Role                          string
	IOTimeout                     time.Duration
}

// Stats contains safe metadata only; requests, UAC and credentials are absent.
type Stats struct {
	TokenRequests, RefreshRequests, ProbeRequests int
	Messages, CommittedPatients                   int
	LastControlID, ClientCertificateSHA256        string
}

type Server struct {
	t                     testing.TB
	config                Config
	certificates          certificates
	key                   domain.Credential
	https                 *httptest.Server
	listener              net.Listener
	ctx                   context.Context
	cancel                context.CancelFunc
	mu                    sync.Mutex
	session               domain.Session
	stats                 Stats
	connections           map[net.Conn]struct{}
	wg                    sync.WaitGroup
	closeOnce, commitOnce sync.Once
	committed             chan struct{}
	patients              map[string]string
	noACKNext             bool
}

func (*Server) String() string   { return "fake HIS [credentials hidden]" }
func (*Server) GoString() string { return "fake HIS [credentials hidden]" }

func Start(t testing.TB, config Config) *Server {
	t.Helper()
	if config.Scenario > NoACK {
		t.Fatal("unknown fake scenario")
	}
	if config.Role == "" {
		config.Role = "HL7Import"
	}
	if config.IOTimeout <= 0 {
		config.IOTimeout = 2 * time.Second
	}
	certs, err := createCertificates(config)
	if err != nil {
		t.Fatal("cannot generate temporary TLS identity")
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &Server{t: t, config: config, certificates: certs, key: domain.NewCredential("fake-api-key-" + rand.Text()), ctx: ctx, cancel: cancel, connections: make(map[net.Conn]struct{}), committed: make(chan struct{})}
	t.Cleanup(s.Close)
	s.https = httptest.NewUnstartedServer(s.authHandler())
	if config.HTTPSHandler != nil {
		s.https.Config.Handler = config.HTTPSHandler
	}
	s.https.Config.ErrorLog = log.New(io.Discard, "", 0)
	s.https.TLS = &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{certs.server}}
	if config.RequestHTTPSClientCertificate {
		s.https.TLS.ClientAuth = tls.RequestClientCert
	}
	s.https.StartTLS()
	s.listener, err = tls.Listen("tcp", "127.0.0.1:0", &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{certs.server}, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: certs.roots})
	if err != nil {
		t.Fatal("cannot listen on loopback for mTLS tests")
	}
	s.wg.Add(1)
	go s.accept()
	return s
}

func (s *Server) HTTPSURL() string           { return s.https.URL }
func (s *Server) MLLPAddress() string        { return s.listener.Addr().String() }
func (s *Server) APIKey() domain.Credential  { return s.key }
func (s *Server) CAPEM() []byte              { return slices.Clone(s.certificates.caPEM) }
func (s *Server) Committed() <-chan struct{} { return s.committed }

func (s *Server) ClientTLSConfig() *tls.Config {
	return &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: s.certificates.roots.Clone(), ServerName: "localhost", Certificates: []tls.Certificate{s.certificates.client}}
}

func (s *Server) HTTPSClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	// HTTPS intentionally has no client certificate: mTLS is MLLP-only.
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: s.certificates.roots.Clone()}
	client := &http.Client{Transport: transport, Timeout: s.config.IOTimeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	s.t.Cleanup(client.CloseIdleConnections)
	return client
}

func (s *Server) Snapshot() Stats {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stats
}

func (s *Server) Close() {
	s.closeOnce.Do(func() {
		s.cancel()
		if s.listener != nil {
			_ = s.listener.Close()
		}
		s.mu.Lock()
		for conn := range s.connections {
			_ = conn.Close()
		}
		s.mu.Unlock()
		if s.https != nil {
			s.https.Close()
		}
		s.wg.Wait()
	})
}

func (s *Server) accept() {
	defer s.wg.Done()
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		s.mu.Lock()
		s.connections[conn] = struct{}{}
		s.mu.Unlock()
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			defer conn.Close()
			defer func() { s.mu.Lock(); delete(s.connections, conn); s.mu.Unlock() }()
			s.serveConnection(conn.(*tls.Conn))
		}()
	}
}

func (s *Server) SetScenario(value Scenario) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.config.Scenario = value
}
func (s *Server) currentScenario() Scenario {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.config.Scenario
}
func (s *Server) NoACKForNextPatient() { s.mu.Lock(); defer s.mu.Unlock(); s.noACKNext = true }
