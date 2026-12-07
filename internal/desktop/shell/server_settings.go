package shell

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/egoist/mygo/style"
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
	loaded     bool
	checking   *ui.Signal[bool]
	syncing    *ui.Signal[bool]
	connected  *ui.Signal[bool]
	draftURL   *ui.Signal[string]
	draftToken *ui.Signal[string]
	saved      *ui.Signal[serverclient.Connection]
	status     *ui.Signal[serverclient.Status]
	failure    *ui.Signal[int]
	detail     *ui.Signal[string]
}

func newServerSettingsState() serverSettingsState {
	return serverSettingsState{
		checking:   ui.NewSignal(false),
		syncing:    ui.NewSignal(false),
		connected:  ui.NewSignal(false),
		draftURL:   ui.NewSignal(""),
		draftToken: ui.NewSignal(""),
		saved:      ui.NewSignal(serverclient.Connection{}),
		status:     ui.NewSignal(serverclient.Status{}),
		failure:    ui.NewSignal(0),
		detail:     ui.NewSignal(""),
	}
}

func (s *serverSettingsState) currentDraft() serverclient.Connection {
	return serverclient.Connection{
		URL:   s.draftURL.Get(),
		Token: s.draftToken.Get(),
	}
}

func (s *serverSettingsState) peekDraft() serverclient.Connection {
	return serverclient.Connection{
		URL:   s.draftURL.Peek(),
		Token: s.draftToken.Peek(),
	}
}

func (m *Model) loadServerSettingsAsync() {
	s := &m.serverSettingsState
	if s.loaded || m.win == nil || m.services.Accounts == nil {
		return
	}
	s.loaded = true
	s.checking.Set(true)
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
		win.Update(func() {
			s.draftURL.Set(cfg.URL)
			s.draftToken.Set(cfg.Token)
			s.saved.Set(cfg)
			s.checking.Set(false)
			if cfg.URL != "" {
				m.checkServerConnection()
			}
		})
	}()
}

func (m *Model) serverSettings(msg locales.Messages) {
	s := &m.serverSettingsState
	busy := func() bool { return s.checking.Get() || s.syncing.Get() }
	signedIn := func() bool {
		_ = m.accountsTick.Get()
		return m.services.Accounts.Developer().SignedIn()
	}
	connected := func() bool {
		return s.saved.Get() == s.currentDraft() && s.connected.Get()
	}

	ui.Text(msg.SettingsServer()).Style(style.FontWeight(style.Bold), style.FontSize(13), style.TextColor(style.Palette.TextMuted))
	insetGroup("settings-server-group", func() {
		ui.Column().Style(style.Width(style.Fill), style.Padding(14, 18), style.Gap(10)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
				ui.Text(msg.SettingsServerURL()).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				ui.TextInput(s.draftURL).
					Placeholder("https://server.example.com").Key("settings-server-url").Style(style.Width(style.Fill)).Disabled(busy).
					Label(msg.SettingsServerURL())
			})
			ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
				ui.Text(msg.SettingsServerToken()).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				ui.TextInput(s.draftToken).Password(true).Key("settings-server-token").Style(style.Width(style.Fill)).Disabled(busy).
					Label(msg.SettingsServerToken())
			})
			ui.Text(msg.SettingsServerDetails()).Style(style.Width(style.Fill), style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			label := func() string {
				sv := s.saved.Get()
				if sv == s.currentDraft() && sv.URL != "" {
					return msg.SettingsServerRecheck()
				}
				return msg.SettingsServerCheck()
			}
			ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Wrap(true)).Children(func() {
				uiBtn("settings-server-check", label).
					Disabled(func() bool { return busy() || s.draftURL.Get() == "" || s.draftToken.Get() == "" }).
					OnClick(func() {
						m.checkServerConnection()
					})
				uiPrimaryBtn("settings-server-sync", msg.SettingsServerSync()).
					Disabled(func() bool { return busy() || !connected() || !s.status.Get().SyncEnabled || !signedIn() }).
					OnClick(func() {
						m.syncServerSession()
					})
			})
			status := func() string { return s.statusText(msg, connected()) }
			ui.Show(func() bool { return status() != "" }, func() {
				ui.Text(status).Role(ui.RoleStatus).Style(style.Width(style.Fill), style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			ui.Show(func() bool { return connected() && s.status.Get().SyncEnabled && !signedIn() && !busy() }, func() {
				ui.Text(msg.SettingsServerSignin()).Style(style.Width(style.Fill), style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
		})
	})
}

func (s *serverSettingsState) statusText(msg locales.Messages, connected bool) string {
	st := s.status.Get()
	fail := s.failure.Get()
	det := s.detail.Get()
	switch {
	case s.checking.Get():
		return msg.SettingsServerChecking()
	case s.syncing.Get():
		return msg.SettingsServerSyncing()
	case fail == serverConnectFailed:
		return msg.SettingsServerConnectError(det)
	case fail == serverSaveFailed:
		return msg.SettingsServerSaveError()
	case fail == serverSessionUnavailable:
		return msg.SettingsServerSessionError()
	case fail == serverSessionRejected:
		return msg.SettingsServerRejected()
	case fail == serverSyncFailed:
		return msg.SettingsServerSyncError(det)
	case connected && !st.SyncEnabled:
		return msg.SettingsServerDisabled()
	case connected && st.SessionStored:
		return msg.SettingsServerStored()
	case connected:
		return msg.SettingsServerReady()
	default:
		return ""
	}
}

func (m *Model) checkServerConnection() {
	s := &m.serverSettingsState
	cfg, saved := s.peekDraft(), s.saved.Peek()
	storage := m.services.Accounts.Storage()
	s.checking.Set(true)
	s.connected.Set(false)
	s.failure.Set(0)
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
		m.onUI(func() {
			s.checking.Set(false)
			s.failure.Set(failure)
			s.detail.Set(detail)
			if failure == 0 {
				s.saved.Set(cfg)
				s.status.Set(status)
				s.connected.Set(true)
			}
		})
	}()
}

func (m *Model) syncServerSession() {
	s := &m.serverSettingsState
	cfg := s.saved.Peek()
	exporter, ok := m.services.Accounts.(interface {
		ExportDeveloperSession() (account.DeveloperSessionTransfer, error)
	})
	if !ok {
		s.failure.Set(serverSessionUnavailable)
		return
	}
	s.syncing.Set(true)
	s.failure.Set(0)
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
		m.onUI(func() {
			s.syncing.Set(false)
			s.failure.Set(failure)
			s.detail.Set(detail)
			if failure == 0 {
				st := s.status.Peek()
				st.SessionStored = true
				s.status.Set(st)
			}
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
