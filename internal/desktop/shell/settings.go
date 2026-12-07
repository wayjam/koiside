package shell

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"koiside/locales"
)

func (m *Model) settingsView(msg locales.Messages) {
	c := ui.Current()
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		ui.Text(msg.SettingsTitle()).Style(s.FontSize(26), s.FontWeight(s.Bold))
		ui.Text(msg.SettingsSubtitle()).Style(s.TextColor(s.Palette.TextMuted))
	})

	ui.Text(msg.SettingsGeneral()).Style(s.FontWeight(s.Bold), s.FontSize(13), s.TextColor(s.Palette.TextMuted))
	insetGroup("settings-general-group", func() {
		appearanceToIdx := func(mode string) int {
			switch mode {
			case "light":
				return 1
			case "dark":
				return 2
			default:
				return 0
			}
		}
		themeIdx := ui.NewSignal(appearanceToIdx(ui.Untrack(m.appearanceMode)))
		ui.Watch(func() int { return appearanceToIdx(m.appearanceMode()) }, func(v, _ int) {
			themeIdx.Set(v)
		})
		ui.Row().Style(s.Width(s.Fill), s.Padding(14, 18), s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Icon(phPalette).Style(s.Width(18), s.Height(18), s.TextColor(accentInkColor))
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				ui.Text(msg.SettingsAppearance()).Style(s.FontWeight(s.Bold), s.FontSize(14))
				ui.Text(msg.SettingsAppearanceDesc()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
			seg := ui.Segmented(themeIdx,
				msg.SettingsThemeSystem(),
				msg.SettingsThemeLight(),
				msg.SettingsThemeDark(),
			).Key("appearance-seg").
				Style(s.Cursor(s.CursorPointer)).Label(msg.SettingsAppearance())
			seg.OnChange(func() {
				modes := []string{"system", "light", "dark"}
				m.setAppearance(modes[themeIdx.Peek()])
			})
		})

		ui.Divider()

		langToIdx := func(tag string) int {
			switch tag {
			case langZhHans:
				return 1
			case langEn:
				return 2
			case langRu:
				return 3
			case langJa:
				return 4
			case langEs:
				return 5
			default:
				return 0
			}
		}
		langIdx := ui.NewSignal(langToIdx(m.language.Peek()))
		ui.Watch(func() int { return langToIdx(m.language.Get()) }, func(v, _ int) {
			langIdx.Set(v)
		})
		ui.Row().Style(s.Width(s.Fill), s.Padding(14, 18), s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Icon(phGlobe).Style(s.Width(18), s.Height(18), s.TextColor(accentInkColor))
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				ui.Text(msg.SettingsLanguage()).Style(s.FontWeight(s.Bold), s.FontSize(14))
				ui.Text(msg.SettingsLanguageDesc()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
			seg := ui.Segmented(langIdx,
				msg.SettingsLangSystem(),
				msg.SettingsLangZhHans(),
				msg.SettingsLangEn(),
				msg.SettingsLangRu(),
				msg.SettingsLangJa(),
				msg.SettingsLangEs(),
			).Key("language-seg").
				Style(s.Cursor(s.CursorPointer)).Label(msg.SettingsLanguage())
			seg.OnChange(func() {
				langs := []string{langSystem, langZhHans, langEn, langRu, langJa, langEs}
				m.SetLanguage(langs[langIdx.Peek()])
			})
		})

		ui.Divider()

		ui.Row().Style(s.Width(s.Fill), s.Padding(14, 18), s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Icon(phFolderOpen).Style(s.Width(18), s.Height(18), s.TextColor(accentInkColor))
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				ui.Text(msg.SettingsFileLocations()).Style(s.FontWeight(s.Bold), s.FontSize(14))
				ui.Text(msg.SettingsFileLocationsDesc()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				monoText(msg.SettingsCacheDir(localDataDir())).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
		})

		ui.Divider()

		ui.Row().Style(s.Width(s.Fill), s.Padding(14, 18), s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Icon(phAccount).Style(s.Width(18), s.Height(18), s.TextColor(accentInkColor))
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				ui.Text(msg.AccountTitle()).Style(s.FontWeight(s.Bold), s.FontSize(14))
				ui.Dynamic(func() {
					_ = m.accountsTick.Get()
					devSess := m.services.Accounts.Developer()
					if devSess.SignedIn() {
						ui.Text(msg.AccountStatusSignedIn(devSess.Email())).Style(s.FontSize(12), s.TextColor(accentInkColor))
					} else {
						ui.Text(msg.AccountStatusSignedOut()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					}
				})
			})
			uiBtn("settings-open-account", msg.NavAccount()).OnClick(func() {
				m.accountTab.Set(accountTabDeveloper)
				m.section.Set("账号")
			})
		})
	})

	m.serverSettings(msg)

	ui.Text(msg.SettingsPrivacy()).Style(s.FontWeight(s.Bold), s.FontSize(13), s.TextColor(s.Palette.TextMuted))
	insetGroup("settings-privacy-group", func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(14, 18), s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Icon(phShieldCheck).Style(s.Width(18), s.Height(18), s.TextColor(accentInkColor))
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(msg.SettingsPrivacy()).Style(s.FontWeight(s.Bold), s.FontSize(14))
					ui.Text(msg.SettingsPrivacySummary()).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(accentInkColor))
				})
				ui.Text(msg.SettingsPrivacyDesc()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
		})

		ui.Divider()

		ui.Column().Style(s.Width(s.Fill), s.Padding(12, 18), s.Gap(6), s.Background(s.Palette.Background), ui.Animate(heightTransition)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Column().Style(s.Grow(1)).Children(func() {
					ui.Collapsible(msg.SettingsLogsTitle(), m.showLogs, func() {
						ui.Dynamic(func() {
							logsCopy := m.logs.Get()
							if len(logsCopy) == 0 {
								ui.Text(msg.SettingsLogsEmpty()).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
								return
							}
							start := 0
							if len(logsCopy) > 6 {
								start = len(logsCopy) - 6
							}
							for _, line := range logsCopy[start:] {
								monoText(line).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
							}
						})
					}).Key("logs-collapsible").
						Style(s.Cursor(s.CursorPointer))
				})
				ui.Show(func() bool { return len(m.logs.Get()) > 0 }, func() {
					uiBtn("export-logs", msg.SettingsExportLogs()).OnClick(func() {
						m.exportLogs()
					})
					uiBtn("clear-logs", msg.SettingsClearLogs()).OnClick(func() {
						m.mu.Lock()
						m.rawLogs = nil
						m.mu.Unlock()
						m.logs.Set(nil)
						m.logExportMsg.Set("")
					})
				})
			})
			ui.Show(func() bool { return m.logExportMsg.Get() != "" }, func() {
				monoText(m.logExportMsg).Style(s.FontSize(11), s.TextColor(accentInkColor))
			})
		})
	})

	ui.Text(msg.SettingsSupport()).Style(s.FontWeight(s.Bold), s.FontSize(13), s.TextColor(s.Palette.TextMuted))
	insetGroup("settings-support-group", func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(14, 18), s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Icon(phQuestion).Style(s.Width(18), s.Height(18), s.TextColor(accentInkColor))
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				ui.Text(msg.SettingsSupport()).Style(s.FontWeight(s.Bold), s.FontSize(14))
				ui.Text(msg.SettingsSupportDesc()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
			uiBtn("restart-onboarding", msg.GuideRestart()).OnClick(func() {
				m.guideStep.Set(1)
				m.section.Set("引导")
			})
		})
	})

	ui.Text(msg.SettingsAbout()).Style(s.FontWeight(s.Bold), s.FontSize(13), s.TextColor(s.Palette.TextMuted))
	surfaceCard("settings-about-card").Style(s.Padding(20, 22), s.Gap(14)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Center)).Children(func() {
			brandLogoBadge(72)
			ui.Column().Style(s.Grow(1), s.Gap(3)).Children(func() {
				ui.Text("KoiSide").Style(s.FontWeight(s.Bold), s.FontSize(22))
				ui.Text(msg.SettingsAboutTagline()).Style(s.FontSize(14))
				ui.Text(msg.SettingsAboutVersion()).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
		})
		ui.Text(msg.SettingsAboutDesc()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		uiBtn("about-project-home", msg.SettingsAboutSource()).OnClick(func() {
			c.OpenURL("https://github.com/wayjam/koiside")
		})
	})
}

// ExportLogsTo writes the current sanitized diagnostic log buffer to path.
func (m *Model) ExportLogsTo(path string) error {
	m.mu.Lock()
	lines := append([]string(nil), m.rawLogs...)
	m.mu.Unlock()
	content := strings.Join(lines, "\n")
	if content != "" {
		content += "\n"
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return err
	}
	exportedMsg := m.msgPeek().SettingsLogsExported(path)
	m.onUI(func() {
		m.logExportMsg.Set(exportedMsg)
	})
	return nil
}

func (m *Model) exportLogs() {
	if m.win == nil {
		return
	}
	win := m.win
	title := m.msgPeek().SettingsExportLogs()
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      win,
			Title:       title,
			DefaultPath: "koiside-logs.txt",
			Filters:     []mygo.FileFilter{{Name: "Log", Extensions: []string{"txt", "log"}}},
		})
		if err != nil || path == "" {
			return
		}
		_ = m.ExportLogsTo(path)
	}()
}

func localDataDir() string {
	if p, err := mygo.App.Path(mygo.PathUserData); err == nil && strings.TrimSpace(p) != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(os.TempDir(), "koiside")
	}
	return filepath.Join(home, "Library", "Application Support", "KoiSide")
}
