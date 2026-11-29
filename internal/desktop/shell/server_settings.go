package shell

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"koiside/internal/serverclient"
	"koiside/locales"
	"koiside/pkg/account"
)

const serverConnectionKey = "koiside_server_connection"

const (
	serverConnectFailed = iota + 1
	serverSaveFailed
	serverSessionUnavailable
	serverSessionRejected
	serverSyncFailed
)

type serverSettingsState struct {
	loaded, checking, syncing bool
	connected                 bool
	draft, saved              serverclient.Connection
	status                    serverclient.Status
	failure                   int
	detail                    string
}

func (m *Model) serverSettings(c *ui.Context, msg locales.Messages) {
	s := &m.serverSettingsState
	if !s.loaded && m.win != nil {
		s.loaded, s.checking = true, true
		win := m.win
		storage := m.services.Accounts.Storage()
		go func() {
			var cfg serverclient.Connection
			if storage != nil {
				if raw, err := storage.Get(serverConnectionKey); err == nil {
					_ = json.Unmarshal(raw, &cfg)
					clear(raw)
				}
			}
			mygo.RunOnMain(func() {
				s.draft, s.saved, s.checking = cfg, cfg, false
				if cfg.URL != "" {
					m.checkServerConnection()
				}
				win.Invalidate()
			})
		}()
	}

	t := c.Theme()
	busy := s.checking || s.syncing
	signedIn := m.services.Accounts.Developer().SignedIn()
	connected := s.saved == s.draft && s.connected
	ui.Text(c, msg.SettingsServer()).Bold().FontSize(13).TextColor(t.TextMuted)
	insetGroup(c, "settings-server-group", func() {
		ui.Column(c).FillWidth().Padding(14, 18).Gap(10).Children(func() {
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				ui.Text(c, msg.SettingsServerURL()).FontSize(12).TextColor(t.TextMuted)
				ui.TextInput(c.Key("settings-server-url"), &s.draft.URL).FillWidth().Disabled(busy).
					Placeholder("https://server.example.com").Label(msg.SettingsServerURL())
			})
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				ui.Text(c, msg.SettingsServerToken()).FontSize(12).TextColor(t.TextMuted)
				ui.TextInput(c.Key("settings-server-token"), &s.draft.Token).Password().FillWidth().Disabled(busy).
					Label(msg.SettingsServerToken())
			})
			ui.Text(c, msg.SettingsServerDetails()).FillWidth().FontSize(12).TextColor(t.TextMuted)
			label := msg.SettingsServerCheck()
			if s.saved == s.draft && s.saved.URL != "" {
				label = msg.SettingsServerRecheck()
			}
			ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
				if uiBtn(c, "settings-server-check", label).Disabled(busy || s.draft.URL == "" || s.draft.Token == "").Clicked() {
					m.checkServerConnection()
				}
				if uiPrimaryBtn(c, "settings-server-sync", msg.SettingsServerSync()).Disabled(busy || !connected || !s.status.SyncEnabled || !signedIn).Clicked() {
					m.syncServerSession()
				}
			})
			status := s.statusText(msg, connected)
			if status != "" {
				ui.Text(c, status).Role(ui.RoleStatus).FillWidth().FontSize(12).TextColor(t.TextMuted)
			}
			if connected && s.status.SyncEnabled && !signedIn && !busy {
				ui.Text(c, msg.SettingsServerSignin()).FillWidth().FontSize(12).TextColor(t.TextMuted)
			}
		})
	})
}

func (s *serverSettingsState) statusText(msg locales.Messages, connected bool) string {
	switch {
	case s.checking:
		return msg.SettingsServerChecking()
	case s.syncing:
		return msg.SettingsServerSyncing()
	case s.failure == serverConnectFailed:
		return msg.SettingsServerConnectError(s.detail)
	case s.failure == serverSaveFailed:
		return msg.SettingsServerSaveError()
	case s.failure == serverSessionUnavailable:
		return msg.SettingsServerSessionError()
	case s.failure == serverSessionRejected:
		return msg.SettingsServerRejected()
	case s.failure == serverSyncFailed:
		return msg.SettingsServerSyncError(s.detail)
	case connected && !s.status.SyncEnabled:
		return msg.SettingsServerDisabled()
	case connected && s.status.SessionStored:
		return msg.SettingsServerStored()
	case connected:
		return msg.SettingsServerReady()
	default:
		return ""
	}
}

func (m *Model) checkServerConnection() {
	s := &m.serverSettingsState
	cfg, saved := s.draft, s.saved
	storage, win := m.services.Accounts.Storage(), m.win
	s.checking, s.connected, s.failure = true, false, 0
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		client, err := serverclient.New(cfg)
		var status serverclient.Status
		if err == nil {
			status, err = client.Check(ctx)
		}
		failure, detail := 0, ""
		if err != nil {
			failure, detail = serverConnectFailed, serverHTTPDetail(err)
		} else if cfg != saved {
			raw, _ := json.Marshal(cfg)
			if storage == nil || storage.Set(serverConnectionKey, raw) != nil {
				failure = serverSaveFailed
			}
			clear(raw)
		}
		mygo.RunOnMain(func() {
			s.checking, s.failure, s.detail = false, failure, detail
			if failure == 0 {
				s.saved, s.status, s.connected = cfg, status, true
			}
			win.Invalidate()
		})
	}()
}

func (m *Model) syncServerSession() {
	s := &m.serverSettingsState
	cfg, win := s.saved, m.win
	exporter, ok := m.services.Accounts.(interface {
		ExportDeveloperSession() (account.DeveloperSessionTransfer, error)
	})
	if !ok {
		s.failure = serverSessionUnavailable
		return
	}
	s.syncing, s.failure = true, 0
	go func() {
		failure, detail := 0, ""
		transfer, err := exporter.ExportDeveloperSession()
		if err != nil {
			failure = serverSessionUnavailable
		} else {
			defer clear(transfer.Session)
			defer clear(transfer.AnisetteState)
			err = sendDeveloperSession(cfg, transfer)
			if err != nil {
				failure, detail = serverSyncFailed, serverHTTPDetail(err)
				var statusErr *serverclient.HTTPError
				if errors.As(err, &statusErr) && statusErr.Code == http.StatusUnprocessableEntity {
					failure = serverSessionRejected
				}
			}
		}
		mygo.RunOnMain(func() {
			s.syncing, s.failure, s.detail = false, failure, detail
			if failure == 0 {
				s.status.SessionStored = true
			}
			win.Invalidate()
		})
	}()
}

func sendDeveloperSession(cfg serverclient.Connection, transfer account.DeveloperSessionTransfer) error {
	client, err := serverclient.New(cfg)
	if err != nil {
		return err
	}
	return client.Sync(context.Background(), transfer)
}

func serverHTTPDetail(err error) string {
	var statusErr *serverclient.HTTPError
	if errors.As(err, &statusErr) {
		return fmt.Sprintf(" (HTTP %d)", statusErr.Code)
	}
	return ""
}
