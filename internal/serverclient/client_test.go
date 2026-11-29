package serverclient

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"koiside/pkg/account"
)

func TestClientChecksAndSyncsOverHTTPS(t *testing.T) {
	received := make(chan account.DeveloperSessionTransfer, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/auth/developer", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(Status{Service: "koiside-server", SyncEnabled: true, SessionStored: true})
	})
	mux.HandleFunc("PUT /api/v1/auth/developer", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var synced account.DeveloperSessionTransfer
		if err := json.NewDecoder(r.Body).Decode(&synced); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		received <- synced
		w.WriteHeader(http.StatusNoContent)
	})
	ts := httptest.NewTLSServer(mux)
	defer ts.Close()
	client, err := New(Connection{URL: ts.URL, Token: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	client.http.Transport = ts.Client().Transport
	status, err := client.Check(context.Background())
	if err != nil || !status.SyncEnabled || !status.SessionStored {
		t.Fatalf("Check = %+v, %v", status, err)
	}
	transfer := account.DeveloperSessionTransfer{Session: []byte("session"), AnisetteURL: "https://anisette.invalid", AnisetteState: []byte("state")}
	if err := client.Sync(context.Background(), transfer); err != nil {
		t.Fatal(err)
	}
	synced := <-received
	if string(synced.Session) != "session" || string(synced.AnisetteState) != "state" {
		t.Fatalf("server received %+v", synced)
	}
}

func TestClientRejectsUnsafeConfigAndResponses(t *testing.T) {
	for _, cfg := range []Connection{
		{URL: "http://localhost:8443", Token: "secret"},
		{URL: "https://user@localhost:8443", Token: "secret"},
		{URL: "https://localhost:8443?x=1", Token: "secret"},
		{URL: "https://localhost:8443", Token: "bad token"},
	} {
		if _, err := New(cfg); err == nil {
			t.Errorf("New(%+v) accepted an unsafe configuration", cfg)
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/auth/developer", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/elsewhere", http.StatusFound)
	})
	mux.HandleFunc("PUT /api/v1/auth/developer", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "rejected", http.StatusUnprocessableEntity)
	})
	ts := httptest.NewTLSServer(mux)
	defer ts.Close()
	client, err := New(Connection{URL: ts.URL, Token: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	client.http.Transport = ts.Client().Transport
	var statusErr *HTTPError
	if _, err := client.Check(context.Background()); !errors.As(err, &statusErr) || statusErr.Code != http.StatusFound {
		t.Fatalf("redirect Check error = %v", err)
	}
	if err := client.Sync(context.Background(), account.DeveloperSessionTransfer{Session: []byte("x")}); !errors.As(err, &statusErr) || statusErr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("rejected Sync error = %v", err)
	}
	if strings.Contains(statusErr.Error(), "rejected") {
		t.Fatal("HTTPError leaked the server response body")
	}
}
