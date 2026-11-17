package fakehis

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
)

func token(t *testing.T, s *Server) domain.Session {
	t.Helper()
	var wire struct {
		AccessToken, RefreshToken                   string
		AccessTokenExpiresAt, RefreshTokenExpiresAt time.Time
	}
	postJSON(t, s, "/api/service-auth/token", map[string]string{"apiKey": s.APIKey().Value()}, 200, &wire)
	return domain.Session{AccessToken: domain.NewCredential(wire.AccessToken), RefreshToken: domain.NewCredential(wire.RefreshToken), AccessTokenExpiresAt: wire.AccessTokenExpiresAt, RefreshTokenExpiresAt: wire.RefreshTokenExpiresAt}
}

func postJSON(t *testing.T, s *Server, path string, body any, want int, target any) {
	t.Helper()
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.HTTPSClient().Post(s.HTTPSURL()+path, "application/json", bytes.NewReader(encoded))
	if err != nil {
		t.Fatal("HTTPS request failed")
	}
	defer r.Body.Close()
	if r.StatusCode != want {
		t.Fatalf("HTTPS status %d, want %d", r.StatusCode, want)
	}
	if target != nil && json.NewDecoder(r.Body).Decode(target) != nil {
		t.Fatal("invalid auth JSON")
	}
}

func TestHTTPSAuthAndRefreshRotation(t *testing.T) {
	s := Start(t, Config{})
	postJSON(t, s, "/api/service-auth/token", map[string]string{"apiKey": "wrong"}, 401, nil)
	first := token(t, s)
	if first.AccessToken.Empty() || first.RefreshToken.Empty() || !first.AccessTokenExpiresAt.After(time.Now()) {
		t.Fatal("missing session")
	}
	probe := func(access domain.Credential, want int) {
		t.Helper()
		r, _ := http.NewRequest("GET", s.HTTPSURL()+"/api/testConnection", nil)
		r.Header.Set("Authorization", "Bearer "+access.Value())
		response, err := s.HTTPSClient().Do(r)
		if err != nil {
			t.Fatal("probe failed")
		}
		defer response.Body.Close()
		if response.StatusCode != want {
			t.Fatalf("probe status %d, want %d", response.StatusCode, want)
		}
		if want == 200 {
			var identity struct{ Role, ServiceAccountID string }
			if json.NewDecoder(response.Body).Decode(&identity) != nil || identity.Role != "HL7Import" || identity.ServiceAccountID == "" {
				t.Fatal("wrong identity")
			}
		}
	}
	probe(first.AccessToken, 200)
	var rotated struct{ AccessToken, RefreshToken string }
	postJSON(t, s, "/api/service-auth/refresh", map[string]string{"refreshToken": first.RefreshToken.Value()}, 200, &rotated)
	if rotated.AccessToken == first.AccessToken.Value() || rotated.RefreshToken == first.RefreshToken.Value() {
		t.Fatal("session did not rotate")
	}
	probe(first.AccessToken, 401)
	probe(domain.NewCredential(rotated.AccessToken), 200)
	postJSON(t, s, "/api/service-auth/refresh", map[string]string{"refreshToken": first.RefreshToken.Value()}, 401, nil)
}

func requestPayload(access domain.Credential, id string, probe bool) []byte {
	kind := "ADT^A28^ADT_A05"
	ending := "EVN||20261117120000+0000\rPID|||000042^^^LAB4_XML^PI||Учебный^Иван||20000115|M\rPV1||N\r"
	if probe {
		kind = "NMD^N02^NMD_N02"
		ending = "NCK|20261117120000+0000\r"
	}
	return []byte("MSH|^~\\&|MEDSOFT_IMPORT|LAB4_XML|HIS|MEDSOFT|20261117120000+0000||" + kind + "|" + id + "|P|2.8||||||UNICODE UTF-8\rUAC|JWT^JSON Web Token^99MEDSOFT|MedSoftDesktop^application^jwt^Base64^" + base64.StdEncoding.EncodeToString([]byte(access.Value())) + "\r" + ending)
}

func exchange(t *testing.T, s *Server, config *tls.Config, payload []byte) ([]byte, error) {
	t.Helper()
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: time.Second}, "tcp", s.MLLPAddress(), config)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(time.Second))
	frame := append([]byte{0x0b}, payload...)
	frame = append(frame, 0x1c, 0x0d)
	// Deliberately fragment the request into individual TCP writes.
	for _, b := range frame {
		if _, err = conn.Write([]byte{b}); err != nil {
			return nil, err
		}
	}
	return io.ReadAll(conn)
}

func TestRealMTLSExchangeScenarios(t *testing.T) {
	for _, tc := range []struct {
		name       string
		scenario   Scenario
		code, text string
		probe      bool
	}{
		{"accepted", Accept, "AA", "10000000-0000-4000-8000-000000000001", false},
		{"duplicate", Duplicate, "AE", "DUPLICATE:", false},
		{"validation", Validation, "AE", "VALIDATION:", false},
		{"internal", InternalError, "AE", "INTERNAL:", false},
		{"auth", RejectAccess, "AR", "AUTH:", false},
		{"probe", Accept, "AA", "CONNECTED", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := Start(t, Config{Scenario: tc.scenario, FragmentReply: true, ClientCommonName: "Other trusted CN"})
			session := token(t, s)
			payload := requestPayload(session.AccessToken, "test-001", tc.probe)
			ack, err := exchange(t, s, s.ClientTLSConfig(), payload)
			if err != nil {
				t.Fatal("mTLS exchange failed")
			}
			if !bytes.HasPrefix(ack, []byte{0x0b}) || !bytes.HasSuffix(ack, []byte{0x1c, 0x0d}) || !strings.Contains(string(ack), "MSA|"+tc.code+"|test-001|"+tc.text) {
				t.Fatal("invalid ACK/frame")
			}
			if strings.Contains(string(ack), session.AccessToken.Value()) || bytes.Contains(ack, []byte("UAC|")) {
				t.Fatal("ACK exposed credential")
			}
			if tc.scenario == RejectAccess && !bytes.Contains(ack, []byte("207^Application internal error^HL70357|E")) {
				t.Fatal("auth ACK missing ERR")
			}
			stats := s.Snapshot()
			if stats.Messages != 1 || stats.ClientCertificateSHA256 == "" {
				t.Fatal("actual certificate/message not captured")
			}
			wantCommitted := 0
			if tc.scenario == Accept && !tc.probe {
				wantCommitted = 1
			}
			if stats.CommittedPatients != wantCommitted {
				t.Fatal("unexpected patient mutation")
			}
		})
	}
}

func TestMTLSRejectsMissingClientCertificateAndWrongTrust(t *testing.T) {
	s := Start(t, Config{})
	session := token(t, s)
	for _, mode := range []string{"missing-client", "wrong-server-ca", "wrong-hostname", "untrusted-client", "expired-client", "wrong-client-eku", "tls12"} {
		t.Run(mode, func(t *testing.T) {
			peer := s
			cfg := s.ClientTLSConfig()
			switch mode {
			case "missing-client":
				cfg.Certificates = nil
			case "wrong-server-ca":
				cfg.RootCAs = x509.NewCertPool()
			case "wrong-hostname":
				cfg.ServerName = "wrong.invalid"
			case "untrusted-client":
				cfg.Certificates = Start(t, Config{}).ClientTLSConfig().Certificates
			case "expired-client":
				peer = Start(t, Config{ClientExpired: true})
				cfg = peer.ClientTLSConfig()
			case "wrong-client-eku":
				peer = Start(t, Config{ClientWrongEKU: true})
				cfg = peer.ClientTLSConfig()
			case "tls12":
				cfg.MinVersion, cfg.MaxVersion = tls.VersionTLS12, tls.VersionTLS12
			}
			if ack, err := exchange(t, peer, cfg, requestPayload(session.AccessToken, "tls-failure", false)); err == nil || len(ack) != 0 {
				t.Fatal("invalid TLS identity accepted")
			}
			if peer.Snapshot().Messages != 0 {
				t.Fatal("TLS refusal reached message handler")
			}
		})
	}
	if stats := s.Snapshot(); stats.Messages != 0 || stats.CommittedPatients != 0 {
		t.Fatal("TLS refusal reached the message handler")
	}
}

func TestServerDiagnosticsDoNotExposeCredentials(t *testing.T) {
	s := Start(t, Config{})
	session := token(t, s)
	for _, format := range []string{"%s", "%v", "%+v", "%#v"} {
		for _, value := range []any{s, s.Snapshot()} {
			text := fmt.Sprintf(format, value)
			for _, credential := range []domain.Credential{s.APIKey(), session.AccessToken, session.RefreshToken} {
				if strings.Contains(text, credential.Value()) {
					t.Fatal("fake server diagnostics exposed credential")
				}
			}
		}
	}
}

func TestMLLPAuthorizationIsIndependentOfCNAndChecksCurrentSession(t *testing.T) {
	wrongRole := Start(t, Config{Role: "LIS"})
	ack, err := exchange(t, wrongRole, wrongRole.ClientTLSConfig(), requestPayload(token(t, wrongRole).AccessToken, "wrong-role", false))
	if err != nil || !bytes.Contains(ack, []byte("MSA|AR|wrong-role|AUTH:")) {
		t.Fatal("wrong role reached import")
	}
	s := Start(t, Config{})
	first := token(t, s)
	var second struct{ AccessToken string }
	postJSON(t, s, "/api/service-auth/refresh", map[string]string{"refreshToken": first.RefreshToken.Value()}, 200, &second)
	ack, err = exchange(t, s, s.ClientTLSConfig(), requestPayload(first.AccessToken, "old-session", false))
	if err != nil || !bytes.Contains(ack, []byte("MSA|AR|old-session|AUTH:")) {
		t.Fatal("old access remained valid for MLLP")
	}
	ack, err = exchange(t, s, s.ClientTLSConfig(), requestPayload(domain.NewCredential(second.AccessToken), "current-session", false))
	if err != nil || !bytes.Contains(ack, []byte("MSA|AA|current-session|")) {
		t.Fatal("current session rejected")
	}
	if s.Snapshot().CommittedPatients != 1 || wrongRole.Snapshot().CommittedPatients != 0 {
		t.Fatal("authorization failure mutated patient count")
	}
}

func TestFaultsAndUnknownOutcomeAfterSimulatedCommit(t *testing.T) {
	for _, tc := range []struct {
		scenario Scenario
		contains string
	}{
		{WrongCorrelation, "MSA|AA|different-control-id|"},
		{InvalidResult, "MSA|AA|fault-001|not-a-uuid"},
	} {
		s := Start(t, Config{Scenario: tc.scenario})
		ack, err := exchange(t, s, s.ClientTLSConfig(), requestPayload(token(t, s).AccessToken, "fault-001", false))
		if err != nil || !bytes.Contains(ack, []byte(tc.contains)) {
			t.Fatal("configured invalid ACK was not emitted")
		}
	}
	s := Start(t, Config{Scenario: NoACK})
	session := token(t, s)
	conn, err := tls.Dial("tcp", s.MLLPAddress(), s.ClientTLSConfig())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	payload := requestPayload(session.AccessToken, "unknown-001", false)
	_, err = conn.Write(append(append([]byte{0x0b}, payload...), 0x1c, 0x0d))
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-s.Committed():
	case <-time.After(time.Second):
		t.Fatal("fake did not reach simulated commit")
	}
	_ = conn.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
	_, err = bufio.NewReader(conn).ReadByte()
	var timeout net.Error
	if !errors.As(err, &timeout) || !timeout.Timeout() {
		t.Fatal("expected ACK timeout after commit")
	}
	if stats := s.Snapshot(); stats.CommittedPatients != 1 || stats.Messages != 1 {
		t.Fatal("unexpected retry or mutation")
	}
}
