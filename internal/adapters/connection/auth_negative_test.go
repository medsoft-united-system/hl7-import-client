package connection

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
	"github.com/medsoft-united-system/hl7-import-client/internal/testsupport"
	"github.com/medsoft-united-system/hl7-import-client/internal/testsupport/fakehis"
)

func TestHTTPSFailuresAreSafeAndNeverRetried(t *testing.T) {
	for _, tc := range []struct {
		name              string
		status            int
		body, contentType string
		code              domain.ConnectionErrorCode
	}{
		{"401", 401, `{"error":"private-http-detail"}`, "application/json", domain.Unauthorized},
		{"403", 403, `{"error":"private-http-detail"}`, "application/json", domain.Forbidden},
		{"500", 500, "private-http-detail", "text/plain", domain.NetworkFailure},
		{"invalid-json", 200, `{private-http-detail`, "application/json", domain.InvalidProtocol},
		{"content-type", 200, `{}`, "text/html", domain.InvalidProtocol},
		{"missing-fields", 200, `{}`, "application/json", domain.InvalidProtocol},
		{"duplicates", 200, `{"accessToken":"one","accessToken":"two"}`, "application/json", domain.InvalidProtocol},
		{"alias", 200, `{"AccessToken":"one"}`, "application/json", domain.InvalidProtocol},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			s := fakehis.Start(t, fakehis.Config{HTTPSHandler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.Header().Set("Content-Type", tc.contentType)
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			})})
			p, err := NewFactory().Prepare(context.Background(), testsupport.Profile(t, s))
			if err != nil {
				t.Fatal(err)
			}
			defer p.Auth.Close()
			_, err = p.Auth.Token(context.Background(), s.APIKey())
			var known domain.ConnectionError
			if !errors.As(err, &known) || known.Code != tc.code || strings.Contains(err.Error(), "private-http-detail") || strings.Contains(err.Error(), s.APIKey().Value()) || calls.Load() != 1 {
				t.Fatal("unsafe/wrong/retried HTTP failure")
			}
		})
	}
}

func TestHTTPSNeverSendsClientCertificateOrFollowsRedirect(t *testing.T) {
	var targetCalls atomic.Int32
	target := fakehis.Start(t, fakehis.Config{HTTPSHandler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { targetCalls.Add(1); w.WriteHeader(200) })})
	var certificates atomic.Int32
	s := fakehis.Start(t, fakehis.Config{RequestHTTPSClientCertificate: true, HTTPSHandler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		certificates.Add(int32(len(r.TLS.PeerCertificates)))
		w.Header().Set("Location", target.HTTPSURL()+r.URL.Path)
		w.WriteHeader(307)
	})})
	p, err := NewFactory().Prepare(context.Background(), testsupport.Profile(t, s))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Auth.Close()
	if _, err = p.Auth.Token(context.Background(), s.APIKey()); err == nil {
		t.Fatal("redirect accepted")
	}
	if certificates.Load() != 0 || targetCalls.Load() != 0 {
		t.Fatal("client certificate disclosed or redirect followed")
	}
}

func TestHTTPSRejectsWrongRoleAndExpiration(t *testing.T) {
	s := fakehis.Start(t, fakehis.Config{Role: "LIS"})
	p, err := NewFactory().Prepare(context.Background(), testsupport.Profile(t, s))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Auth.Close()
	session, err := p.Auth.Token(context.Background(), s.APIKey())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.Auth.TestConnection(context.Background(), session.AccessToken); err == nil {
		t.Fatal("LIS role accepted for HL7 import")
	}
	bad := fakehis.Start(t, fakehis.Config{HTTPSHandler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"accessToken":"token","refreshToken":"refresh","accessTokenExpiresAt":%q,"refreshTokenExpiresAt":%q}`, time.Now().Add(-time.Hour).UTC().Format(time.RFC3339), time.Now().Add(time.Hour).UTC().Format(time.RFC3339))
	})})
	other, err := NewFactory().Prepare(context.Background(), testsupport.Profile(t, bad))
	if err != nil {
		t.Fatal(err)
	}
	defer other.Auth.Close()
	if _, err = other.Auth.Token(context.Background(), bad.APIKey()); err == nil {
		t.Fatal("expired session accepted")
	}
}

func TestHTTPSContextDeadline(t *testing.T) {
	release := make(chan struct{})
	s := fakehis.Start(t, fakehis.Config{HTTPSHandler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	})})
	t.Cleanup(func() { close(release) })
	p, err := NewFactory().Prepare(context.Background(), testsupport.Profile(t, s))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Auth.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	_, err = p.Auth.Token(ctx, s.APIKey())
	var known domain.ConnectionError
	if !errors.As(err, &known) || known.Code != domain.RequestTimeout {
		t.Fatal("deadline not classified")
	}
}

func TestDiagnosticSessionJSONHidesBothTokens(t *testing.T) {
	s := fakehis.Start(t, fakehis.Config{})
	p, err := NewFactory().Prepare(context.Background(), testsupport.Profile(t, s))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Auth.Close()
	session, err := p.Auth.Token(context.Background(), s.APIKey())
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(session)
	if strings.Contains(string(raw), session.AccessToken.Value()) || strings.Contains(string(raw), session.RefreshToken.Value()) {
		t.Fatal("session JSON exposed tokens")
	}
}
