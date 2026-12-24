package shell

import (
	"context"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"koiside/locales"
	"koiside/pkg/appleauth"
	"koiside/pkg/devportal"
)

type loginVerification uint8

const (
	verifyDeveloper loginVerification = iota + 1
	verifyStore
)

const (
	accountTabDeveloper = 0
	accountTabStore     = 1
)

const (
	anisettePresetJkcoxson  = "mac-ani.jkcoxson.com"
	anisettePresetSideStore = "new.ani.sidestore.io"
)

type accountTabStatus uint8

const (
	accountTabSignedOut accountTabStatus = iota
	accountTabSignedIn
	accountTabSigningIn
	accountTabRestoring
	accountTabVerify
)

func matchAnisettePreset(url, customLabel string) string {
	switch url {
	case "https://" + anisettePresetJkcoxson, "http://" + anisettePresetJkcoxson, anisettePresetJkcoxson:
		return anisettePresetJkcoxson
	case "https://" + anisettePresetSideStore, "http://" + anisettePresetSideStore, anisettePresetSideStore:
		return anisettePresetSideStore
	default:
		return customLabel
	}
}

// RestoreAccountSessions loads saved accounts without blocking the workspace.
func (m *Model) RestoreAccountSessions(ctx context.Context) {
	mgr := m.services.Accounts
	m.onUI(func() {
		m.developerRestoring.Set(true)
		m.storeRestoring.Set(true)
	})

	restore := func(sig *ui.Signal[bool], load func(context.Context) error) {
		_ = load(ctx)
		m.onUI(func() {
			sig.Set(false)
			if sig == m.storeRestoring && m.storeCountry.Peek() == "" {
				if cc := mgr.Store().CountryCode(); cc != "" {
					m.storeCountry.Set(cc)
				}
			}
			m.bumpAccounts()
		})
	}
	go restore(m.storeRestoring, mgr.RestoreStoreSession)
	go restore(m.developerRestoring, mgr.RestoreDeveloperSession)
}

func (m *Model) accountView(msg locales.Messages) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		ui.Text(msg.AccountTitle()).Style(s.FontSize(26), s.FontWeight(s.Bold))
		ui.Text(msg.AccountSubtitle()).Style(s.TextColor(s.Palette.TextMuted))
	})

	m.renderAccountRolesCard(msg)
	m.renderAccountTabs(msg)

	ui.Dynamic(func() {
		switch m.accountTab.Get() {
		case accountTabStore:
			m.renderStoreAccountTab(msg)
		default:
			m.renderDeveloperAccountTab(msg)
		}
	})
}

func resolveAccountTabStatus(signedIn, busy, restoring, awaitingCode bool) accountTabStatus {
	switch {
	case awaitingCode:
		return accountTabVerify
	case restoring:
		return accountTabRestoring
	case busy:
		return accountTabSigningIn
	case signedIn:
		return accountTabSignedIn
	default:
		return accountTabSignedOut
	}
}

func accountTabStatusVisual(t *ui.Theme, msg locales.Messages, st accountTabStatus, active bool) (label string, dotColor, textColor, badgeBg s.Color) {
	switch st {
	case accountTabSignedIn:
		dotColor = s.Hex("#10B981")
		if t.Dark {
			textColor = s.Hex("#34D399")
			badgeBg = s.Hex("#10B981").Alpha(0.16)
		} else {
			textColor = s.Hex("#065F46")
			badgeBg = s.Hex("#10B981").Alpha(0.14)
		}
		return msg.AccountTabStatusSignedIn(), dotColor, textColor, badgeBg
	case accountTabVerify:
		dotColor = s.Hex("#F59E0B")
		if t.Dark {
			textColor = s.Hex("#FBBF24")
			badgeBg = s.Hex("#F59E0B").Alpha(0.16)
		} else {
			textColor = s.Hex("#92400E")
			badgeBg = s.Hex("#F59E0B").Alpha(0.16)
		}
		return msg.AccountTabStatusVerify(), dotColor, textColor, badgeBg
	case accountTabRestoring:
		ink := accentInk(t)
		return msg.AccountTabStatusRestoring(), ink, ink, t.Selection
	case accountTabSigningIn:
		ink := accentInk(t)
		return msg.AccountTabStatusSigningIn(), ink, ink, t.Selection
	default:
		dotColor = t.TextMuted.Alpha(0.45)
		textColor = t.TextMuted
		if active && !t.Dark {
			textColor = s.Hex("#475569")
		}
		return msg.AccountTabStatusSignedOut(), dotColor, textColor, s.Transparent
	}
}

func (m *Model) renderAccountRolesCard(msg locales.Messages) {
	c := ui.Current()
	stackRoles := func() bool {
		winW := c.Size().Get().Width
		return winW > 0 && winW < mediumWidth
	}

	roleItem := func(key string, icon *ui.SVG, title, desc string) {
		ui.Row().Key(key).Style(s.Grow(1), s.MinWidth(0), s.Gap(12), s.Align(s.Start)).Children(func() {
			ui.Row().Style(s.Width(32), s.Height(32), s.Radius(8), s.Background(s.Palette.Selection), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(icon).Style(s.Width(16), s.Height(16), s.TextColor(accentInkColor))
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
				ui.Text(title).Style(s.FontWeight(s.Bold), s.FontSize(13))
				ui.Text(desc).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
		})
	}

	surfaceCard("account-roles-card").Style(s.Padding(14, 18)).Children(func() {
		ui.Show(stackRoles, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
				roleItem("account-role-dev", phKey, msg.AccountRoleDevTitle(), msg.AccountRoleDevDesc())
				ui.Divider()
				roleItem("account-role-store", phImport, msg.AccountRoleStoreTitle(), msg.AccountRoleStoreDesc())
			})
		}, func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Stretch)).Children(func() {
				roleItem("account-role-dev", phKey, msg.AccountRoleDevTitle(), msg.AccountRoleDevDesc())
				ui.Divider()
				roleItem("account-role-store", phImport, msg.AccountRoleStoreTitle(), msg.AccountRoleStoreDesc())
			})
		})
	})
}

func (m *Model) renderAccountTabs(msg locales.Messages) {
	c := ui.Current()
	t := c.Theme()
	fillEqually := func() bool {
		winW := c.Size().Get().Width
		return winW > 0 && winW < mediumWidth
	}

	items := []struct {
		key   string
		title string
	}{
		{key: "account-tab-dev", title: msg.AccountTabDeveloper()},
		{key: "account-tab-store", title: msg.AccountTabStore()},
	}

	ui.Row().Key("account-tabs-row").Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
		parts := ui.SegmentedBase(m.accountTab)
		parts.Group.Key("account-sub-tab").Label(msg.AccountTitle()).Style(
			s.Align(s.Stretch),
			s.Padding(t.Space(0.5)),
			s.Gap(t.Space(0.5)),
			s.Radius(t.Radius),
			s.Background(s.Palette.Surface),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
			s.Dynamic(func() s.Attr {
				if fillEqually() {
					return s.Width(s.Fill)
				}
				return s.Of()
			}),
		).Children(func() {
			for i, item := range items {
				idx := i
				item := item
				statusFn := func() accountTabStatus {
					m.accountsTick.Get()
					mgr := m.services.Accounts
					if idx == accountTabDeveloper {
						devSess := mgr.Developer()
						return resolveAccountTabStatus(devSess != nil && devSess.SignedIn(), m.loginBusy.Get(), m.developerRestoring.Get(), m.twoFactorAwaiting.Get())
					}
					storeSess := mgr.Store()
					return resolveAccountTabStatus(storeSess != nil && storeSess.SignedIn(), m.storeLoginBusy.Get(), m.storeRestoring.Get(), m.store2FAAwaiting.Get())
				}
				activeFn := func() bool { return m.accountTab.Get() == idx }
				visualFn := func() (string, s.Color, s.Color, s.Color) {
					return accountTabStatusVisual(c.Theme(), msg, statusFn(), activeFn())
				}
				seg := parts.Segment().
					Label(item.title).
					Description(func() string { l, _, _, _ := visualFn(); return l }).
					Style(
						s.Padding(6, 12),
						s.Radius(max(4, t.Radius-2)),
						s.Gap(8),
						s.Cursor(s.CursorPointer),
						ui.Animate(colorTransition),
						s.Hover(s.Background(s.Palette.SurfaceHover)),
						s.Checked(
							s.Background(s.Palette.SurfacePressed),
							s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 2, Color: s.LightDark(s.RGBA(0, 0, 0, 0.12), s.RGBA(0, 0, 0, 0.28))}),
						),
						s.Dynamic(func() s.Attr {
							if fillEqually() {
								return s.Of(s.Width(0), s.Grow(1), s.Justify(s.Center))
							}
							return s.Of()
						}),
						pressPoseAttr(0.988),
					)
				seg.Children(func() {
					dotColorAnim := ui.AnimateColorTo(func() s.Color {
						_, dc, _, _ := visualFn()
						return dc
					}, motionStatusColorAnim)
					ui.Row().Key(item.key+"-dot").Style(
						s.Width(7), s.Height(7), s.Radius(3.5), s.NoShrink(true),
						s.Background(dotColorAnim.Get),
					)
					ui.Text(item.title).Style(
						s.FontSize(13),
						s.SingleLine(true),
						s.Dynamic(func() s.Attr {
							if activeFn() {
								return s.Of(s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
							}
							return s.TextColor(s.Palette.TextMuted)
						}),
					)
					ui.Row().Key(item.key+"-status").Style(
						s.Padding(1, 7), s.Radius(999), s.NoShrink(true),
						s.Background(func() s.Color {
							_, _, _, bg := visualFn()
							return bg
						}),
					).Children(func() {
						ui.Text(func() string {
							l, _, _, _ := visualFn()
							return l
						}).Style(
							s.FontSize(11),
							s.SingleLine(true),
							s.TextColor(func() s.Color {
								_, _, tc, _ := visualFn()
								return tc
							}),
							s.Dynamic(func() s.Attr {
								if statusFn() != accountTabSignedOut {
									return s.FontWeight(s.Bold)
								}
								return s.Of()
							}),
						)
					})
				})
			}
		})
	})
}

func (m *Model) renderDeveloperAccountTab(msg locales.Messages) {
	mgr := m.services.Accounts

	ui.Dynamic(func() {
		m.accountsTick.Get()
		devSess := mgr.Developer()
		busy := m.loginBusy.Get()
		awaitingCode := m.twoFactorAwaiting.Get()
		restoring := m.developerRestoring.Get()

		if busy || awaitingCode || restoring {
			surfaceCard("account-signin-card").Style(s.Padding(18, 20), s.Gap(12)).Children(func() {
				ui.Text(msg.AccountSignInTitle()).Style(s.FontWeight(s.Bold), s.FontSize(16))
				if awaitingCode {
					m.loginVerificationRow(msg, "developer-verification", msg.Account2FATitle(), verifyDeveloper)
				} else if restoring {
					loginLoading("developer-signin-status", msg.AccountRestoringSession())
				} else {
					loginLoading("developer-signin-status", msg.AccountSigningIn())
				}
			})
			return
		}

		if devSess != nil && devSess.SignedIn() {
			insetGroup("account-signedin-group", func() {
				ui.Row().Style(s.Width(s.Fill), s.Padding(16, 18), s.Gap(14), s.Align(s.Center)).Children(func() {
					ui.Row().Style(s.Width(40), s.Height(40), s.Radius(20), s.Background(s.Palette.Selection), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Icon(phAccountFill).Style(s.Width(24), s.Height(24), s.TextColor(accentInkColor))
					})
					ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
						ui.Text(msg.AccountStatusSignedIn(devSess.Email())).Key("account-status-title").Role(ui.RoleStatus).Style(s.FontWeight(s.Bold), s.FontSize(15))
						if name := devSess.FullName(); name != "" {
							ui.Text(name).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
						}
						if team, ok := devSess.ActiveTeam(); ok {
							kind := msg.AccountTeamPaid()
							if team.IsFreePersonal() {
								kind = msg.AccountTeamFree()
							}
							monoText(fmt.Sprintf("%s · %s (%s)", msg.AccountTeamLabel(), team.Name, kind)).Role(ui.RoleStatus).Style(s.FontSize(11), s.TextColor(accentInkColor))
						}
					})
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						uiBtn("account-reauth", msg.AccountReauthBtn()).OnClick(func() {
							m.reauthPassword.Set("")
							m.reauthOpen.Set(true)
						})
						uiBtn("account-sign-out", msg.AccountSignOutBtn()).OnClick(func() {
							mgr.SignOutDeveloper()
							m.portalCerts.Set(nil)
							m.portalCertErr.Set("")
							m.portalQuotaKnown.Set(false)
							m.bumpAccounts()
							m.addLog("developer account signed out")
						})
					})
				})
			})

			isFreeTeam := false
			if team, ok := devSess.ActiveTeam(); ok {
				isFreeTeam = team.IsFreePersonal()
			}

			insetGroup("account-certs-group", func() {
				ui.Row().Style(s.Width(s.Fill), s.Padding(14, 18), s.Gap(10), s.Align(s.Center)).Children(func() {
					ui.Icon(phKey).Style(s.Width(18), s.Height(18), s.TextColor(accentInkColor))
					ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
						ui.Text(msg.AccountCertsTitle()).Style(s.FontWeight(s.Bold), s.FontSize(14))
						ui.Dynamic(func() {
							quotaKnown := m.portalQuotaKnown.Get()
							avail := m.portalAppIDsAvail.Get()
							maxQ := m.portalAppIDsMax.Get()
							appIDs := m.portalAppIDs.Get()
							certsLoadedPre := m.portalCertsLoaded.Get()
							if quotaKnown && isFreeTeam {
								ui.Text(msg.AccountAppIDQuotaFree(int(avail), int(maxQ))).Key("account-appid-quota").Role(ui.RoleStatus).Style(s.FontSize(11), s.TextColor(accentInkColor))
							} else if certsLoadedPre {
								monoText(msg.AccountAppIDQuotaPaid(len(appIDs))).Role(ui.RoleStatus).Style(s.FontSize(11), s.TextColor(accentInkColor))
							}
						})
					})
					uiBtn("account-load-certs", msg.AccountLoadCertsBtn()).Disabled(m.certsLoading).OnClick(func() {
						m.loadPortalCertsAndQuota()
					})
				})

				ui.Dynamic(func() {
					certErr := m.portalCertErr.Get()
					certsLoaded := m.portalCertsLoaded.Get()
					certs := m.portalCerts.Get()
					appIDs := m.portalAppIDs.Get()

					if certErr != "" {
						ui.Divider()
						ui.Row().Style(s.Width(s.Fill), s.Padding(10, 18)).Children(func() {
							ui.Text(friendlyError(msg, certErr)).Style(s.FontSize(12), s.TextColor(s.Hex("#EF4444")))
						})
						return
					}
					if !certsLoaded {
						ui.Row().Style(s.Width(s.Fill), s.Padding(12, 18)).Children(func() {
							ui.Text(msg.AccountCertEmpty()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
						})
						return
					}

					for idx, cert := range certs {
						cert := cert
						hasLocal := devportal.HasLocalRSAKeyForCert(devSess.Email(), cert, mgr.Storage())
						ui.Divider()
						ui.Row().Key(fmt.Sprintf("cert-row-%d", idx)).Style(s.Width(s.Fill), s.Padding(10, 18), s.Gap(10), s.Align(s.Center)).Children(func() {
							ui.Column().Style(s.Grow(1), s.Gap(3)).Children(func() {
								ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
									ui.Text(valueOrUnknown(msg, cert.Name)).Style(s.FontWeight(s.Bold), s.FontSize(12))
									if hasLocal {
										ui.Row().Style(s.Padding(2, 7), s.Radius(6), s.Background(s.Palette.Selection)).Children(func() {
											ui.Text(msg.AccountLocalKeyBadge()).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(accentInkColor))
										})
									}
								})
								meta := fmt.Sprintf("Serial: %s · Machine: %s", valueOrUnknown(msg, cert.SerialNumber), valueOrUnknown(msg, cert.MachineName))
								if !cert.Expiration.IsZero() {
									meta += " · " + msg.AccountCertExpires(cert.Expiration.Local().Format("2006-01-02"))
								}
								monoText(meta).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
							})
							if cert.SerialNumber != "" {
								uiBtn(fmt.Sprintf("revoke-cert-%d", idx), msg.AccountRevokeCertBtn()).OnClick(func() {
									cp := cert
									m.pendingRevokeCert.Set(&cp)
								})
							}
						})
					}

					if len(appIDs) > 0 {
						ui.Divider()
						ui.Column().Style(s.Width(s.Fill), s.Padding(12, 18), s.Gap(6)).Children(func() {
							ui.Text(msg.AccountAppIDsTitle()).Style(s.FontWeight(s.Bold), s.FontSize(13))
							if isFreeTeam {
								ui.Text(msg.AccountAppIDFreeDeleteHint()).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
							}
						})
						for idx, aid := range appIDs {
							aid := aid
							ui.Divider()
							ui.Row().Key(fmt.Sprintf("appid-row-%d", idx)).Style(s.Width(s.Fill), s.Padding(9, 18), s.Gap(10), s.Align(s.Center)).Children(func() {
								ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
									ui.Text(valueOrUnknown(msg, aid.Name)).Style(s.FontWeight(s.Bold), s.FontSize(12))
									sub := aid.Identifier
									if !aid.ExpirationDate.IsZero() {
										sub += " · " + msg.AccountAppIDExpires(aid.ExpirationDate.Local().Format("2006-01-02 15:04"))
									}
									monoText(sub).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
								})
								if !isFreeTeam && aid.AppIDID != "" {
									uiBtn(fmt.Sprintf("delete-appid-%d", idx), msg.AccountAppIDDeleteBtn()).
										Disabled(func() bool { return m.appIDDeleting.Get() == aid.AppIDID }).
										OnClick(func() {
											m.deletePortalAppID(aid.AppIDID)
										})
								}
							})
						}
					}
				})
			})
			return
		}

		surfaceCard("account-signin-card").Style(s.Padding(18, 20), s.Gap(12)).Children(func() {
			ui.Text(msg.AccountSignInTitle()).Style(s.FontWeight(s.Bold), s.FontSize(16))
			ui.Text(msg.AccountEmailLabel()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.TextInput(m.loginEmail).
				Placeholder(msg.AccountEmailPlaceholder()).Key("acc-email-input").
				Style(s.Width(s.Fill)).Label(msg.AccountEmailLabel())

			ui.Text(msg.AccountPasswordLabel()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.TextInput(m.loginPassword).
				Password(true).Placeholder(msg.AccountPasswordPlaceholder()).Key("acc-password-input").
				Style(s.Width(s.Fill)).Label(msg.AccountPasswordLabel())

			ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Switch(m.loginRemember, "").Key("acc-remember-switch").Style(s.Cursor(s.CursorPointer)).Label(msg.AccountRememberPassword())
				ui.Column().Style(s.Grow(1), s.Gap(1)).Children(func() {
					ui.Text(msg.AccountRememberPassword()).Style(s.FontSize(12), s.FontWeight(s.Bold))
					ui.Text(msg.AccountRememberHint()).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				})
			})

			ui.Show(func() bool { return m.loginErr.Get() != "" }, func() {
				ui.Text(func() string { return friendlyError(msg, m.loginErr.Get()) }).
					Key("acc-login-err").Role(ui.RoleStatus).
					Style(s.FontSize(12), s.TextColor(s.Hex("#EF4444")))
			})

			ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
				uiPrimaryBtn("acc-sign-in-btn", msg.AccountSignInBtn()).
					Disabled(func() bool {
						return strings.TrimSpace(m.loginEmail.Get()) == "" || m.loginPassword.Get() == ""
					}).
					OnClick(func() {
						m.startLogin(m.loginEmail.Peek(), m.loginPassword.Peek(), m.loginRemember.Peek(), false)
					})
			})
		})

		if saved := mgr.SavedAccounts(); len(saved) > 0 {
			ui.Text(msg.AccountSavedAccountsTitle()).Style(s.FontWeight(s.Bold), s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			insetGroup("account-saved-group", func() {
				for idx, em := range saved {
					em := em
					if idx > 0 {
						ui.Divider()
					}
					ui.Row().Key(fmt.Sprintf("saved-acc-%d", idx)).Style(s.Width(s.Fill), s.Padding(12, 18), s.Gap(10), s.Align(s.Center)).Children(func() {
						ui.Icon(phAccount).Style(s.Width(18), s.Height(18), s.TextColor(accentInkColor))
						monoText(em).Style(s.FontSize(13), s.Grow(1))
						uiBtn(fmt.Sprintf("saved-login-%d", idx), msg.AccountUseSavedBtn()).OnClick(func() {
							m.startLogin(em, "", false, true)
						})
						uiBtn(fmt.Sprintf("saved-forget-%d", idx), msg.AccountForgetSavedBtn()).OnClick(func() {
							_ = mgr.ForgetSavedAccount(em)
							m.bumpAccounts()
						})
					})
				}
			})
		}
	})

	// Anisette v3 configuration (independent of login state)
	presetCustom := msg.AccountAnisetteCustom()
	presetOptions := []string{anisettePresetJkcoxson, anisettePresetSideStore, presetCustom}
	insetGroup("account-anisette-group", func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(16, 18), s.Gap(10)).Children(func() {
			ui.Text(msg.AccountAnisetteTitle()).Style(s.FontWeight(s.Bold), s.FontSize(14))
			ui.Text(msg.AccountAnisetteDesc()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Select(m.anisettePreset, presetOptions).Key("acc-anisette-select")
				ui.Watch(m.anisettePreset.Get, func(preset, prev string) {
					if prev == "" || preset == prev {
						return
					}
					switch preset {
					case anisettePresetJkcoxson:
						mgr.SetAnisetteURL("https://" + anisettePresetJkcoxson)
						savedURL := mgr.AnisetteURL()
						m.anisetteInput.Set(savedURL)
						m.anisetteNotice.Set("")
						m.addLog("anisette server updated: " + savedURL)
					case anisettePresetSideStore:
						mgr.SetAnisetteURL("https://" + anisettePresetSideStore)
						savedURL := mgr.AnisetteURL()
						m.anisetteInput.Set(savedURL)
						m.anisetteNotice.Set("")
						m.addLog("anisette server updated: " + savedURL)
					}
				})
				ui.Show(func() bool { return m.anisettePreset.Get() == presetCustom }, func() {
					ui.TextInput(m.anisetteInput).
						Placeholder(msg.AccountAnisetteURLPlaceholder()).Key("acc-anisette-url").
						Style(s.Grow(1), s.MinWidth(200)).Label(msg.AccountAnisetteTitle())
					uiBtn("acc-anisette-save", msg.AccountAnisetteSaveBtn()).OnClick(func() {
						mgr.SetAnisetteURL(m.anisetteInput.Peek())
						savedURL := mgr.AnisetteURL()
						m.anisetteInput.Set(savedURL)
						m.anisetteNotice.Set("")
						m.addLog("anisette server updated: " + savedURL)
					})
				})
				uiBtn("acc-anisette-reset", msg.AccountAnisetteResetBtn()).OnClick(func() {
					_ = mgr.ResetAnisetteState(context.Background())
					m.anisetteNotice.Set(msg.AccountAnisetteResetDone())
					m.addLog("anisette provisioning state reset")
				})
			})
			ui.Show(func() bool { return m.anisetteNotice.Get() != "" }, func() {
				ui.Text(m.anisetteNotice).Style(s.FontSize(11), s.TextColor(accentInkColor))
			})
			ui.Divider()
			ui.Text(msg.AccountStoreBoundaryNote()).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		})
	})
}

func loginLoading(key, label string) {
	c := ui.Current()
	ui.Row().Key(key).Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Show(func() bool { return !c.Preferences().ReduceMotion }, func() {
			ui.Spinner().Style(s.Width(16), s.Height(16), s.TextColor(accentInkColor)).AccessHidden(true)
		})
		ui.Text(label).Role(ui.RoleStatus).Style(s.FontSize(12), s.TextColor(accentInkColor), s.Grow(1), s.MinWidth(0))
	})
}

func (m *Model) loginVerificationRow(msg locales.Messages, key, label string, kind loginVerification) {
	ui.Row().Key(key).Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Icon(phKey).Style(s.Width(16), s.Height(16), s.NoShrink(true), s.TextColor(accentInkColor))
		ui.Text(label).Role(ui.RoleStatus).Style(s.FontSize(12), s.Grow(1), s.MinWidth(0))
		uiBtn(key+"-enter-code", msg.Account2FAOpen()).Description(label).Style(s.NoShrink(true)).OnClick(func() {
			m.loginVerification.Set(kind)
		})
	})
}

func (m *Model) backgroundLoginStatus(msg locales.Messages) {
	showBg := func() bool {
		sec := m.section.Get()
		tab := m.accountTab.Get()
		onDevTab := sec == "账号" && tab == accountTabDeveloper
		onStoreTab := sec == "账号" && tab == accountTabStore
		return ((m.loginBusy.Get() || m.twoFactorAwaiting.Get() || m.developerRestoring.Get()) && !onDevTab) ||
			((m.storeLoginBusy.Get() || m.store2FAAwaiting.Get() || (m.storeRestoring.Get() && sec != "商店")) && !onStoreTab)
	}
	ui.Show(showBg, func() {
		ui.Column().Key("background-login-status").Style(
			s.Width(s.Fill), s.NoShrink(true), s.Padding(8, 16), s.Gap(6),
			s.Background(s.Palette.Surface), s.BorderColor(s.Palette.Border), s.BorderWidth(1, 0, 0, 0),
		).Children(func() {
			ui.Dynamic(func() {
				sec := m.section.Get()
				tab := m.accountTab.Get()
				onDevTab := sec == "账号" && tab == accountTabDeveloper
				onStoreTab := sec == "账号" && tab == accountTabStore
				if !onDevTab {
					if m.twoFactorAwaiting.Get() {
						m.loginVerificationRow(msg, "developer-verification", msg.Account2FATitle(), verifyDeveloper)
					} else if m.developerRestoring.Get() {
						loginLoading("developer-background-login", msg.AccountRestoringSession())
					} else if m.loginBusy.Get() {
						loginLoading("developer-background-login", msg.AccountSigningIn())
					}
				}
				if !onStoreTab {
					if m.store2FAAwaiting.Get() {
						m.loginVerificationRow(msg, "store-verification", msg.Store2FATitle(), verifyStore)
					} else if m.storeRestoring.Get() && sec != "商店" {
						loginLoading("store-background-login", msg.StoreAccountRestoringSession())
					} else if m.storeLoginBusy.Get() {
						loginLoading("store-background-login", msg.StoreAccountSigningIn())
					}
				}
			})
		})
	})
}

func (m *Model) accountReturnOverlay(msg locales.Messages, compact bool) {
	show := func() bool {
		return m.section.Get() == "账号" && m.returnTarget.Get() != nil &&
			!m.twoFactorAwaiting.Get() && !m.store2FAAwaiting.Get()
	}
	ui.Show(show, func() {
		ui.Overlay(func() {
			cardStyle := []s.Attr{
				s.Position(s.Absolute), s.Bottom(18), s.Right(20),
				s.Padding(14, 16), s.Gap(10), s.Radius(14),
				s.Background(s.Palette.Surface), s.BorderWidth(1),
				s.BorderColor(accentInkColor.Alpha(0.55)),
				s.Shadow(s.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: 0, Color: s.RGBA(15, 23, 42, 0.22)}),
			}
			if compact {
				cardStyle = append(cardStyle, s.Left(16), s.Right(16))
			} else {
				cardStyle = append(cardStyle, s.Width(360))
			}

			ui.Column().Key("account-return-overlay").Style(cardStyle...).Children(func() {
				ui.Dynamic(func() {
					ret := m.returnTarget.Get()
					if ret == nil {
						return
					}
					m.accountsTick.Get()
					devSess := m.services.Accounts.Developer()
					signedIn := devSess != nil && devSess.SignedIn()
					sourceLabel := msg.AccountReturnSourceTask()
					switch ret.sourceKey {
					case "device":
						sourceLabel = msg.AccountReturnSourceDevice()
					case "guide":
						sourceLabel = msg.AccountReturnSourceGuide()
					}

					ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Start)).Children(func() {
						if signedIn {
							ui.Icon(phCheckCircleFill).Style(s.Width(20), s.Height(20), s.TextColor(s.Hex("#10B981")))
							ui.Text(msg.AccountReturnBannerReady(devSess.Email())).Key("account-return-status").Role(ui.RoleStatus).Style(s.FontSize(12), s.FontWeight(s.Bold), s.Grow(1))
						} else {
							ui.Icon(phInfo).Style(s.Width(20), s.Height(20), s.TextColor(accentInkColor))
							ui.Text(msg.AccountReturnBannerWaiting(sourceLabel)).Key("account-return-status").Role(ui.RoleStatus).Style(s.FontSize(12), s.Grow(1))
						}
					})
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End)).Children(func() {
						uiBtn("account-return-dismiss", msg.AccountDismissBtn()).OnClick(func() {
							m.returnTarget.Set(nil)
						})
						var retBtn ui.Element
						if signedIn {
							retBtn = uiPrimaryBtn("account-return-back", msg.AccountReturnBtn())
						} else {
							retBtn = uiBtn("account-return-back", msg.AccountReturnBtn())
						}
						retBtn.OnClick(func() {
							target := m.returnTarget.Peek()
							m.returnTarget.Set(nil)
							if target != nil {
								if target.section == "文件" || target.section == "差异" || target.section == "交接" || target.section == "维护" {
									m.goTaskSection(target.section, target.taskStage)
								} else if target.section != "" {
									m.section.Set(target.section)
								}
							}
						})
					})
				})
			})
		})
	})
}

func (m *Model) revokeCertConfirmModal(msg locales.Messages) {
	ui.DialogFor(m.pendingRevokeCert, func(cert *devportal.DevelopmentCertificate, panel ui.Element) {
		panel.Key("revoke-cert-confirm-modal").Style(s.Width(420), s.Gap(12))
		devSess := m.services.Accounts.Developer()
		hasLocal := devSess != nil && devSess.SignedIn() && devportal.HasLocalRSAKeyForCert(devSess.Email(), *cert, m.services.Accounts.Storage())

		ui.Text(msg.AccountRevokeConfirmTitle()).Style(s.FontWeight(s.Bold), s.FontSize(16))
		ui.Text(msg.AccountRevokeConfirmDesc(cert.SerialNumber, valueOrUnknown(msg, cert.MachineName))).Style(s.FontSize(12))
		if hasLocal {
			ui.Row().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(8), s.Radius(8), s.Background(s.Palette.SurfaceHover), s.BorderWidth(1), s.BorderColor(s.Hex("#F59E0B")), s.Align(s.Start)).Children(func() {
				ui.Icon(phWarningFill).Style(s.Width(16), s.Height(16), s.TextColor(s.Hex("#F59E0B")))
				ui.Text(msg.AccountRevokeConfirmLocalKeyWarn()).Style(s.FontSize(11), s.Grow(1))
			})
		}
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End)).Children(func() {
			uiBtn("revoke-confirm-cancel", msg.LibraryCancel()).OnClick(func() {
				m.pendingRevokeCert.Set(nil)
			})
			uiPrimaryBtn("revoke-confirm-ok", msg.AccountRevokeConfirmBtn()).OnClick(func() {
				serial := cert.SerialNumber
				m.pendingRevokeCert.Set(nil)
				m.revokePortalCert(serial)
			})
		})
	})
}

func (m *Model) accountModals(msg locales.Messages) {
	showDev2FA := func() bool {
		return m.loginVerification.Get() == verifyDeveloper && m.twoFactorPrompt.Get() != nil && m.twoFactorAwaiting.Get()
	}
	ui.Show(showDev2FA, func() {
		tfa := m.twoFactorPrompt.Peek()
		if tfa == nil {
			return
		}
		open := ui.NewSignal(true)
		ui.Watch(open.Get, func(isOpen, _ bool) {
			if !isOpen {
				m.submit2FAResponse(appleauth.TwoFactorResponse{Action: appleauth.ActionAbort})
			}
		})
		ui.Dialog(open, func(panel ui.Element) {
			panel.Key("two-factor-modal").Style(s.Width(360), s.Gap(12))
			ui.Text(msg.Account2FATitle()).Style(s.FontWeight(s.Bold), s.FontSize(16))
			if tfa.SMS && tfa.SelectedNumberID != nil {
				digits := "****"
				for _, n := range tfa.Numbers {
					if n.ID == *tfa.SelectedNumberID {
						digits = n.LastTwoDigits
					}
				}
				ui.Text(msg.Account2FASMSDesc(digits)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			} else {
				ui.Text(msg.Account2FADesc()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			}
			if tfa.LastError != "" {
				ui.Text(friendlyError(msg, tfa.LastError)).Style(s.FontSize(11), s.TextColor(s.Hex("#EF4444")))
			}
			ui.TextInput(m.twoFactorCode).
				Placeholder(msg.Account2FACodePlaceholder()).Key("tfa-code-input").
				Style(s.Width(s.Fill)).AutoFocus().Label(msg.Account2FATitle())
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End)).Children(func() {
				uiBtn("tfa-cancel", msg.LibraryCancel()).OnClick(func() {
					m.submit2FAResponse(appleauth.TwoFactorResponse{Action: appleauth.ActionAbort})
				})
				uiBtn("tfa-resend", msg.Account2FAResend()).OnClick(func() {
					m.submit2FAResponse(appleauth.TwoFactorResponse{Action: appleauth.ActionResendCode})
				})
				uiPrimaryBtn("tfa-submit", msg.Account2FASubmit()).
					Disabled(func() bool { return len(strings.TrimSpace(m.twoFactorCode.Get())) == 0 }).
					OnClick(func() {
						m.submit2FAResponse(appleauth.TwoFactorResponse{
							Action: appleauth.ActionSubmitCode,
							Code:   strings.TrimSpace(m.twoFactorCode.Peek()),
						})
					})
			})
			if len(tfa.Numbers) > 0 {
				ui.Divider()
				for idx, num := range tfa.Numbers {
					num := num
					uiBtn(fmt.Sprintf("tfa-sms-%d", idx), msg.Account2FASendSMS(num.NumberWithDialCode)).OnClick(func() {
						m.submit2FAResponse(appleauth.TwoFactorResponse{
							Action:   appleauth.ActionSendSMS,
							NumberID: num.ID,
						})
					})
				}
			}
		})
	})

	showMaxCerts := func() bool {
		return len(m.maxCertsList.Get()) > 0 && m.maxCertsAwaiting.Get()
	}
	ui.Show(showMaxCerts, func() {
		maxCerts := m.maxCertsList.Peek()
		if len(maxCerts) == 0 {
			return
		}
		open := ui.NewSignal(true)
		ui.Watch(open.Get, func(isOpen, _ bool) {
			if !isOpen {
				m.submitMaxCertsResponse(nil)
			}
		})
		ui.Dialog(open, func(panel ui.Element) {
			panel.Key("max-certs-modal").Style(s.Width(420), s.Gap(12))
			ui.Text(msg.AccountMaxCertsTitle()).Style(s.FontWeight(s.Bold), s.FontSize(16))
			ui.Text(msg.AccountMaxCertsDesc()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			selMap := m.maxCertsSelected.Peek()
			for idx, cert := range maxCerts {
				cert := cert
				serial := cert.SerialNumber
				checked := ui.NewSignal(selMap[serial])
				ui.Watch(checked.Get, func(on, prev bool) {
					if on == prev {
						return
					}
					cur := m.maxCertsSelected.Peek()
					if cur[serial] == on {
						return
					}
					next := make(map[string]bool, len(cur)+1)
					for k, v := range cur {
						next[k] = v
					}
					if on {
						next[serial] = true
					} else {
						delete(next, serial)
					}
					m.maxCertsSelected.Set(next)
				})
				label := fmt.Sprintf("%s (%s)", valueOrUnknown(msg, cert.MachineName), serial)
				ui.Row().Key(fmt.Sprintf("max-cert-row-%d", idx)).Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Checkbox(checked, label).Key("mc-chk-" + serial).Style(s.Cursor(s.CursorPointer))
				})
			}
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End)).Children(func() {
				uiBtn("max-certs-cancel", msg.LibraryCancel()).OnClick(func() {
					m.submitMaxCertsResponse(nil)
				})
				uiPrimaryBtn("max-certs-confirm", msg.AccountMaxCertsRevokeContinue()).OnClick(func() {
					var serials []string
					for serial, on := range m.maxCertsSelected.Peek() {
						if on {
							serials = append(serials, serial)
						}
					}
					m.submitMaxCertsResponse(serials)
				})
			})
		})
	})

	showStore2FA := func() bool {
		return m.loginVerification.Get() == verifyStore && m.store2FAEmail.Get() != "" && m.store2FAAwaiting.Get()
	}
	ui.Show(showStore2FA, func() {
		store2FAEmail := m.store2FAEmail.Peek()
		if store2FAEmail == "" {
			return
		}
		open := ui.NewSignal(true)
		ui.Watch(open.Get, func(isOpen, _ bool) {
			if !isOpen {
				m.submitStore2FACode("")
			}
		})
		ui.Dialog(open, func(panel ui.Element) {
			panel.Key("store-two-factor-modal").Style(s.Width(360), s.Gap(12))
			ui.Text(msg.Store2FATitle()).Style(s.FontWeight(s.Bold), s.FontSize(16))
			ui.Text(msg.Store2FADesc(store2FAEmail)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.TextInput(m.store2FACode).
				Placeholder(msg.Account2FACodePlaceholder()).Key("store-tfa-code-input").
				Style(s.Width(s.Fill)).AutoFocus().Label(msg.Store2FATitle())
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End)).Children(func() {
				uiBtn("store-tfa-cancel", msg.LibraryCancel()).OnClick(func() {
					m.submitStore2FACode("")
				})
				uiPrimaryBtn("store-tfa-submit", msg.Account2FASubmit()).
					Disabled(func() bool { return strings.TrimSpace(m.store2FACode.Get()) == "" }).
					OnClick(func() {
						m.submitStore2FACode(strings.TrimSpace(m.store2FACode.Peek()))
					})
			})
		})
	})

	ui.Dialog(m.reauthOpen, func(panel ui.Element) {
		panel.Key("account-reauth-modal").Style(s.Width(380), s.Gap(12))
		devSess := m.services.Accounts.Developer()
		if devSess == nil || !devSess.SignedIn() {
			return
		}
		email := devSess.Email()
		ui.Text(msg.AccountReauthTitle()).Style(s.FontWeight(s.Bold), s.FontSize(16))
		ui.Text(msg.AccountReauthDesc(email)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.TextInput(m.reauthPassword).
			Password(true).Placeholder(msg.AccountPasswordPlaceholder()).Key("reauth-password-input").
			Style(s.Width(s.Fill)).AutoFocus().Label(msg.AccountPasswordLabel())
		hasSaved := false
		for _, saved := range m.services.Accounts.SavedAccounts() {
			if strings.EqualFold(saved, email) {
				hasSaved = true
				break
			}
		}
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End)).Children(func() {
			if hasSaved {
				uiBtn("reauth-use-saved", msg.AccountUseSavedBtn()).OnClick(func() {
					m.reauthOpen.Set(false)
					m.reauthPassword.Set("")
					m.startLogin(email, "", false, true)
				})
			}
			uiBtn("reauth-cancel", msg.LibraryCancel()).OnClick(func() {
				m.reauthOpen.Set(false)
				m.reauthPassword.Set("")
			})
			uiPrimaryBtn("reauth-submit", msg.AccountReauthSubmitBtn()).
				Disabled(func() bool { return m.reauthPassword.Get() == "" }).
				OnClick(func() {
					pwd := m.reauthPassword.Peek()
					m.reauthOpen.Set(false)
					m.reauthPassword.Set("")
					m.startLogin(email, pwd, false, false)
				})
		})
	})
}

func (m *Model) submit2FAResponse(resp appleauth.TwoFactorResponse) {
	m.mu.Lock()
	ch := m.twoFactorRespCh
	m.twoFactorRespCh = nil
	m.mu.Unlock()
	m.onUI(func() {
		m.twoFactorPrompt.Set(nil)
		m.twoFactorAwaiting.Set(false)
		m.twoFactorCode.Set("")
		if m.loginVerification.Peek() == verifyDeveloper {
			m.loginVerification.Set(0)
		}
	})
	if ch != nil {
		select {
		case ch <- resp:
		default:
		}
	}
}

func (m *Model) submitMaxCertsResponse(serials []string) {
	m.mu.Lock()
	ch := m.maxCertsRespCh
	m.maxCertsRespCh = nil
	m.mu.Unlock()
	m.onUI(func() {
		m.maxCertsList.Set(nil)
		m.maxCertsAwaiting.Set(false)
		m.maxCertsSelected.Set(map[string]bool{})
	})
	if ch != nil {
		select {
		case ch <- serials:
		default:
		}
	}
}

func (m *Model) prompt2FA(ctx context.Context, prompt appleauth.TwoFactorPrompt) (appleauth.TwoFactorResponse, error) {
	ch := make(chan appleauth.TwoFactorResponse, 1)
	m.mu.Lock()
	p := prompt
	m.twoFactorRespCh = ch
	m.mu.Unlock()
	m.onUI(func() {
		m.twoFactorPrompt.Set(&p)
		m.twoFactorAwaiting.Set(true)
		m.twoFactorCode.Set("")
	})
	select {
	case resp := <-ch:
		return resp, nil
	case <-ctx.Done():
		m.submit2FAResponse(appleauth.TwoFactorResponse{Action: appleauth.ActionAbort})
		return appleauth.TwoFactorResponse{Action: appleauth.ActionAbort}, ctx.Err()
	}
}

func (m *Model) promptMaxCerts(certs []devportal.DevelopmentCertificate) ([]string, error) {
	ch := make(chan []string, 1)
	copied := append([]devportal.DevelopmentCertificate(nil), certs...)
	m.mu.Lock()
	m.maxCertsRespCh = ch
	m.mu.Unlock()
	m.onUI(func() {
		m.maxCertsList.Set(copied)
		m.maxCertsAwaiting.Set(true)
		m.maxCertsSelected.Set(map[string]bool{})
	})
	serials := <-ch
	return serials, nil
}

func (m *Model) startLogin(email, password string, remember, useSaved bool) {
	if m.loginBusy.Peek() || m.developerRestoring.Peek() {
		return
	}
	m.loginBusy.Set(true)
	m.loginErr.Set("")

	go func() {
		ctx := context.Background()
		var err error
		if useSaved {
			err = m.services.Accounts.SignInSavedDeveloper(ctx, email, m.prompt2FA)
		} else {
			err = m.services.Accounts.SignInDeveloper(ctx, email, password, remember, m.prompt2FA)
		}
		m.onUI(func() {
			m.loginBusy.Set(false)
			if err != nil {
				m.loginErr.Set(err.Error())
			} else {
				m.loginErr.Set("")
				m.loginPassword.Set("")
			}
			m.bumpAccounts()
			if err == nil {
				m.loadPortalCertsAndQuota()
			}
		})
		if err != nil {
			m.addLog("developer sign-in failed: " + err.Error())
		} else {
			m.addLog("developer signed in: " + email)
		}
	}()
}

func (m *Model) loadPortalCertsAndQuota() {
	if m.certsLoading.Peek() {
		return
	}
	m.certsLoading.Set(true)
	m.portalCertErr.Set("")

	go func() {
		ctx := context.Background()
		portal, err := m.services.Accounts.DeveloperPortal()
		var certs []devportal.DevelopmentCertificate
		var ids devportal.ListAppIDsResult
		if err == nil {
			if team, ok := m.services.Accounts.Developer().ActiveTeam(); ok {
				certs, err = portal.ListAllDevelopmentCerts(ctx, team.TeamID, true)
				if err == nil {
					ids, err = portal.ListAppIDs(ctx, team.TeamID)
				}
			}
		}
		m.onUI(func() {
			m.certsLoading.Set(false)
			if err != nil {
				m.portalCertErr.Set(err.Error())
			} else {
				m.portalCerts.Set(certs)
				m.portalCertsLoaded.Set(true)
				m.portalQuotaKnown.Set(ids.HasAvailable)
				m.portalAppIDsAvail.Set(ids.AvailableQuantity)
				m.portalAppIDsMax.Set(ids.MaxQuantity)
				m.portalAppIDs.Set(ids.AppIDs)
			}
		})
	}()
}

func (m *Model) deletePortalAppID(appIDID string) {
	m.appIDDeleting.Set(appIDID)
	m.portalCertErr.Set("")
	go func() {
		ctx := context.Background()
		portal, err := m.services.Accounts.DeveloperPortal()
		if err == nil {
			if team, ok := m.services.Accounts.Developer().ActiveTeam(); ok {
				err = portal.DeleteAppID(ctx, team.TeamID, appIDID)
			}
		}
		m.onUI(func() {
			m.appIDDeleting.Set("")
			if err != nil {
				m.portalCertErr.Set(err.Error())
			} else {
				m.loadPortalCertsAndQuota()
			}
		})
		if err == nil {
			m.addLog("deleted app ID: " + appIDID)
		}
	}()
}

func (m *Model) revokePortalCert(serial string) {
	go func() {
		ctx := context.Background()
		portal, err := m.services.Accounts.DeveloperPortal()
		if err == nil {
			if team, ok := m.services.Accounts.Developer().ActiveTeam(); ok {
				err = portal.RevokeDevelopmentCert(ctx, team.TeamID, serial)
			}
		}
		if err != nil {
			m.onUI(func() {
				m.portalCertErr.Set(err.Error())
			})
		} else {
			m.addLog("revoked dev certificate: " + serial)
			m.onUI(func() {
				m.loadPortalCertsAndQuota()
			})
		}
	}()
}

func (m *Model) renderStoreAccountTab(msg locales.Messages) {
	mgr := m.services.Accounts

	isPending := func() bool {
		return m.storeLoginBusy.Get() || m.store2FAAwaiting.Get() || m.storeRestoring.Get()
	}

	ui.Show(isPending, func() {
		ui.Dynamic(func() {
			awaiting := m.store2FAAwaiting.Get()
			restoring := m.storeRestoring.Get()
			surfaceCard("store-signin-card").Style(s.Padding(18, 20), s.Gap(12)).Children(func() {
				ui.Text(msg.StoreAccountSignInTitle()).Style(s.FontWeight(s.Bold), s.FontSize(16))
				if awaiting {
					m.loginVerificationRow(msg, "store-verification", msg.Store2FATitle(), verifyStore)
				} else if restoring {
					loginLoading("store-signin-status", msg.StoreAccountRestoringSession())
				} else {
					loginLoading("store-signin-status", msg.StoreAccountSigningIn())
				}
			})
		})
	}, func() {
		ui.Dynamic(func() {
			m.accountsTick.Get()
			storeSess := mgr.Store()
			savedStore := mgr.SavedStoreAccounts()

			if storeSess != nil && storeSess.SignedIn() {
				insetGroup("store-account-signedin", func() {
					ui.Row().Style(s.Width(s.Fill), s.Padding(16, 18), s.Gap(14), s.Align(s.Center)).Children(func() {
						ui.Row().Style(s.Width(40), s.Height(40), s.Radius(20), s.Background(s.Palette.Selection), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							ui.Icon(phAccountFill).Style(s.Width(24), s.Height(24), s.TextColor(accentInkColor))
						})
						ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
							ui.Text(msg.StoreAccountSignedIn(storeSess.Email())).Key("store-status-title").Role(ui.RoleStatus).Style(s.FontWeight(s.Bold), s.FontSize(15))
							country := storeSess.CountryCode()
							if country == "" {
								country = "—"
							}
							monoText(msg.StoreAccountRegion(country, storeSess.StoreFront())).Style(s.FontSize(11), s.TextColor(accentInkColor))
						})
						uiBtn("store-account-signout", msg.StoreAccountSignOutBtn()).OnClick(func() {
							mgr.SignOutStore()
							m.bumpAccounts()
							m.addLog("store account signed out")
						})
					})
				})
			}

			if len(savedStore) > 0 {
				ui.Text(msg.StoreAccountSavedTitle()).Style(s.FontWeight(s.Bold), s.FontSize(13), s.TextColor(s.Palette.TextMuted))
				insetGroup("store-saved-accounts", func() {
					for idx, item := range savedStore {
						item := item
						if idx > 0 {
							ui.Divider()
						}
						isActive := storeSess != nil && storeSess.SignedIn() && strings.EqualFold(storeSess.Email(), item.Email)
						ui.Row().Key(fmt.Sprintf("store-saved-%d", idx)).Style(s.Width(s.Fill), s.Padding(10, 18), s.Gap(10), s.Align(s.Center)).Children(func() {
							ui.Icon(phAccount).Style(s.Width(18), s.Height(18), s.TextColor(accentInkColor))
							ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
								monoText(item.Email).Style(s.FontSize(12), s.FontWeight(s.Bold))
								cc := item.CountryCode
								if cc == "" {
									cc = item.StoreFront
								}
								monoText(msg.StoreAccountRegion(cc, item.StoreFront)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
							})
							if isActive {
								ui.Row().Style(s.Padding(2, 8), s.Radius(6), s.Background(s.Palette.Selection)).Children(func() {
									ui.Text(msg.StoreAccountActiveBadge()).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(accentInkColor))
								})
							} else {
								uiBtn(fmt.Sprintf("store-switch-%d", idx), msg.StoreAccountSwitchBtn()).OnClick(func() {
									_ = mgr.SwitchStoreAccount(item.Email)
									m.bumpAccounts()
								})
							}
							uiBtn(fmt.Sprintf("store-forget-%d", idx), msg.StoreAccountForgetBtn()).OnClick(func() {
								_ = mgr.ForgetStoreAccount(item.Email)
								m.bumpAccounts()
							})
						})
					}
				})
			}
		})

		surfaceCard("store-signin-card").Style(s.Padding(18, 20), s.Gap(12)).Children(func() {
			ui.Text(msg.StoreAccountSignInTitle()).Style(s.FontWeight(s.Bold), s.FontSize(16))
			ui.Text(msg.AccountEmailLabel()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.TextInput(m.storeLoginEmail).
				Placeholder(msg.AccountEmailPlaceholder()).Key("store-email-input").
				Style(s.Width(s.Fill)).Label(msg.AccountEmailLabel())
			ui.Text(msg.AccountPasswordLabel()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.TextInput(m.storeLoginPass).
				Password(true).Placeholder(msg.AccountPasswordPlaceholder()).Key("store-password-input").
				Style(s.Width(s.Fill)).Label(msg.AccountPasswordLabel())
			ui.Show(func() bool { return m.storeLoginErr.Get() != "" }, func() {
				ui.Text(func() string { return friendlyError(msg, m.storeLoginErr.Get()) }).
					Key("store-login-err").Role(ui.RoleStatus).
					Style(s.FontSize(12), s.TextColor(s.Hex("#EF4444")))
			})

			ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
				uiPrimaryBtn("store-signin-btn", msg.StoreAccountSignInBtn()).
					Disabled(func() bool {
						return strings.TrimSpace(m.storeLoginEmail.Get()) == "" || m.storeLoginPass.Get() == ""
					}).
					OnClick(func() {
						m.startStoreLogin(m.storeLoginEmail.Peek(), m.storeLoginPass.Peek())
					})
			})
		})
	})
}

func (m *Model) submitStore2FACode(code string) {
	m.mu.Lock()
	ch := m.store2FARespCh
	m.store2FARespCh = nil
	m.mu.Unlock()
	m.onUI(func() {
		m.store2FAEmail.Set("")
		m.store2FAAwaiting.Set(false)
		m.store2FACode.Set("")
		if m.loginVerification.Peek() == verifyStore {
			m.loginVerification.Set(0)
		}
	})
	if ch != nil {
		select {
		case ch <- code:
		default:
		}
	}
}

func (m *Model) promptStore2FA(ctx context.Context, email string) (string, error) {
	ch := make(chan string, 1)
	m.mu.Lock()
	m.store2FARespCh = ch
	m.mu.Unlock()
	m.onUI(func() {
		m.store2FAEmail.Set(email)
		m.store2FAAwaiting.Set(true)
		m.store2FACode.Set("")
	})
	select {
	case code := <-ch:
		if strings.TrimSpace(code) == "" {
			return "", context.Canceled
		}
		return code, nil
	case <-ctx.Done():
		m.submitStore2FACode("")
		return "", ctx.Err()
	}
}

func (m *Model) startStoreLogin(email, password string) {
	if m.storeLoginBusy.Peek() || m.storeRestoring.Peek() {
		return
	}
	m.storeLoginBusy.Set(true)
	m.storeLoginErr.Set("")

	go func() {
		err := m.services.Accounts.SignInStore(context.Background(), email, password, m.promptStore2FA)
		m.onUI(func() {
			m.storeLoginBusy.Set(false)
			if err != nil {
				m.storeLoginErr.Set(err.Error())
			} else {
				m.storeLoginErr.Set("")
				m.storeLoginPass.Set("")
			}
			m.bumpAccounts()
		})
		if err != nil {
			m.addLog("store sign-in failed: " + err.Error())
		} else {
			m.addLog("store signed in: " + email)
		}
	}()
}
