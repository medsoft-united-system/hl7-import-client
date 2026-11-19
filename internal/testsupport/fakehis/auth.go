package fakehis

import (
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
)

func (s *Server) authHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/service-auth/token", s.issueToken)
	mux.HandleFunc("POST /api/service-auth/refresh", s.refreshToken)
	mux.HandleFunc("GET /api/testConnection", s.probe)
	return mux
}

func respond(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func decodeRequest(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var extra any
	if decoder.Decode(target) != nil || decoder.Decode(&extra) != io.EOF {
		respond(w, 400, map[string]string{"error": "invalid_request"})
		return false
	}
	return true
}

func (s *Server) issueToken(w http.ResponseWriter, r *http.Request) {
	var request struct {
		APIKey string `json:"apiKey"`
	}
	if !decodeRequest(w, r, &request) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stats.TokenRequests++
	if request.APIKey != s.key.Value() {
		respond(w, 401, map[string]string{"error": "unauthorized"})
		return
	}
	s.rotateSession(w)
}

func (s *Server) refreshToken(w http.ResponseWriter, r *http.Request) {
	var request struct {
		RefreshToken string `json:"refreshToken"`
	}
	if !decodeRequest(w, r, &request) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stats.RefreshRequests++
	if request.RefreshToken == "" || request.RefreshToken != s.session.RefreshToken.Value() || !s.session.RefreshTokenExpiresAt.After(time.Now()) {
		respond(w, 401, map[string]string{"error": "unauthorized"})
		return
	}
	s.rotateSession(w)
}

// Caller holds the mutex, so rotation replaces the pair atomically.
func (s *Server) rotateSession(w http.ResponseWriter) {
	now := time.Now().UTC()
	s.session = domain.Session{AccessToken: domain.NewCredential("fake-access-" + rand.Text()), RefreshToken: domain.NewCredential("fake-refresh-" + rand.Text()), AccessTokenExpiresAt: now.Add(10 * time.Minute), RefreshTokenExpiresAt: now.Add(time.Hour)}
	respond(w, 200, struct {
		AccessToken           string    `json:"accessToken"`
		AccessTokenExpiresAt  time.Time `json:"accessTokenExpiresAt"`
		RefreshToken          string    `json:"refreshToken"`
		RefreshTokenExpiresAt time.Time `json:"refreshTokenExpiresAt"`
	}{s.session.AccessToken.Value(), s.session.AccessTokenExpiresAt, s.session.RefreshToken.Value(), s.session.RefreshTokenExpiresAt})
}

func (s *Server) validAccess(value string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return value != "" && value == s.session.AccessToken.Value() && s.session.AccessTokenExpiresAt.After(time.Now())
}

func (s *Server) probe(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.stats.ProbeRequests++
	s.mu.Unlock()
	if !s.validAccess(safeBearer(r.Header.Get("Authorization"))) {
		respond(w, 401, map[string]string{"error": "unauthorized"})
		return
	}
	respond(w, 200, struct {
		Status           string `json:"status"`
		ServiceAccountID string `json:"serviceAccountId"`
		Role             string `json:"role"`
	}{"connected", "20000000-0000-4000-8000-000000000001", s.config.Role})
}

func safeBearer(value string) string {
	const prefix = "Bearer "
	if len(value) > len(prefix) && value[:len(prefix)] == prefix {
		return value[len(prefix):]
	}
	return ""
}
