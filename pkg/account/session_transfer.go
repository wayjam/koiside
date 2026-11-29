package account

import (
	"context"
	"errors"
	"net/url"

	"koiside/pkg/appleauth"
)

// DeveloperSessionTransfer contains the secrets used to restore a Developer
// Portal session on another host. It must be sent and stored encrypted.
type DeveloperSessionTransfer struct {
	Session       []byte `json:"session"`
	AnisetteURL   string `json:"anisette_url"`
	AnisetteState []byte `json:"anisette_state"`
}

// ExportDeveloperSession snapshots the active developer session and its attestation state.
func (m *LocalManager) ExportDeveloperSession() (DeveloperSessionTransfer, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.appleAccount == nil {
		return DeveloperSessionTransfer{}, errors.New("account: developer session not signed in")
	}
	raw, err := m.appleAccount.MarshalSession()
	if err != nil {
		return DeveloperSessionTransfer{}, err
	}
	state, err := m.storage.Get(appleauth.AnisetteStateKey)
	if err != nil || len(state) == 0 {
		return DeveloperSessionTransfer{}, errors.New("account: developer attestation state is unavailable")
	}
	return DeveloperSessionTransfer{Session: raw, AnisetteURL: m.anisette.URL(), AnisetteState: state}, nil
}

// OpenDeveloperSession validates a transferred identity with Apple using isolated storage.
func OpenDeveloperSession(ctx context.Context, transfer DeveloperSessionTransfer) (*LocalManager, error) {
	u, err := url.Parse(transfer.AnisetteURL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || len(transfer.AnisetteState) == 0 {
		return nil, errors.New("account: invalid transferred attestation configuration")
	}
	storage := appleauth.NewMemoryStorage()
	if err := storage.Set(appleauth.AnisetteStateKey, transfer.AnisetteState); err != nil {
		return nil, err
	}
	manager := NewLocalManager(storage)
	manager.anisette.SetURL(transfer.AnisetteURL)
	if err := manager.restoreDeveloperSession(ctx, transfer.Session); err != nil {
		return nil, err
	}
	return manager, nil
}
