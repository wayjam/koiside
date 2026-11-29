package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"koiside/pkg/account"
)

func (s *Server) developerAuthStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.TLS == nil {
		http.Error(w, "HTTPS required", http.StatusForbidden)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"service": "koiside-server", "sync_enabled": s.vault != nil,
		"session_stored": s.vault != nil && s.vault.present.Load(),
	})
}

func (s *Server) syncDeveloperAuth(w http.ResponseWriter, r *http.Request) {
	s.receiveDeveloperAuth(w, r, func(ctx context.Context, transfer account.DeveloperSessionTransfer) error {
		_, err := account.OpenDeveloperSession(ctx, transfer)
		return err
	})
}

func (s *Server) receiveDeveloperAuth(w http.ResponseWriter, r *http.Request, validate func(context.Context, account.DeveloperSessionTransfer) error) {
	w.Header().Set("Cache-Control", "no-store")
	if r.TLS == nil {
		http.Error(w, "HTTPS required", http.StatusForbidden)
		return
	}
	if s.vault == nil {
		http.Error(w, "developer session sync is disabled", http.StatusServiceUnavailable)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxSessionBytes))
	if err != nil {
		http.Error(w, "cannot read developer session", http.StatusBadRequest)
		return
	}
	defer clear(body)
	var transfer account.DeveloperSessionTransfer
	if err := json.Unmarshal(body, &transfer); err != nil || len(transfer.Session) == 0 {
		http.Error(w, "invalid developer session", http.StatusBadRequest)
		return
	}
	select {
	case s.renewing <- struct{}{}:
		defer func() { <-s.renewing }()
	default:
		http.Error(w, "a developer account operation is already running", http.StatusConflict)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
	defer cancel()
	defer clear(transfer.Session)
	defer clear(transfer.AnisetteState)
	if err := validate(ctx, transfer); err != nil {
		http.Error(w, "could not restore developer session with Apple", http.StatusUnprocessableEntity)
		return
	}
	if err := s.vault.save(transfer); err != nil {
		http.Error(w, "could not save developer session", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) renewalAccount(ctx context.Context, teamID string) (account.Manager, error) {
	if s.vault != nil && s.vault.present.Load() {
		transfer, err := s.vault.load()
		if err != nil {
			return nil, err
		}
		defer clear(transfer.Session)
		defer clear(transfer.AnisetteState)
		manager, err := account.OpenDeveloperSession(ctx, transfer)
		if err != nil {
			return nil, err
		}
		manager.Developer().SelectTeam(teamID)
		return manager, nil
	}
	if !s.accounts.Developer().SignedIn() {
		if err := s.accounts.RestoreDeveloperSession(ctx); err != nil {
			return nil, err
		}
	}
	return s.accounts, nil
}
