package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthzIsPublic(t *testing.T) {
	h := New(Config{Token: "secret"}).Handler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("healthz status = %d, want 200", rec.Code)
	}
}

func TestStatusRequiresBearerToken(t *testing.T) {
	h := New(Config{Token: "secret"}).Handler()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/status", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing token status = %d, want 401", rec.Code)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/status", nil)
	req.Header.Set("Authorization", "Bearer wrong")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong token status = %d, want 401", rec.Code)
	}
}

func TestStatusWithToken(t *testing.T) {
	h := New(Config{Token: "secret"}).Handler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/status", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}

func TestEmptyTokenRejectsEverything(t *testing.T) {
	h := New(Config{}).Handler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/status", nil)
	req.Header.Set("Authorization", "Bearer ")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("empty token status = %d, want 401", rec.Code)
	}
}

func TestRenewRequiresAuthorizationAndConfiguration(t *testing.T) {
	h := New(Config{Token: "secret"}).Handler()
	const path = "/api/v1/devices/phone/apps/com.example.app/renew"
	for _, tc := range []struct {
		token string
		want  int
	}{{"", http.StatusUnauthorized}, {"Bearer secret", http.StatusServiceUnavailable}} {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		req.Header.Set("Authorization", tc.token)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("renew status = %d, want %d", rec.Code, tc.want)
		}
	}
}
