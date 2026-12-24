package appleauth

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"howett.net/plist"
)

const (
	// DefaultAnisetteV3URL is the default community-compatible Anisette v3 endpoint.
	// Only provisioning/header metadata is sent here; Apple ID passwords are never sent to Anisette servers.
	DefaultAnisetteV3URL = "https://mac-ani.jkcoxson.com"
	AnisetteStateKey     = "anisette_state"
)

// DefaultAnisetteV3Fallbacks lists community-compatible Anisette v3 endpoints tried in order
// when the configured primary server is unreachable or returns a transient server error.
var DefaultAnisetteV3Fallbacks = []string{
	"https://mac-ani.jkcoxson.com",
	"https://new.ani.sidestore.io",
	"https://ani.sidestore.io",
}

// DefaultMacClientInfo mimics a modern macOS AuthKit client for Xcode token & developer portal calls.
var DefaultMacClientInfo = ClientInfo{
	ClientInfo: "<MacBookPro18,3> <Mac OS X;26.6;25F84> <com.apple.AuthKit/1 (com.apple.akd/1.0)>",
	UserAgent:  "AuthKit/1 (Macintosh; OS X 26.6) (com.apple.akd/1.0)",
}

// Storage persists non-password state such as Anisette provisioning data.
type Storage interface {
	Get(key string) ([]byte, error)
	Set(key string, value []byte) error
	Delete(key string) error
}

// MemoryStorage is an in-memory Storage implementation for tests.
type MemoryStorage struct {
	mu   sync.Mutex
	data map[string][]byte
}

func NewMemoryStorage() *MemoryStorage {
	return &MemoryStorage{data: map[string][]byte{}}
}

func (m *MemoryStorage) Get(key string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.data[key]
	if !ok {
		return nil, nil
	}
	cp := make([]byte, len(v))
	copy(cp, v)
	return cp, nil
}

func (m *MemoryStorage) Set(key string, value []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := make([]byte, len(value))
	copy(cp, value)
	m.data[key] = cp
	return nil
}

func (m *MemoryStorage) Delete(key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.data, key)
	return nil
}

// ClientInfo describes the platform identity headers required by GrandSlam.
type ClientInfo struct {
	ClientInfo string `json:"client_info"`
	UserAgent  string `json:"user_agent"`
}

func (info ClientInfo) forApple() ClientInfo {
	if strings.Contains(info.ClientInfo, "com.apple.dt.Xcode") {
		return DefaultMacClientInfo
	}
	info.ClientInfo = strings.ReplaceAll(info.ClientInfo, "<macOS;", "<Mac OS X;")
	if _, version, ok := strings.Cut(info.ClientInfo, "<Mac OS X;10."); ok {
		version, _, _ = strings.Cut(version, ";")
		minor, _, _ := strings.Cut(version, ".")
		if n, err := strconv.Atoi(minor); err == nil && n >= 0 && n < 13 {
			return DefaultMacClientInfo
		}
	}
	return info
}

// AnisetteData holds one-time machine attestation headers for Apple requests.
type AnisetteData struct {
	MachineID              string
	OneTimePassword        string
	RoutingInfo            string
	DeviceDescription      string
	DeviceUniqueIdentifier string
	LocalUserID            string
	SerialNumber           string
	GeneratedAt            time.Time
}

// ApplyHeaders adds the required X-Apple-I-* and X-Mme-* headers to req.
func (d AnisetteData) ApplyHeaders(h http.Header) {
	t := d.GeneratedAt.UTC()
	if t.IsZero() {
		t = time.Now().UTC()
	}
	h.Set("X-Apple-I-Client-Time", t.Format("2006-01-02T15:04:05Z"))
	h.Set("X-Apple-I-TimeZone", "UTC")
	h.Set("X-Apple-Locale", "en_US")
	h.Set("X-Apple-I-MD", d.OneTimePassword)
	h.Set("X-Apple-I-MD-M", d.MachineID)
	h.Set("X-Apple-I-MD-RINFO", d.RoutingInfo)
	h.Set("X-Apple-I-MD-LU", d.LocalUserID)
	h.Set("X-Mme-Device-Id", d.DeviceUniqueIdentifier)
	if d.SerialNumber != "" {
		h.Set("X-Apple-I-SRL-NO", d.SerialNumber)
	}
}

// ClientProvidedData builds the GrandSlam "cpd" plist dictionary.
func (d AnisetteData) ClientProvidedData() map[string]any {
	t := d.GeneratedAt.UTC()
	if t.IsZero() {
		t = time.Now().UTC()
	}
	srl := d.SerialNumber
	if srl == "" {
		srl = "0"
	}
	return map[string]any{
		"bootstrap":                 true,
		"icscrec":                   true,
		"loc":                       "en_US",
		"pbe":                       false,
		"prkgen":                    true,
		"svct":                      "iTunes",
		"X-Apple-I-Client-Time":     t.Format("2006-01-02T15:04:05Z"),
		"X-Apple-Locale":            "en_US",
		"X-Apple-I-TimeZone":        "UTC",
		"X-Apple-I-MD":              d.OneTimePassword,
		"X-Apple-I-MD-M":            d.MachineID,
		"X-Apple-I-MD-RINFO":        d.RoutingInfo,
		"X-Apple-I-MD-LU":           d.LocalUserID,
		"X-Apple-I-SRL-NO":          srl,
		"X-Mme-Device-Id":           d.DeviceUniqueIdentifier,
		"X-Apple-I-Device-UserMode": "0",
	}
}

// AnisetteProvider supplies Anisette headers and handles provisioning/resync.
type AnisetteProvider interface {
	GetClientInfo(ctx context.Context) (ClientInfo, error)
	GetAnisetteData(ctx context.Context, gs *GrandSlamClient) (AnisetteData, error)
	Resync(ctx context.Context, gs *GrandSlamClient, sim string) (AnisetteData, error)
	Reset(ctx context.Context) error
}

type anisetteState struct {
	KeychainIdentifier []byte `plist:"keychain_identifier"`
	ADIPB              []byte `plist:"adi_pb,omitempty"`
}

func newAnisetteState() (*anisetteState, error) {
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return nil, err
	}
	return &anisetteState{KeychainIdentifier: id}, nil
}

func (s *anisetteState) provisioned() bool {
	return len(s.KeychainIdentifier) == 16 && len(s.ADIPB) > 0
}

func (s *anisetteState) mdLU() string {
	sum := sha256.Sum256(s.KeychainIdentifier)
	return hex.EncodeToString(sum[:])
}

func (s *anisetteState) deviceID() string {
	b := s.KeychainIdentifier
	if len(b) != 16 {
		return ""
	}
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// RemoteV3AnisetteProvider talks to an Anisette v3 server over HTTP and WebSocket,
// automatically failing over across fallback endpoints on network or server errors.
type RemoteV3AnisetteProvider struct {
	mu                 sync.Mutex
	url                string
	fallbackURLs       []string
	serialNumber       string
	storage            Storage
	httpClient         *http.Client
	clientInfoOverride *ClientInfo
	state              *anisetteState
}

type anisetteEndpointError struct {
	err error
}

func (e *anisetteEndpointError) Error() string { return e.err.Error() }
func (e *anisetteEndpointError) Unwrap() error { return e.err }

func normalizeAnisetteURL(serverURL string) string {
	u := strings.TrimSpace(serverURL)
	if u == "" {
		u = DefaultAnisetteV3URL
	}
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		u = "https://" + u
	}
	return strings.TrimRight(u, "/")
}

func isFailoverHTTPStatus(code int) bool {
	return code == http.StatusRequestTimeout || code == http.StatusNotFound || code == http.StatusTooManyRequests || code >= 500
}

// NewRemoteV3AnisetteProvider creates a remote Anisette v3 provider with automatic fallback endpoints.
func NewRemoteV3AnisetteProvider(serverURL string, storage Storage) *RemoteV3AnisetteProvider {
	u := normalizeAnisetteURL(serverURL)
	if storage == nil {
		storage = NewMemoryStorage()
	}
	override := DefaultMacClientInfo
	return &RemoteV3AnisetteProvider{
		url:                u,
		fallbackURLs:       append([]string(nil), DefaultAnisetteV3Fallbacks...),
		serialNumber:       "0",
		storage:            storage,
		httpClient:         &http.Client{Timeout: 30 * time.Second},
		clientInfoOverride: &override,
	}
}

func (p *RemoteV3AnisetteProvider) URL() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.url
}

func (p *RemoteV3AnisetteProvider) SetURL(serverURL string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.url = normalizeAnisetteURL(serverURL)
}

// SetFallbackURLs overrides the ordered fallback Anisette v3 endpoints.
// Passing nil or an empty slice disables automatic failover.
func (p *RemoteV3AnisetteProvider) SetFallbackURLs(urls []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(urls) == 0 {
		p.fallbackURLs = nil
		return
	}
	out := make([]string, 0, len(urls))
	for _, raw := range urls {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		out = append(out, normalizeAnisetteURL(raw))
	}
	p.fallbackURLs = out
}

func (p *RemoteV3AnisetteProvider) candidateURLs() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	seen := map[string]struct{}{}
	out := make([]string, 0, 1+len(p.fallbackURLs))
	if p.url != "" {
		seen[p.url] = struct{}{}
		out = append(out, p.url)
	}
	for _, fb := range p.fallbackURLs {
		if fb == "" {
			continue
		}
		if _, ok := seen[fb]; ok {
			continue
		}
		seen[fb] = struct{}{}
		out = append(out, fb)
	}
	return out
}

func (p *RemoteV3AnisetteProvider) promoteActiveURL(candidate string) {
	if candidate == "" {
		return
	}
	p.mu.Lock()
	p.url = candidate
	p.mu.Unlock()
}

func (p *RemoteV3AnisetteProvider) SetClientInfoOverride(info *ClientInfo) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if info == nil {
		p.clientInfoOverride = nil
		return
	}
	cp := *info
	p.clientInfoOverride = &cp
}

func (p *RemoteV3AnisetteProvider) Reset(context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.state = nil
	if p.storage != nil {
		return p.storage.Delete(AnisetteStateKey)
	}
	return nil
}

func (p *RemoteV3AnisetteProvider) GetClientInfo(ctx context.Context) (ClientInfo, error) {
	p.mu.Lock()
	override := p.clientInfoOverride
	client := p.httpClient
	p.mu.Unlock()

	if override != nil {
		return *override, nil
	}
	candidates := p.candidateURLs()
	var lastErr error
	for idx, base := range candidates {
		if err := ctx.Err(); err != nil {
			return ClientInfo{}, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/v3/client_info", nil)
		if err != nil {
			return ClientInfo{}, err
		}
		resp, err := client.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("appleauth: anisette client_info failed: %w", err)
			continue
		}
		var info ClientInfo
		status := resp.StatusCode
		decErr := error(nil)
		if status >= 200 && status < 300 {
			decErr = json.NewDecoder(resp.Body).Decode(&info)
		}
		_ = resp.Body.Close()
		if status < 200 || status >= 300 {
			lastErr = fmt.Errorf("appleauth: anisette client_info HTTP %d", status)
			if isFailoverHTTPStatus(status) {
				continue
			}
			return ClientInfo{}, lastErr
		}
		if decErr != nil {
			lastErr = fmt.Errorf("appleauth: invalid anisette client_info: %w", decErr)
			continue
		}
		if idx > 0 {
			p.promoteActiveURL(base)
		}
		return info, nil
	}
	if lastErr != nil {
		return ClientInfo{}, lastErr
	}
	return ClientInfo{}, errors.New("appleauth: no anisette server configured")
}

func (p *RemoteV3AnisetteProvider) GetAnisetteData(ctx context.Context, gs *GrandSlamClient) (AnisetteData, error) {
	return p.fetchWithProvision(ctx, gs, "")
}

func (p *RemoteV3AnisetteProvider) Resync(ctx context.Context, gs *GrandSlamClient, sim string) (AnisetteData, error) {
	return p.fetchWithProvision(ctx, gs, sim)
}

func (p *RemoteV3AnisetteProvider) fetchWithProvision(ctx context.Context, gs *GrandSlamClient, sim string) (AnisetteData, error) {
	for attempt := 0; attempt < 2; attempt++ {
		forceReset := attempt == 1
		st, err := p.ensureState(ctx, gs, forceReset)
		if err != nil {
			return AnisetteData{}, err
		}
		data, needsReprovision, err := p.fetchHeaders(ctx, st, sim)
		if err != nil {
			return AnisetteData{}, err
		}
		if !needsReprovision {
			return data, nil
		}
	}
	return AnisetteData{}, errors.New("appleauth: anisette provisioning rejected after retry")
}

func (p *RemoteV3AnisetteProvider) ensureState(ctx context.Context, gs *GrandSlamClient, forceReset bool) (*anisetteState, error) {
	p.mu.Lock()
	if forceReset {
		p.state = nil
	}
	if p.state == nil && !forceReset && p.storage != nil {
		if raw, err := p.storage.Get(AnisetteStateKey); err == nil && len(raw) > 0 {
			var loaded anisetteState
			if _, err := plist.Unmarshal(raw, &loaded); err == nil && len(loaded.KeychainIdentifier) == 16 {
				p.state = &loaded
			}
		}
	}
	if p.state == nil {
		st, err := newAnisetteState()
		if err != nil {
			p.mu.Unlock()
			return nil, err
		}
		p.state = st
	}
	st := &anisetteState{
		KeychainIdentifier: append([]byte(nil), p.state.KeychainIdentifier...),
		ADIPB:              append([]byte(nil), p.state.ADIPB...),
	}
	p.mu.Unlock()

	if !st.provisioned() {
		if gs == nil {
			return nil, errors.New("appleauth: GrandSlam client required to provision Anisette")
		}
		candidates := p.candidateURLs()
		var lastErr error
		provisioned := false
		for idx, base := range candidates {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			err := p.provision(ctx, st, gs, base)
			if err == nil {
				if idx > 0 {
					p.promoteActiveURL(base)
				}
				provisioned = true
				break
			}
			var epErr *anisetteEndpointError
			if !errors.As(err, &epErr) {
				return nil, err
			}
			lastErr = err
		}
		if !provisioned {
			if lastErr != nil {
				return nil, lastErr
			}
			return nil, errors.New("appleauth: no anisette server configured")
		}
		encoded, err := plist.Marshal(st, plist.XMLFormat)
		if err == nil && p.storage != nil {
			_ = p.storage.Set(AnisetteStateKey, encoded)
		}
		p.mu.Lock()
		p.state = st
		p.mu.Unlock()
	}
	return st, nil
}

func (p *RemoteV3AnisetteProvider) fetchHeaders(ctx context.Context, st *anisetteState, sim string) (AnisetteData, bool, error) {
	info, err := p.GetClientInfo(ctx)
	if err != nil {
		return AnisetteData{}, false, err
	}
	payload := map[string]any{
		"identifier": base64.StdEncoding.EncodeToString(st.KeychainIdentifier),
		"adi_pb":     base64.StdEncoding.EncodeToString(st.ADIPB),
	}
	if sim != "" {
		payload["sim"] = sim
		payload["device_id"] = st.deviceID()
		payload["md_lu"] = st.mdLU()
	}
	rawBody, err := json.Marshal(payload)
	if err != nil {
		return AnisetteData{}, false, err
	}
	p.mu.Lock()
	client := p.httpClient
	serial := p.serialNumber
	p.mu.Unlock()

	candidates := p.candidateURLs()
	var lastErr error
	for idx, base := range candidates {
		if err := ctx.Err(); err != nil {
			return AnisetteData{}, false, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v3/get_headers", bytes.NewReader(rawBody))
		if err != nil {
			return AnisetteData{}, false, err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("appleauth: anisette get_headers failed: %w", err)
			continue
		}
		body, readErr := io.ReadAll(resp.Body)
		status := resp.StatusCode
		_ = resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if status < 200 || status >= 300 {
			lastErr = fmt.Errorf("appleauth: anisette get_headers HTTP %d: %s", status, strings.TrimSpace(string(body)))
			if isFailoverHTTPStatus(status) {
				continue
			}
			return AnisetteData{}, false, lastErr
		}

		var decoded struct {
			Result      string `json:"result"`
			Message     string `json:"message"`
			MachineID   string `json:"X-Apple-I-MD-M"`
			OTP         string `json:"X-Apple-I-MD"`
			RoutingInfo string `json:"X-Apple-I-MD-RINFO"`
		}
		if err := json.Unmarshal(body, &decoded); err != nil {
			lastErr = fmt.Errorf("appleauth: invalid anisette headers JSON: %w", err)
			continue
		}
		if decoded.Result == "GetHeadersError" {
			if strings.Contains(decoded.Message, "-45061") {
				if idx > 0 {
					p.promoteActiveURL(base)
				}
				return AnisetteData{}, true, nil
			}
			return AnisetteData{}, false, fmt.Errorf("appleauth: anisette error: %s", decoded.Message)
		}
		if decoded.MachineID == "" || decoded.OTP == "" {
			lastErr = errors.New("appleauth: anisette server returned empty attestation headers")
			continue
		}
		if idx > 0 {
			p.promoteActiveURL(base)
		}
		return AnisetteData{
			MachineID:              decoded.MachineID,
			OneTimePassword:        decoded.OTP,
			RoutingInfo:            decoded.RoutingInfo,
			DeviceDescription:      info.ClientInfo,
			DeviceUniqueIdentifier: st.deviceID(),
			LocalUserID:            st.mdLU(),
			SerialNumber:           serial,
			GeneratedAt:            time.Now().UTC(),
		}, false, nil
	}
	if lastErr != nil {
		return AnisetteData{}, false, lastErr
	}
	return AnisetteData{}, false, errors.New("appleauth: no anisette server configured")
}

func (p *RemoteV3AnisetteProvider) provision(ctx context.Context, st *anisetteState, gs *GrandSlamClient, baseURL string) error {
	startURL, err := gs.URL("midStartProvisioning")
	if err != nil {
		return err
	}
	endURL, err := gs.URL("midFinishProvisioning")
	if err != nil {
		return err
	}

	wsURL := baseURL + "/v3/provisioning_session"
	if strings.HasPrefix(wsURL, "https://") {
		wsURL = "wss://" + strings.TrimPrefix(wsURL, "https://")
	} else if strings.HasPrefix(wsURL, "http://") {
		wsURL = "ws://" + strings.TrimPrefix(wsURL, "http://")
	}

	ws, err := dialWS(ctx, wsURL, nil)
	if err != nil {
		return &anisetteEndpointError{err: fmt.Errorf("appleauth: connect anisette provisioning: %w", err)}
	}
	defer ws.Close()

	provHeaders := http.Header{}
	provHeaders.Set("X-Apple-I-MD-LU", st.mdLU())
	provHeaders.Set("X-Mme-Device-Id", st.deviceID())

	for {
		text, closed, err := ws.ReadText(ctx)
		if err != nil {
			return &anisetteEndpointError{err: fmt.Errorf("appleauth: anisette provisioning read: %w", err)}
		}
		if closed {
			return &anisetteEndpointError{err: errors.New("appleauth: anisette provisioning socket closed unexpectedly")}
		}
		var msg struct {
			Result  string `json:"result"`
			CPIM    string `json:"cpim"`
			ADIPB   string `json:"adi_pb"`
			Message string `json:"message"`
		}
		if err := json.Unmarshal([]byte(text), &msg); err != nil {
			return &anisetteEndpointError{err: fmt.Errorf("appleauth: invalid provisioning message: %w", err)}
		}
		switch msg.Result {
		case "GiveIdentifier":
			b, _ := json.Marshal(map[string]string{
				"identifier": base64.StdEncoding.EncodeToString(st.KeychainIdentifier),
			})
			if err := ws.SendText(string(b)); err != nil {
				return &anisetteEndpointError{err: err}
			}
		case "GiveStartProvisioningData":
			body := map[string]any{
				"Header":  map[string]any{},
				"Request": map[string]any{},
			}
			resp, err := gs.PlistRequest(ctx, startURL, body, provHeaders)
			if err != nil {
				return fmt.Errorf("appleauth: Apple start provisioning failed: %w", err)
			}
			spim, _ := resp["spim"].(string)
			if spim == "" {
				return errors.New("appleauth: Apple start provisioning missing spim")
			}
			b, _ := json.Marshal(map[string]string{"spim": spim})
			if err := ws.SendText(string(b)); err != nil {
				return &anisetteEndpointError{err: err}
			}
		case "GiveEndProvisioningData":
			body := map[string]any{
				"Header": map[string]any{},
				"Request": map[string]any{
					"cpim": msg.CPIM,
				},
			}
			resp, err := gs.PlistRequest(ctx, endURL, body, provHeaders)
			if err != nil {
				return fmt.Errorf("appleauth: Apple finish provisioning failed: %w", err)
			}
			ptm, _ := resp["ptm"].(string)
			tk, _ := resp["tk"].(string)
			if ptm == "" || tk == "" {
				return errors.New("appleauth: Apple finish provisioning missing ptm/tk")
			}
			b, _ := json.Marshal(map[string]string{"ptm": ptm, "tk": tk})
			if err := ws.SendText(string(b)); err != nil {
				return &anisetteEndpointError{err: err}
			}
		case "ProvisioningSuccess":
			decoded, err := base64.StdEncoding.DecodeString(msg.ADIPB)
			if err != nil || len(decoded) == 0 {
				return &anisetteEndpointError{err: errors.New("appleauth: invalid adi_pb in ProvisioningSuccess")}
			}
			st.ADIPB = decoded
			return nil
		case "Timeout":
			return &anisetteEndpointError{err: errors.New("appleauth: anisette provisioning timed out")}
		case "InvalidIdentifier":
			return errors.New("appleauth: anisette provisioning invalid identifier")
		case "StartProvisioningError", "EndProvisioningError":
			return fmt.Errorf("appleauth: %s: %s", msg.Result, msg.Message)
		}
	}
}
