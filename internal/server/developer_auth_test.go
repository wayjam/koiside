package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"koiside/pkg/account"
)

func TestDeveloperAuthRequiresTLSAndAuthorization(t *testing.T) {
	vault, err := OpenSessionVault(filepath.Join(t.TempDir(), "session.enc"), strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	handler := New(Config{Token: "secret", Vault: vault}).Handler()
	for _, tc := range []struct {
		name, url, token, body string
		want                   int
	}{
		{"no token", "https://test/api/v1/auth/developer", "", "{}", http.StatusUnauthorized},
		{"no TLS", "http://test/api/v1/auth/developer", "Bearer secret", "{}", http.StatusForbidden},
		{"invalid session", "https://test/api/v1/auth/developer", "Bearer secret", `{"session":"eA=="}`, http.StatusUnprocessableEntity},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPut, tc.url, strings.NewReader(tc.body))
			req.Header.Set("Authorization", tc.token)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
		})
	}
	if _, err := os.Stat(vault.path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("rejected requests created a vault: %v", err)
	}
}

func TestDeveloperAuthPersistsOnlyValidatedSession(t *testing.T) {
	file := filepath.Join(t.TempDir(), "session.enc")
	key := strings.Repeat("ab", 32)
	vault, err := OpenSessionVault(file, key)
	if err != nil {
		t.Fatal(err)
	}
	srv := New(Config{Token: "secret", Vault: vault})
	valid := account.DeveloperSessionTransfer{
		Session: []byte("developer-session-secret"), AnisetteURL: "https://anisette.invalid",
		AnisetteState: []byte("anisette-state-secret"),
	}
	validate := func(_ context.Context, transfer account.DeveloperSessionTransfer) error {
		if !reflect.DeepEqual(valid, transfer) {
			return errors.New("session rejected")
		}
		return nil
	}
	for _, tc := range []struct {
		input account.DeveloperSessionTransfer
		want  int
	}{{valid, http.StatusNoContent}, {account.DeveloperSessionTransfer{Session: []byte("replacement")}, http.StatusUnprocessableEntity}} {
		body, err := json.Marshal(tc.input)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPut, "https://test/api/v1/auth/developer", bytes.NewReader(body))
		rec := httptest.NewRecorder()
		srv.receiveDeveloperAuth(rec, req, validate)
		if rec.Code != tc.want {
			t.Fatalf("status = %d, want %d", rec.Code, tc.want)
		}
	}
	sealed, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if json.Valid(sealed) || bytes.Contains(sealed, valid.Session) || bytes.Contains(sealed, valid.AnisetteState) {
		t.Fatal("vault contains plaintext session data")
	}
	if _, err := OpenSessionVault(file, strings.Repeat("cd", 32)); err == nil {
		t.Fatal("vault opened with the wrong key")
	}
	reopened, err := OpenSessionVault(file, key)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := reopened.load()
	if err != nil || !reflect.DeepEqual(restored, valid) {
		t.Fatalf("original session was not restored: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "https://test/api/v1/auth/developer", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	New(Config{Token: "secret", Vault: reopened}).Handler().ServeHTTP(rec, req)
	var status struct {
		Stored bool `json:"session_stored"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &status) != nil || !status.Stored {
		t.Fatalf("stored session was not visible after restart (HTTP %d)", rec.Code)
	}
}
