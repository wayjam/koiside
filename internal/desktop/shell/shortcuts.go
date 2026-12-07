package shell

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"koiside/internal/desktop/shortcuts"
	"koiside/locales"
	"koiside/pkg/device"
)

const (
	helpShortcutRefresh = "shortcut-refresh"
	helpShortcutLaunch  = "shortcut-launch"
)

type shortcutResult struct {
	path           string
	err            string
	button         string
	confirmedUntil time.Time
}

func isShortcutGuide(topic string) bool {
	return topic == helpShortcutRefresh || topic == helpShortcutLaunch
}

func (m *Model) shortcutsPanel(msg locales.Messages) {
	ui.Text(msg.ShortcutsTitle()).Style(s.FontSize(16), s.FontWeight(s.Bold))
	insetGroup("iphone-shortcuts-group", func() {
		items := []struct {
			topic, label string
			icon         *ui.SVG
		}{
			{helpShortcutRefresh, msg.HelpGuideRefreshShortcut(), phRefresh},
			{helpShortcutLaunch, msg.HelpGuideLaunchShortcut(), phDevice},
		}
		for i, item := range items {
			item := item
			if i != 0 {
				ui.Divider()
			}
			row := ui.ButtonBase().Key("help-open-"+item.topic).Group().Style(
				s.Width(s.Fill),
				s.Padding(10, 18),
				s.Background(s.Palette.Surface),
				s.Hover(s.Background(s.Palette.SurfaceHover)),
				s.Cursor(s.CursorPointer),
				pressPoseAttr(0.992),
			).Label(item.label)
			row.Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
					ui.Icon(item.icon).Style(s.Width(19), s.Height(19), s.TextColor(accentInkColor)).AccessHidden(true)
					ui.Text(item.label).Style(s.Grow(1), s.MinWidth(0), s.FontSize(13), s.FontWeight(s.Bold))
					rowCaret(14)
				})
			})
			row.OnClick(func() {
				m.startHelpGuide(item.topic)
			})
		}
	})
}

func (m *Model) shortcutGuideSteps(msg locales.Messages, topic string) (string, []helpGuideStep) {
	resultFn := func() shortcutResult { return m.shortcutResultFor(topic) }
	title, tryLabel := msg.HelpGuideRefreshShortcut(), msg.HelpGuideTestRefresh()
	body := strings.Split(msg.HelpGuideTryRefresh(), "\n")
	pick := func() { m.shortcutRefreshExport(msg) }
	finish := func() {
		helpDisclosure("shortcut-refresh-error", msg.HelpGuideRefreshHelp(), m.shortcutTroubleshooting, func() {
			ui.Text(msg.HelpGuideRefreshSession()).Style(s.FontSize(13))
			m.helpRecoveryLink(msg)
		})
		helpDisclosure("shortcut-automation", msg.HelpGuideSchedule(), m.shortcutSchedule, func() {
			for _, action := range strings.Split(msg.HelpGuideScheduleSteps(), "\n") {
				ui.Text(action).Style(s.FontSize(13))
			}
		})
		m.helpLink("shortcut-check-profile", msg.MaintainVerifyProfile(), verifyExpiryURL)
	}
	if topic == helpShortcutLaunch {
		title, tryLabel = msg.HelpGuideLaunchShortcut(), msg.HelpGuidePin()
		body = strings.Split(msg.HelpGuidePinSteps(), "\n")
		pick = func() { m.shortcutLaunchExport(msg) }
		finish = func() {
			m.helpLink("shortcut-launch-guide", msg.ToolsOpenGuide(), "https://livecontainer.github.io/docs/guides/add-to-home-screen")
		}
	}
	return title, []helpGuideStep{
		{label: msg.HelpGuideExport(), extra: func() {
			pick()
			m.shortcutExportStatus(msg, resultFn)
		}},
		{label: msg.HelpGuideSend(), extra: func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Padding(10, 12), s.Radius(9), s.Background(s.Palette.Selection)).Children(func() {
				ui.Icon(phPaperPlaneTiltDuotone).Style(s.Width(21), s.Height(21), s.TextColor(accentInkColor)).AccessHidden(true)
				ui.Text(func() string { return filepath.Base(resultFn().path) }).Style(s.Grow(1), s.MinWidth(0), s.FontSize(13), s.FontWeight(s.Bold))
			})
			ui.Dynamic(func() {
				m.helpFileActions(msg, resultFn().path, "shortcut")
			})
			for idx, instruction := range strings.Split(msg.HelpGuideReceiveShortcut(), "\n") {
				ui.Row().Key(idx).Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Start)).Children(func() {
					ui.Icon(phCheckCircleFill).Style(s.Width(14), s.Height(14), s.TextColor(accentInkColor), s.NoShrink(true))
					ui.Text(instruction).Style(s.FontSize(13), s.Grow(1))
				})
			}
		}},
		{label: tryLabel, body: body, extra: finish},
	}
}

func (m *Model) shortcutRefreshExport(msg locales.Messages) {
	busy := func() bool { return m.shortcutExporting.Get() != "" }
	ui.Text(msg.HelpGuideExportRefresh()).Style(s.FontSize(13))
	ui.Dynamic(func() {
		standalone := m.sideStoreApp.Get()
		lc := m.lcApp.Get()
		embedded := m.sideStoreEmbedded.Get()
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
			add := func(app *device.InstalledApp, name, button, key string) {
				if app == nil || app.TeamID == "" {
					return
				}
				m.shortcutExportButton(msg, helpShortcutRefresh, key, button, busy).OnClick(func() {
					m.exportShortcut(helpShortcutRefresh, key, msg.ShortcutsRefreshTitle()+" - "+name, func(ctx context.Context, out, title string) error {
						return shortcuts.ExportRefresh(ctx, out, title, name, app.BundleID, app.TeamID)
					})
				})
			}
			add(standalone, "SideStore", msg.HelpGuideExportSideStore(), "shortcut-refresh-sidestore")
			if embedded {
				add(lc, "LiveContainer", msg.HelpGuideExportLive(), "shortcut-refresh-livecontainer")
			}
		})
		if (standalone == nil || standalone.TeamID == "") && (!embedded || lc == nil || lc.TeamID == "") {
			ui.Text(msg.ShortcutsRefreshNeedsDevice()).Style(s.FontSize(13))
			m.helpDeviceCheck(msg)
		}
	})
}

func (m *Model) shortcutLaunchExport(msg locales.Messages) {
	c := ui.Current()
	busy := func() bool { return m.shortcutExporting.Get() != "" }
	ui.Dynamic(func() {
		guests := m.lcApps.Get()
		if len(guests) > 0 {
			ui.Text(msg.HelpGuideChooseApp()).Style(s.FontSize(13))
			for _, app := range guests {
				app := app
				name := app.Name
				if name == "" {
					name = strings.TrimSuffix(app.Folder, ".app")
				}
				ui.Row().Key(app.Folder).Style(
					s.Width(s.Fill),
					s.Gap(10),
					s.Padding(10, 12),
					s.Radius(10),
					s.Background(s.Palette.Surface),
					s.BorderWidth(1),
					s.BorderColor(s.Palette.Border.Alpha(0.6)),
					s.Align(s.Center),
				).Children(func() {
					ui.Box().Style(s.Width(28), s.Height(28), s.Radius(8), s.Background(s.Palette.Selection), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Icon(phCubeFill).Style(s.Width(16), s.Height(16), s.TextColor(accentInkColor)).AccessHidden(true)
					})
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
						ui.Text(name).Style(s.FontWeight(s.Bold), s.FontSize(13))
						monoText(app.Folder).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						if app.InfoKnown {
							ui.Row().Style(s.Wrap(true), s.Gap(8), s.Align(s.Center)).Children(func() {
								sharedColor := s.Hex("#F59E0B")
								if app.Shared {
									sharedColor = successInkColor
								}
								ui.Text(lcSharedLabel(msg, app.Shared)).Key("lc-shared-"+app.Folder).
									Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(sharedColor))
								ui.Text(lcMultitaskLabel(msg, app.Multitask)).Key("lc-multi-"+app.Folder).
									Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(lcMultitaskColor(app.Multitask)))
							})
						} else {
							ui.Text(msg.LcGuestInfoUnknown()).Key("lc-info-"+app.Folder).
								Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
						}
						if len(app.Containers) > 1 {
							labels := make([]string, len(app.Containers))
							for i, container := range app.Containers {
								labels[i] = container.Name
								if labels[i] == "" {
									labels[i] = container.FolderName
								}
							}
							pick := ui.NewSignal(m.lcContainerIndex(app))
							seg := ui.Segmented(pick, labels...).Key("lc-container-" + app.Folder).
								Style(s.Cursor(s.CursorPointer)).Label(msg.LcGuestContainer())
							seg.OnChange(func() {
								m.lcContainerPick.Update(func(mp map[string]string) map[string]string {
									next := make(map[string]string, len(mp)+1)
									for k, v := range mp {
										next[k] = v
									}
									next[app.Folder] = app.Containers[pick.Peek()].FolderName
									return next
								})
							})
						}
					})
					key := "shortcut-launch-" + app.Folder
					m.shortcutExportButton(msg, helpShortcutLaunch, key, msg.ShortcutsExport(), busy).OnClick(func() {
						m.exportLaunchShortcut(key, name, shortcuts.LaunchURL(m.lcLaunchTarget(app)))
					})
				})
			}
		} else {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(msg.HelpGuideNoApps()).Style(s.Grow(1), s.MinWidth(190), s.FontSize(13))
				m.helpRescan(msg, "help-detect-guests")
			})
		}
	})
	ui.Text(msg.HelpGuideCopyLaunchURL()).Style(s.FontSize(13))
	ui.Text(msg.HelpGuideSendLaunchURL()).Style(s.FontSize(13))
	ui.TextInput(m.shortcutLaunchURL).
		Placeholder(msg.ShortcutsLaunchURL()).Key("shortcut-launch-url").Style(s.Font("monospace"), s.FontFeatures("tnum"), s.Width(s.Fill)).
		Label(msg.ShortcutsLaunchURL())
	valid := func() bool {
		return shortcuts.ValidLaunchURL(strings.TrimSpace(m.shortcutLaunchURL.Get()))
	}
	ui.Show(func() bool {
		launchURL := strings.TrimSpace(m.shortcutLaunchURL.Get())
		return launchURL != "" && !shortcuts.ValidLaunchURL(launchURL)
	}, func() {
		ui.Text(msg.HelpGuideInvalidLaunchURL()).Role(ui.RoleStatus).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	})
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
		const key = "shortcut-launch-export"
		m.shortcutExportButton(msg, helpShortcutLaunch, key, msg.ShortcutsExport(), func() bool {
			return busy() || !valid()
		}).OnClick(func() {
			m.exportLaunchShortcut(key, msg.ShortcutsLaunchTitle(), strings.TrimSpace(m.shortcutLaunchURL.Peek()))
		})
		pasteConfirmed := ui.NewSignal(false)
		var cancelPasteTimer func()
		ui.OnCleanup(func() {
			if cancelPasteTimer != nil {
				cancelPasteTimer()
			}
		})
		paste := shortcutActionButton("shortcut-paste", msg.HelpGuidePaste(), msg.HelpGuidePasted(), phImport, false, busy, false, pasteConfirmed)
		paste.OnClick(func() {
			if pasted := strings.TrimSpace(c.Clipboard().Text()); pasted != "" {
				m.shortcutLaunchURL.Set(pasted)
				if cancelPasteTimer != nil {
					cancelPasteTimer()
				}
				pasteConfirmed.Set(true)
				c.Announce(msg.HelpGuidePasted())
				cancelPasteTimer = c.After(shortcutConfirmationDuration, func() {
					pasteConfirmed.Set(false)
				})
			}
		})
	})
}

func (m *Model) lcLaunchTarget(app device.LiveContainerApp) shortcuts.LaunchTarget {
	target := shortcuts.LaunchTarget{Folder: app.Folder}
	if picked := m.lcContainerPick.Peek()[app.Folder]; picked != "" && picked != app.DataUUID {
		target.ContainerFolder = picked
	}
	return target
}

func (m *Model) lcContainerIndex(app device.LiveContainerApp) int {
	picked := m.lcContainerPick.Peek()[app.Folder]
	if picked == "" {
		picked = app.DataUUID
	}
	for i, container := range app.Containers {
		if container.FolderName == picked {
			return i
		}
	}
	return 0
}

func lcSharedLabel(msg locales.Messages, shared bool) string {
	if shared {
		return msg.LcGuestShared()
	}
	return msg.LcGuestNotShared()
}

func lcMultitaskLabel(msg locales.Messages, state int) string {
	switch state {
	case 2:
		return msg.LcGuestMultitaskOn()
	case 1:
		return msg.LcGuestMultitaskOff()
	default:
		return msg.LcGuestMultitaskDefault()
	}
}

func lcMultitaskColor(state int) s.Color {
	switch state {
	case 2:
		return successInkColor
	case 1:
		return s.Hex("#F59E0B")
	default:
		return s.Palette.TextMuted
	}
}

func (m *Model) helpFileActions(msg locales.Messages, path, key string) {
	c := ui.Current()
	airdropConfirmed := ui.NewSignal(false)
	finderConfirmed := ui.NewSignal(false)
	var cancelAirdrop, cancelFinder func()
	ui.OnCleanup(func() {
		if cancelAirdrop != nil {
			cancelAirdrop()
		}
		if cancelFinder != nil {
			cancelFinder()
		}
	})
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
		airdrop := shortcutActionButton("help-airdrop-"+key, msg.HelpGuideAirDrop(), msg.HelpGuideAirDropOpened(), phPaperPlaneTiltDuotone, true, false, false, airdropConfirmed)
		airdrop.OnClick(func() {
			if cancelAirdrop != nil {
				cancelAirdrop()
			}
			airdropConfirmed.Set(false)
			m.helpFileError.Set("")
			if _, err := os.Stat(path); err != nil {
				m.helpFileError.Set(msg.HelpGuideFileMissing())
			} else if !openAirDrop(path) {
				m.helpFileError.Set(msg.HelpGuideAirDropUnavailable())
			} else {
				airdropConfirmed.Set(true)
				c.Announce(msg.HelpGuideAirDropOpened())
				cancelAirdrop = c.After(shortcutConfirmationDuration, func() {
					airdropConfirmed.Set(false)
				})
			}
		})
		finder := shortcutActionButton("help-finder-"+key, msg.HelpGuideFinder(), msg.HelpGuideFinderOpened(), phFolderOpen, false, false, false, finderConfirmed)
		finder.OnClick(func() {
			if cancelFinder != nil {
				cancelFinder()
			}
			finderConfirmed.Set(false)
			m.helpFileError.Set("")
			if _, err := os.Stat(path); err != nil {
				m.helpFileError.Set(msg.HelpGuideFileMissing())
			} else if m.win != nil {
				mygo.Shell.ShowItemInFolder(path)
				finderConfirmed.Set(true)
				c.Announce(msg.HelpGuideFinderOpened())
				cancelFinder = c.After(shortcutConfirmationDuration, func() {
					finderConfirmed.Set(false)
				})
			}
		})
	})
	ui.Show(func() bool { return m.helpFileError.Get() != "" }, func() {
		ui.Text(m.helpFileError).Role(ui.RoleStatus).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	})
}

func (m *Model) shortcutResultFor(topic string) shortcutResult {
	return m.shortcutResults.Get()[topic]
}

func (m *Model) shortcutCanAdvance(topic string) bool {
	return m.shortcutExporting.Get() == "" && m.shortcutResults.Get()[topic].path != ""
}

func (m *Model) shortcutExportStatus(msg locales.Messages, resultFn func() shortcutResult) {
	ui.Show(func() bool {
		return m.shortcutExporting.Get() == "" && resultFn().path == ""
	}, func() {
		text := func() string {
			if r := resultFn(); r.err != "" {
				return msg.ShortcutsSaveFailed(r.err)
			}
			return msg.HelpGuideExportFirst()
		}
		icon := func() *ui.SVG {
			if resultFn().err != "" {
				return phXCircleFill
			}
			return phInfo
		}
		ui.Row().Style(s.Width(s.Fill), s.Gap(7), s.Align(s.Center)).Children(func() {
			ui.Icon(icon).Style(s.Width(16), s.Height(16), s.TextColor(accentInkColor)).AccessHidden(true)
			ui.Text(text).Key("shortcut-status").Role(ui.RoleStatus).Style(s.Grow(1), s.MinWidth(0), s.FontSize(13))
		})
	})
}

func (m *Model) shortcutExportButton(msg locales.Messages, topic, key, label string, disabled any) ui.Element {
	c := ui.Current()
	savingFn := func() bool { return m.shortcutExporting.Get() == key }
	confirmed := ui.NewSignal(false)
	var lastAnnounced time.Time
	var cancelConfirm func()
	ui.OnCleanup(func() {
		if cancelConfirm != nil {
			cancelConfirm()
		}
	})
	ui.Watch(func() shortcutResult {
		if savingFn() {
			return shortcutResult{}
		}
		res := m.shortcutResults.Get()[topic]
		if res.button != key {
			return shortcutResult{}
		}
		return res
	}, func(res, _ shortcutResult) {
		if cancelConfirm != nil {
			cancelConfirm()
			cancelConfirm = nil
		}
		now := c.Now()
		if !res.confirmedUntil.IsZero() && res.confirmedUntil.After(now) {
			confirmed.Set(true)
			if res.confirmedUntil.After(lastAnnounced) {
				lastAnnounced = res.confirmedUntil
				c.Announce(msg.ShortcutsSaved(filepath.Base(res.path)))
			}
			cancelConfirm = c.After(res.confirmedUntil.Sub(now), func() {
				confirmed.Set(false)
			})
		} else {
			confirmed.Set(false)
		}
	})
	btnLabel := func() string {
		if savingFn() {
			return msg.ShortcutsSaving()
		}
		return label
	}
	isDisabled := func() bool {
		return savingFn() || readBoolValue(disabled)
	}
	return shortcutActionButton(key, btnLabel, msg.HelpGuideExportDone(), phExport, true, isDisabled, savingFn, confirmed)
}

func shortcutActionButton(key string, labelVal any, success string, icon *ui.SVG, primary bool, disabled, busy any, confirmed *ui.Signal[bool]) ui.Element {
	c := ui.Current()
	isConfirmed := func() bool { return !readBoolValue(busy) && confirmed.Get() }
	displayLabel := func() string {
		if isConfirmed() {
			return success
		}
		return readStringValue(labelVal)
	}
	var el ui.Element
	if primary {
		el = uiPrimaryBtn(key, "")
	} else {
		el = uiBtn(key, "")
	}
	el.Disabled(func() bool { return readBoolValue(disabled) }).
		Busy(func() bool { return readBoolValue(busy) }).
		Label(displayLabel)
	el.Children(func() {
		ui.Show(isConfirmed, func() {
			ui.Icon(phCheckCircleFill).Key("confirmed").Style(s.Width(15), s.Height(15), stepCheckEnterAttr)
		}, func() {
			ui.Show(func() bool { return readBoolValue(busy) && !c.Preferences().ReduceMotion }, func() {
				ui.Spinner().Style(s.Width(15), s.Height(15)).AccessHidden(true)
			}, func() {
				glyph := ui.Icon(icon).Key("action").Style(s.Width(15), s.Height(15))
				if icon == phPaperPlaneTiltDuotone {
					glyph.Style(
						ui.Animate(&ui.Transition{ExitDuration: 125 * time.Millisecond}),
						s.Exit(s.X(3), s.Y(-3), s.Rotate(-12)),
					)
				}
			})
		})
		ui.Text(displayLabel).Style(s.SingleLine(true))
	})
	return el
}

const shortcutConfirmationDuration = 1500 * time.Millisecond

func (m *Model) exportLaunchShortcut(key, name, launchURL string) {
	m.exportShortcut(helpShortcutLaunch, key, name, func(ctx context.Context, out, title string) error {
		return shortcuts.ExportLaunch(ctx, out, title, launchURL)
	})
}

func (m *Model) exportShortcut(topic, key, defaultName string, export func(context.Context, string, string) error) {
	if m.win == nil {
		return
	}
	if m.shortcutExporting.Peek() != "" {
		return
	}
	m.shortcutExporting.Set(key)

	win := m.win
	title := m.msgPeek().ShortcutsExport()
	filename := strings.NewReplacer("/", "-", "\\", "-", ":", "-").Replace(defaultName) + ".shortcut"
	go func() {
		out, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      win,
			Title:       title,
			DefaultPath: filename,
			Filters:     []mygo.FileFilter{{Name: "Shortcut", Extensions: []string{"shortcut"}}},
		})
		if err == nil && out != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			name := strings.TrimSuffix(filepath.Base(out), filepath.Ext(out))
			err = export(ctx, out, name)
			cancel()
		}
		win.Update(func() {
			m.shortcutExporting.Set("")
			cur := m.shortcutResults.Peek()
			next := make(map[string]shortcutResult, len(cur)+1)
			for k, v := range cur {
				next[k] = v
			}
			if err != nil {
				next[topic] = shortcutResult{err: err.Error()}
			} else if out != "" {
				next[topic] = shortcutResult{path: out, button: key, confirmedUntil: time.Now().Add(shortcutConfirmationDuration)}
			}
			m.shortcutResults.Set(next)
		})
	}()
}
