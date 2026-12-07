package shell

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"koiside/locales"
)

type toolGuide struct {
	name   string
	state  string
	next   string
	topic  string
	source string
}

func toolBadgeStyle(name string) (*ui.SVG, s.Color) {
	switch name {
	case "SideStore":
		return phLightningFill, s.Hex("#1769D2")
	case "LocalDevVPN":
		return phShieldFill, s.Hex("#0284C7")
	default:
		return phCubeFill, s.Hex("#0D9488")
	}
}

func (m *Model) guides(msg locales.Messages) []toolGuide {
	sideState := msg.ToolSideStoreState()
	vpnState := msg.ToolVPNState()
	lcState := msg.ToolLCState()
	queried := m.appsQueried.Get()
	side := m.sideStoreApp.Get()
	sideEmbedded := m.sideStoreEmbedded.Get()
	vpn := m.vpnApp.Get()
	lc := m.lcApp.Get()
	if queried {
		if side != nil {
			sideState = msg.DeviceToolDetected(valueOrUnknown(msg, side.Version))
		} else if sideEmbedded {
			sideState = msg.DeviceToolEmbeddedInLC()
		} else {
			sideState = msg.DeviceToolNotDetected()
		}
		if vpn != nil {
			vpnState = msg.DeviceToolDetected(valueOrUnknown(msg, vpn.Version))
		} else {
			vpnState = msg.DeviceToolNotDetected()
		}
		if lc != nil {
			lcState = msg.DeviceToolDetected(valueOrUnknown(msg, lc.Version))
		} else {
			lcState = msg.DeviceToolNotDetected()
		}
	}
	return []toolGuide{
		{name: "SideStore", state: sideState, next: msg.ToolSideStoreNext(), topic: "setup"},
		{name: "LocalDevVPN", state: vpnState, next: msg.ToolVPNNext(), topic: "vpn", source: localDevVPNURL},
		{name: "LiveContainer", state: lcState, next: msg.ToolLCNext(), topic: "livecontainer"},
	}
}

func (m *Model) tools(msg locales.Messages) {
	c := ui.Current()
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
			ui.Text(msg.HelpHubTitle()).Style(s.FontSize(26), s.FontWeight(s.Bold))
			ui.Text(msg.HelpHubSubtitle()).Style(s.TextColor(s.Palette.TextMuted))
		})
		ui.Show(func() bool { return m.lastTaskSection.Get() != "" }, func() {
			uiBtn("help-back-to-task", msg.BackToTask()).OnClick(func() {
				m.section.Set(m.lastTaskSection.Peek())
			})
		})
	})

	insetGroup("help-topics-group", func() {
		topicRow := func(id string, icon *ui.SVG, title, desc string) {
			row := ui.ButtonBase().Key("help-topic-"+id).Group().Style(
				s.Width(s.Fill),
				s.Padding(14, 18),
				s.Background(s.Palette.Surface),
				s.Hover(s.Background(s.Palette.SurfaceHover)),
				s.Cursor(s.CursorPointer),
				pressPoseAttr(0.992),
			).Label(title).Description(desc)
			row.Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
					ui.Icon(icon).Style(s.Width(20), s.Height(20), s.TextColor(accentInkColor))
					ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
						ui.Text(title).Style(s.FontWeight(s.Bold), s.FontSize(14))
						ui.Text(desc).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					})
					rowCaret(15)
				})
			})
			row.OnClick(func() {
				m.startHelpGuide(id)
			})
		}

		topicRow("connect", phUSB, msg.HelpTopicConnectTitle(), msg.HelpTopicConnectDesc())
		ui.Divider()
		topicRow("setup", phCompass, msg.HelpTopicSetupTitle(), msg.HelpTopicSetupDesc())
		ui.Divider()
		topicRow("missing", phFolderOpen, msg.HelpTopicMissingFileTitle(), msg.HelpTopicMissingFileDesc())
		ui.Divider()
		topicRow("refresh", phRefresh, msg.HelpTopicRefreshTitle(), msg.HelpTopicRefreshDesc())
	})

	m.shortcutsPanel(msg)

	ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
		ui.Text(msg.ToolsTitle()).Style(s.FontSize(16), s.FontWeight(s.Bold))
		ui.Text(msg.ToolsDetectedNote()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	})

	winSize := c.Size()
	stackToolRow := func() bool {
		w := winSize.Get().Width
		return w > 0 && w < mediumWidth
	}

	insetGroup("tools-list-group", func() {
		ui.Dynamic(func() {
			allGuides := m.guides(msg)
			for idx, guide := range allGuides {
				guide := guide
				glyph, iconBg := toolBadgeStyle(guide.name)
				renderInfo := func() {
					ui.Row().Style(
						s.Width(40),
						s.Height(40),
						s.Radius(10),
						s.Background(iconBg),
						s.NoShrink(true),
						s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: s.RGBA(255, 255, 255, 0.22), Inset: true}),
						s.Align(s.Center),
						s.Justify(s.Center),
					).Children(func() {
						ui.Icon(glyph).Style(s.Width(20), s.Height(20), s.TextColor(s.Hex("#FFFFFF")))
					})
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.Text(guide.name).Style(s.FontWeight(s.Bold), s.FontSize(15))
							ui.Text(msg.ToolsStatusPrefix(guide.state)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
						})
						ui.Text(guide.next).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
						if guide.name == "LocalDevVPN" {
							ui.Text(msg.ToolLocalDevVPNLimitation()).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						}
					})
				}
				renderActions := func() {
					ui.Row().Style(s.Wrap(true), s.Gap(8)).Children(func() {
						switch guide.name {
						case "LocalDevVPN":
							uiBtn("tools-open-localdevvpn", msg.ToolInstallLocalDevVPNBtn()).OnClick(func() {
								c.OpenURL(guide.source)
							})
						default:
							uiBtn("tools-manage-device-"+guide.name, msg.ToolsManageOnDeviceBtn()).OnClick(func() {
								m.section.Set("设备")
							})
						}
						uiBtn("tool-"+guide.name, msg.HelpGuideOpen()).OnClick(func() {
							m.startHelpGuide(guide.topic)
						})
					})
				}
				ui.Show(stackToolRow, func() {
					ui.Column().Key("tool-card-"+guide.name).Style(s.Width(s.Fill), s.Padding(14, 16), s.Gap(10)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Start)).Children(renderInfo)
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(renderActions)
					})
				}, func() {
					ui.Row().Key("tool-card-"+guide.name).Style(s.Width(s.Fill), s.Padding(16, 18), s.Gap(14), s.Align(s.Center)).Children(func() {
						renderInfo()
						renderActions()
					})
				})
				if idx < len(allGuides)-1 {
					ui.Divider()
				}
			}
		})
		m.toolInstallStatusRow(msg)
	})
}

func (m *Model) guide(msg locales.Messages) {
	stepFn := func() int {
		step := m.guideStep.Get()
		if step < 1 || step > 3 {
			return 1
		}
		return step
	}

	stepIndicatorBar(stepFn, []string{
		msg.GuideStep1Tab(),
		msg.GuideStep2Tab(),
		msg.GuideStep3Tab(),
	}, func(n int) { m.guideStep.Set(n) })

	ui.Text(func() string { return msg.GuideStepOf(stepFn(), 3) }).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))

	ui.DynamicOn(stepFn, func(step int) {
		switch step {
		case 1:
			ui.Text(msg.GuideStep1Title()).Style(s.FontSize(26), s.FontWeight(s.Bold))
			ui.Text(msg.GuideStep1Desc()).Style(s.TextColor(s.Palette.TextMuted))

			surfaceCard("guide-device-card").Style(s.Padding(24, 24), s.Gap(14), s.Align(s.Center)).Children(func() {
				ui.Image(phDeviceDuotone).Style(s.Width(58), s.Height(58), s.TextColor(accentInkColor))
				ui.Show(m.hasConnectedDevice, func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Row().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(s.Hex("#10B981")))
						ui.Text(msg.GuideStep1Connected()).Style(s.FontWeight(s.Bold), s.FontSize(15))
					})
				}, func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Spinner().Label(msg.GuideStep1Waiting())
						ui.Text(msg.GuideStep1Waiting()).Style(s.FontWeight(s.Bold), s.FontSize(15))
					})
				})
				ui.Text(func() string { return m.deviceStatusText(msg) }).Key("guide-device").Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
				ui.Text(msg.GuideStep1CableHint()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				uiBtn("guide-retry", msg.GuideRetry()).OnClick(func() {
					m.detectDevices()
				})
			})

			ui.Row().Style(s.Gap(10)).Children(func() {
				uiBtn("detect-later", msg.GuideConnectLater()).OnClick(func() {
					m.section.Set("准备")
				})
				uiBtn("skip-guide", msg.GuideSkip()).OnClick(func() {
					m.section.Set("准备")
				})
				uiPrimaryBtn("guide-next-1", msg.GuideContinue()).OnClick(func() {
					m.guideStep.Set(2)
				})
			})

		case 2:
			ui.Text(msg.GuideStep2Title()).Style(s.FontSize(26), s.FontWeight(s.Bold))
			ui.Text(msg.GuideStep2Desc()).Style(s.TextColor(s.Palette.TextMuted))

			surfaceCard("guide-ipa-card").Style(s.Padding(24, 24), s.Gap(12), s.Align(s.Center)).Children(func() {
				ui.Image(phPackageDuotone).Style(s.Width(58), s.Height(58), s.TextColor(accentInkColor))
				ui.Show(func() bool { return len(m.archives()) > 0 }, func() {
					ui.Text(func() string { return msg.GuideStep2Ready(len(m.archives())) }).Style(s.FontSize(14), s.FontWeight(s.Bold))
				}, func() {
					ui.Text(msg.GuideStep2Empty()).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
				})
				uiBtn("guide-import-ipa", msg.ImportIPA()).OnClick(func() {
					m.pickIPA()
				})
			})

			ui.Row().Style(s.Gap(10)).Children(func() {
				uiBtn("guide-back-2", msg.NavBack()).OnClick(func() {
					m.guideStep.Set(1)
				})
				uiBtn("skip-guide", msg.GuideSkip()).OnClick(func() {
					m.section.Set("准备")
				})
				uiPrimaryBtn("guide-next-2", msg.GuideContinue()).OnClick(func() {
					m.guideStep.Set(3)
				})
			})

		case 3:
			ui.Text(msg.GuideStep3Title()).Style(s.FontSize(26), s.FontWeight(s.Bold))
			ui.Text(msg.GuideStep3Desc()).Style(s.TextColor(s.Palette.TextMuted))

			surfaceCard("guide-transfer-card").Style(s.Padding(20, 24), s.Gap(10)).Children(func() {
				ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
					ui.Image(phPaperPlaneTiltDuotone).Style(s.Width(28), s.Height(28), s.TextColor(accentInkColor))
					ui.Text(msg.PostInstallChecklistTitle()).Style(s.FontWeight(s.Bold), s.FontSize(15))
				})
				ui.Text(msg.PostInstallStepDevMode()).Style(s.FontSize(13))
				ui.Text(msg.PostInstallStepTrust()).Style(s.FontSize(13))
				ui.Text(msg.PostInstallStepRefresh()).Style(s.FontSize(13))
				ui.Text(msg.PostInstallStepLCSS()).Style(s.FontSize(13))
				ui.Divider()
				ui.Text(msg.TransferNextSteps()).Style(s.FontWeight(s.Bold), s.FontSize(14))
				ui.Text(msg.TransferNextStep1()).Style(s.FontSize(12))
				ui.Text(msg.TransferNextStep2()).Style(s.FontSize(12))
				ui.Text(msg.TransferNextStep3()).Style(s.FontSize(12))
				ui.Text(msg.GuideStep3Note()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				ui.Show(func() bool {
					_ = m.accountsTick.Get()
					return m.services.Accounts != nil && !m.services.Accounts.Developer().SignedIn()
				}, func() {
					uiBtn("guide-signin-apple", msg.RoutePrecheckSignInBtn()).OnClick(func() {
						m.navigateToAccountForLogin("guide", "引导", 3)
					})
				})
			})
			ui.Row().Style(s.Gap(10)).Children(func() {
				uiBtn("guide-back-3", msg.NavBack()).OnClick(func() {
					m.guideStep.Set(2)
				})
				uiBtn("skip-guide", msg.GuideSkip()).OnClick(func() {
					m.section.Set("准备")
				})
				uiPrimaryBtn("guide-finish", msg.GuideFinish()).OnClick(func() {
					m.guideStep.Set(1)
					m.section.Set("准备")
				})
			})
		}
	})

	ui.Text(msg.GuideSkipNote()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
}
