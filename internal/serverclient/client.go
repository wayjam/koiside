// Package serverclient connects the desktop app to a configured KoiSide server.
package serverclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"koiside/pkg/account"
)

// Connection is the server address and API credential saved by the desktop.
type Connection struct {
	URL   string `json:"url"`
	Token string `json:"token"`
}

// Status describes the server's developer session sync capability.
type Status struct {
	Service       string `json:"service"`
	SyncEnabled   bool   `json:"sync_enabled"`
	SessionStored bool   `json:"session_stored"`
}

// HTTPError reports an unexpected server status without including its response body.
type HTTPError struct{ Code int }

func (e *HTTPError) Error() string {
	return fmt.Sprintf("KoiSide Server HTTP %d (%s)", e.Code, http.StatusText(e.Code))
}

// Client talks to one KoiSide HTTPS endpoint without following redirects.
type Client struct {
	endpoint string
	token    string
	http     http.Client
}

// New validates a server address and bearer token.
func New(cfg Connection) (*Client, error) {
	u, err := url.Parse(strings.TrimSpace(cfg.URL))
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, errors.New("an HTTPS server URL without credentials, query, or fragment is required")
	}
	token := strings.TrimSpace(cfg.Token)
	if token == "" || strings.ContainsAny(token, " \t\r\n") {
		return nil, errors.New("a server bearer token is required")
	}
	return &Client{
		endpoint: strings.TrimRight(u.String(), "/") + "/api/v1/auth/developer",
		token:    token,
		http: http.Client{
			Timeout: 45 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

// Check identifies KoiSide and checks whether synchronization is enabled.
func (c *Client) Check(ctx context.Context) (Status, error) {
	var status Status
	resp, err := c.request(ctx, http.MethodGet, nil, http.StatusOK)
	if err != nil {
		return status, err
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&status); err != nil || status.Service != "koiside-server" {
		return Status{}, errors.New("unexpected KoiSide server response")
	}
	return status, nil
}

// Sync sends the active developer session to the configured server.
func (c *Client) Sync(ctx context.Context, transfer account.DeveloperSessionTransfer) error {
	data, err := json.Marshal(transfer)
	if err != nil {
		return err
	}
	defer clear(data)
	resp, err := c.request(ctx, http.MethodPut, bytes.NewReader(data), http.StatusNoContent)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

func (c *Client) request(ctx context.Context, method string, body io.Reader, want int) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.endpoint, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != want {
		resp.Body.Close()
		return nil, &HTTPError{Code: resp.StatusCode}
	}
	return resp, nil
}
