package shell

import (
	"path/filepath"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"koiside/locales"
)

const (
	localDevVPNURL  = "https://apps.apple.com/app/localdevvpn/id6755608044"
	liveSetupURL    = "https://livecontainer.github.io/docs/installation/lc_sidestore"
	verifyExpiryURL = "https://livecontainer.github.io/docs/guides/refresh-verification"
)

type helpGuideStep struct {
	label string
	body  []string
	extra func()
}

func (m *Model) startHelpGuide(topic string) {
	m.helpTopic.Set(topic)
	m.helpStep.Set(0)
	m.shortcutSchedule.Set(false)
	m.shortcutTroubleshooting.Set(false)
	m.helpFileError.Set("")
}

func (m *Model) helpGuideModal(msg locales.Messages) {
	c := ui.Current()
	winSize := c.Size()
	ui.DialogFor(m.helpTopic, func(topic string, panel ui.Element) {
		stepsMeta := ui.NewMemoFunc(func() struct {
			title string
			steps []helpGuideStep
		} {
			title, steps := m.helpGuideSteps(msg, topic)
			return struct {
				title string
				steps []helpGuideStep
			}{title: title, steps: steps}
		}, nil)
		panelWidth := func() s.Length { return s.Px(min(580, winSize.Get().Width-64)) }
		bodyHeight := func() float32 { return min(340, winSize.Get().Height-212) }

		panel.Key(topic).Style(s.Width(panelWidth), s.Gap(14))

		prevStep := m.helpStep.Peek()
		var stepDX float32
		ui.Watch(m.helpStep.Get, func(cur, _ int) {
			if cur > prevStep {
				stepDX = 8
			} else if cur < prevStep {
				stepDX = -8
			} else {
				stepDX = 0
			}
			prevStep = cur
		})

		stepCount := func() int {
			return len(stepsMeta.Get().steps)
		}
		curStep := func() int {
			st := m.helpStep.Get()
			n := stepCount()
			if st < 0 {
				return 0
			}
			if n > 0 && st >= n {
				return n - 1
			}
			return st
		}

		ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Box().Style(s.Width(42), s.Height(42), s.NoShrink(true), s.Radius(12), s.Background(s.Palette.Selection), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(helpGuideIcon(topic)).Style(s.Width(23), s.Height(23), s.TextColor(accentInkColor)).AccessHidden(true)
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
				ui.Text(func() string {
					return stepsMeta.Get().title
				}).Role(ui.RoleHeading).Style(s.FontWeight(s.Semibold), s.FontSize(19), s.LineHeight(1.25), s.LetterSpacing(-0.35), s.Balance(true))
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(accentInkColor), s.NoShrink(true))
					ui.Text(func() string {
						return stepsMeta.Get().steps[curStep()].label
					}).Style(s.FontWeight(s.Semibold), s.FontSize(12), s.TextColor(accentInkColor))
					ui.Text("·").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					ui.Text(func() string {
						return msg.GuideStepOf(curStep()+1, len(stepsMeta.Get().steps))
					}).Role(ui.RoleStatus).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), typoNumeric)
				})
			})
		})

		ui.Dynamic(func() {
			helpProgress(curStep, stepsMeta.Get().steps)
		})

		bodyHost := ui.Box().Style(s.Width(s.Fill)).ChildExit(s.Dynamic(func() s.Attr {
			if c.Preferences().ReduceMotion || stepDX == 0 {
				return s.Of(s.Opacity(0))
			}
			return s.Of(s.X(-stepDX), s.Opacity(0))
		}))
		bodyHost.Children(func() {
			ui.DynamicOn(curStep, func(step int) {
				steps := stepsMeta.Peek().steps
				body := ui.ScrollView().Key("help-guide-step-"+strconv.Itoa(step)).Style(
					s.Width(s.Fill),
					s.MaxHeight(func() s.Length { return s.Px(bodyHeight()) }),
				)
				if !c.Preferences().ReduceMotion {
					tr := helpStepTransition
					body.Style(
						ui.Animate(&tr),
						s.Enter(s.X(stepDX), s.Opacity(0.8)),
						s.Exit(s.Opacity(0)),
					)
				}
				body.Children(func() {
					ui.Column().Style(
						s.Width(s.Fill),
						s.MinHeight(func() s.Length { return s.Px(min(134, bodyHeight())) }),
						s.Padding(2, 3, 4, 0),
						s.Gap(10),
					).Children(func() {
						if len(steps[step].body) > 0 {
							ui.Column().Style(
								s.Width(s.Fill),
								s.Padding(10, 12),
								s.Gap(8),
								s.Radius(10),
								s.Background(s.Palette.Surface),
								s.BorderWidth(1),
								s.BorderColor(s.Palette.Border.Alpha(0.6)),
							).Children(func() {
								for idx, paragraph := range steps[step].body {
									ui.Row().Key(idx).Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Start)).Children(func() {
										ui.Box().Style(s.Width(18), s.Height(18), s.Radius(9), s.Background(s.Palette.Selection), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
											ui.Text(strconv.Itoa(idx+1)).Style(s.FontWeight(s.Semibold), s.FontSize(10), s.TextColor(accentInkColor), typoNumeric)
										})
										ui.Text(paragraph).Style(typoBody, s.Grow(1))
									})
								}
							})
						}
						if steps[step].extra != nil {
							steps[step].extra()
						}
					})
				})
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(8)).Children(func() {
			uiBtn("help-guide-close", msg.HelpGuideClose()).OnClick(func() {
				m.helpTopic.Set("")
			})
			ui.Box().Style(s.Grow(1))
			uiBtnWithTip("help-guide-previous", msg.HelpGuidePrevious(), func() bool {
				return curStep() == 0
			}, "").OnClick(func() {
				m.helpFileError.Set("")
				m.helpStep.Update(func(n int) int { return max(0, n-1) })
			})
			ui.Show(func() bool { return curStep()+1 < stepCount() }, func() {
				btnText := msg.HelpGuideNext() + " →"
				canAdvance := func() bool {
					return curStep() != 0 || !isShortcutGuide(topic) || m.shortcutCanAdvance(topic)
				}
				uiPrimaryBtnWithTip("help-guide-next", btnText, func() bool { return !canAdvance() }, "").OnClick(func() {
					m.helpFileError.Set("")
					m.helpStep.Update(func(n int) int { return n + 1 })
				})
			}, func() {
				uiPrimaryBtn("help-guide-finish", msg.HelpGuideFinish()).OnClick(func() {
					m.helpTopic.Set("")
				})
			})
		})
	})
}

func helpProgress(stepFn func() int, steps []helpGuideStep) {
	c := ui.Current()
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
		for i, item := range steps {
			i, item := i, item
			isPast := func() bool { return i < stepFn() }
			isCur := func() bool { return i == stepFn() }
			ui.Row().Key(i).Style(
				s.Grow(1),
				s.MinWidth(0),
				s.MinHeight(44),
				s.Padding(6, 10),
				s.Gap(8),
				s.Radius(10),
				s.BorderWidth(1),
				s.Dynamic(func() s.Attr {
					if isPast() {
						return s.Of(s.Background(s.Palette.Selection), s.BorderColor(s.Palette.Border))
					}
					if isCur() {
						return s.Of(s.Background(s.Palette.Selection), s.BorderColor(s.Palette.Accent))
					}
					return s.Of(s.Background(s.Palette.SurfaceHover), s.BorderColor(s.Palette.Border))
				}),
				ui.Animate(colorTransition),
				s.Align(s.Center),
			).Children(func() {
				ui.Box().Style(
					s.Width(22),
					s.Height(22),
					s.Radius(11),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Background(func() s.Color {
						if isPast() {
							return s.Palette.Surface
						}
						if isCur() {
							return s.Palette.Accent
						}
						return s.Palette.Surface
					}),
				).Children(func() {
					ui.Show(isPast, func() {
						icon := ui.Icon(phCheckCircleFill).Key("past").Style(s.Width(16), s.Height(16), s.TextColor(successInkColor)).AccessHidden(true)
						if !c.Preferences().ReduceMotion {
							icon.Style(stepCheckEnterAttr)
						}
					}, func() {
						ui.Text(strconv.Itoa(i+1)).Style(
							s.FontWeight(s.Bold),
							s.FontSize(11),
							s.TextColor(func() s.Color {
								if isCur() {
									return s.Palette.AccentText
								}
								return s.Palette.TextMuted
							}),
						).AccessHidden(true)
					})
				})
				ui.Text(item.label).Style(
					s.Grow(1),
					s.MinWidth(0),
					s.FontWeight(s.Bold),
					s.FontSize(12),
					s.TextColor(func() s.Color {
						if isPast() {
							return accentInkColor
						}
						if isCur() {
							return s.Palette.Text
						}
						return s.Palette.TextMuted
					}),
				)
			})
			if i+1 < len(steps) {
				fill := ui.AnimateTo(func() float32 {
					if isPast() {
						return 1
					}
					return 0
				}, motionFeedbackAnim)
				ui.Box().Key("help-step-link-"+strconv.Itoa(i)).Style(
					s.Width(16),
					s.Height(2),
					s.NoShrink(true),
					s.Radius(1),
					s.Background(s.Palette.Border),
				).AccessHidden(true).Children(func() {
					ui.Box().Style(
						s.Width(func() s.Length { return s.Px(16 * fill.Get()) }),
						s.Height(2),
						s.Radius(1),
						s.Background(accentInkColor),
					)
				})
			}
		}
	})
}

func helpDisclosure(key, label string, open *ui.Signal[bool], content func()) {
	c := ui.Current()
	ui.Column().Key(key).Style(s.NoShrink(true)).Children(func() {
		disclosure := ui.CollapsibleBase(open)
		disclosure.Trigger.Key("toggle").Label(label).Style(
			s.AlignSelf(s.Start),
			s.Align(s.Center),
			s.Padding(4, 8),
			s.Gap(6),
			s.Radius(c.Theme().Radius),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
			ui.Animate(colorTransition),
		).Children(func() {
			ui.Icon(phCaretRight).Style(
				s.Width(14),
				s.Height(14),
				s.TextColor(s.Palette.TextMuted),
				s.Rotate(func() float32 {
					if open.Get() {
						return 90
					}
					return 0
				}),
				ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true}),
			)
			ui.Text(label).Style(s.FontSize(13))
		})
		disclosure.Panel(func(panel ui.Element) {
			panel.Style(
				s.Padding(4, 0, 4, 28),
				s.Gap(8),
				ui.Animate(&ui.Transition{Animation: ui.Snappy}),
				s.Enter(s.Collapse(true), s.Opacity(0), s.Y(-4)),
				s.Exit(s.Collapse(true), s.Opacity(0), s.Y(-4)),
			)
			content()
		})
	})
}

func helpGuideIcon(topic string) *ui.SVG {
	switch topic {
	case "connect":
		return phDeviceDuotone
	case "missing":
		return phMagnifyingGlassDuotone
	case "refresh", helpShortcutRefresh:
		return phRefresh
	case "vpn":
		return phShieldCheck
	case "livecontainer", helpShortcutLaunch:
		return phCubeFill
	default:
		return phCompassFill
	}
}

func (m *Model) helpGuideSteps(msg locales.Messages, topic string) (string, []helpGuideStep) {
	switch topic {
	case helpShortcutRefresh, helpShortcutLaunch:
		return m.shortcutGuideSteps(msg, topic)
	case "connect":
		return msg.HelpTopicConnectTitle(), []helpGuideStep{
			{label: msg.GuideStep1Title(), body: []string{msg.HelpGuideConnectCable()}},
			{label: msg.HelpGuideTrust(), body: []string{msg.HelpGuideConnectTrust()}},
			{label: msg.HelpGuideCheckDevice(), body: []string{msg.HelpGuideConnectCheck()}, extra: func() { m.helpDeviceCheck(msg) }},
		}
	case "setup":
		return msg.HelpTopicSetupTitle(), []helpGuideStep{
			{label: msg.HelpGuideInstall(), body: []string{msg.HelpGuideSetupInstall()}, extra: func() {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
					m.helpDeviceLink(msg, 0)
					m.helpRecoveryLink(msg)
				})
			}},
			{label: msg.HelpGuideTrust(), body: []string{msg.PostInstallStepDevMode(), msg.PostInstallStepTrust()}},
			{label: msg.HelpGuideTestRefresh(), body: []string{msg.PostInstallStepRefresh(), msg.PostInstallStepLCSS()}, extra: func() {
				m.helpLink("help-setup-vpn", msg.ToolInstallLocalDevVPNBtn(), localDevVPNURL)
			}},
		}
	case "missing":
		return msg.HelpTopicMissingFileTitle(), []helpGuideStep{
			{label: msg.HelpGuideCheckTransfer(), body: []string{msg.HelpGuideMissingCheck()}, extra: func() {
				ui.Text(func() string { return m.transferStatusText(msg) }).Role(ui.RoleStatus).Style(s.FontSize(12), s.TextColor(accentInkColor))
				ui.Dynamic(func() {
					if path := m.exportedPath.Get(); path != "" {
						ui.Text(filepath.Base(path)).Style(s.FontSize(12))
						m.helpFileActions(msg, path, "ipa")
					}
				})
				m.helpDeviceLink(msg, 2)
			}},
			{label: msg.HelpGuideFindFile(), body: []string{msg.HelpGuideMissingFind()}},
			{label: msg.HelpGuideImport(), body: []string{msg.HelpGuideMissingImport()}},
		}
	case "refresh":
		return msg.HelpTopicRefreshTitle(), []helpGuideStep{
			{label: msg.HelpGuideCheckLaunch(), body: []string{msg.MaintainRecoverySubtitle(), msg.MaintainRecoveryExpiredDesc()}, extra: func() {
				m.helpRecoveryLink(msg)
			}},
			{label: msg.HelpGuideTestRefresh(), body: []string{msg.MaintainRecoveryOpenableDesc(), msg.HelpGuideRefreshSession()}, extra: func() {
				uiBtn("help-open-refresh-shortcut", msg.HelpGuideRefreshShortcut()).OnClick(func() {
					m.startHelpGuide(helpShortcutRefresh)
				})
			}},
			{label: msg.HelpGuideVerify(), body: []string{msg.MaintainExpiryNote()}, extra: func() {
				m.helpLink("help-verify-expiry", msg.MaintainVerifyProfile(), verifyExpiryURL)
			}},
		}
	case "vpn":
		return "LocalDevVPN", []helpGuideStep{
			{label: msg.HelpGuideInstall(), body: []string{msg.ToolLocalDevVPNLimitation()}, extra: func() {
				m.helpLink("help-vpn-install", msg.ToolInstallLocalDevVPNBtn(), localDevVPNURL)
			}},
			{label: msg.HelpGuideCheckDevice(), body: []string{msg.HelpGuideVPNConnect()}},
			{label: msg.HelpGuideVerify(), body: []string{msg.HelpGuideVPNCheck()}},
		}
	default: // livecontainer
		return "LiveContainer", []helpGuideStep{
			{label: msg.HelpGuideInstall(), body: []string{msg.HelpGuideLiveInstall()}, extra: func() {
				m.helpDeviceLink(msg, 0)
				m.helpLink("help-live-guide", msg.ToolsOpenGuide(), liveSetupURL)
			}},
			{label: msg.HelpGuideImport(), body: []string{msg.HelpGuideLiveImport()}},
			{label: msg.HelpGuideCheckLaunch(), body: []string{msg.LcAdvancedMultiDesc()}, extra: func() {
				uiBtn("help-open-launch-shortcut", msg.HelpGuideLaunchShortcut()).OnClick(func() {
					m.startHelpGuide(helpShortcutLaunch)
				})
			}},
		}
	}
}

func (m *Model) helpDeviceCheck(msg locales.Messages) {
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8), s.Align(s.Center)).Children(func() {
		m.helpRescan(msg, "help-detect-device")
		m.helpDeviceLink(msg, 0)
	})
	ui.Text(func() string { return m.deviceStatusText(msg) }).Role(ui.RoleStatus).Style(s.FontSize(13), s.FontWeight(s.Bold))
}

func (m *Model) helpRescan(msg locales.Messages, key string) {
	busy := func() bool { return m.deviceProbing.Get() }
	label := func() string {
		if busy() {
			return msg.HelpGuideScanning()
		}
		return msg.GuideRetry()
	}
	uiBtnWithTip(key, label, busy, "").OnClick(func() {
		m.detectDevices()
	})
}

func (m *Model) helpDeviceLink(msg locales.Messages, tab int) {
	label := msg.ToolsManageOnDeviceBtn()
	if tab == 2 {
		label = msg.DeviceTabDocs()
	}
	uiBtn("help-open-device", label).OnClick(func() {
		m.helpTopic.Set("")
		m.deviceTab.Set(tab)
		m.section.Set("设备")
	})
}

func (m *Model) helpRecoveryLink(msg locales.Messages) {
	uiBtn("help-open-recovery", msg.MaintainRecoveryTitle()).OnClick(func() {
		m.helpTopic.Set("")
		m.recoveryMode.Set(true)
		m.goTaskSection("维护", 5)
	})
}

func (m *Model) helpLink(key, label, url string) {
	c := ui.Current()
	uiBtn(key, label).OnClick(func() {
		c.OpenURL(url)
	})
}
