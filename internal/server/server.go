// Package server is the headless HTTP service for KoiSide.
// It must not import mygo, internal/desktop, or locales.
package server

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"koiside/pkg/account"
	"koiside/pkg/installer"
)

// Config configures the HTTP service.
type Config struct {
	// Token is the bearer token every API request must present.
	// An empty token rejects every API request.
	Token    string
	Accounts account.Manager
	Records  *installer.RecordStore
	Vault    *SessionVault
}

// Server serves the KoiSide HTTP API.
type Server struct {
	token    string
	started  time.Time
	accounts account.Manager
	records  *installer.RecordStore
	renewing chan struct{}
	vault    *SessionVault
}

// New creates a server with the given configuration.
func New(cfg Config) *Server {
	return &Server{
		token: cfg.Token, started: time.Now(), accounts: cfg.Accounts, records: cfg.Records,
		renewing: make(chan struct{}, 1), vault: cfg.Vault,
	}
}

// Handler returns the HTTP routes. /healthz is public; everything under
// /api/ requires the bearer token.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /api/v1/status", s.requireToken(s.status))
	mux.HandleFunc("POST /api/v1/devices/{udid}/apps/{bundle}/renew", s.requireToken(s.renew))
	mux.HandleFunc("GET /api/v1/auth/developer", s.requireToken(s.developerAuthStatus))
	mux.HandleFunc("PUT /api/v1/auth/developer", s.requireToken(s.syncDeveloperAuth))
	return mux
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) status(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"service":        "koiside-server",
		"uptime_seconds": int(time.Since(s.started).Seconds()),
	})
}

func (s *Server) requireToken(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("Authorization")
		token := strings.TrimPrefix(header, "Bearer ")
		if s.token == "" || token == header || subtle.ConstantTimeCompare([]byte(token), []byte(s.token)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		next(w, r)
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
