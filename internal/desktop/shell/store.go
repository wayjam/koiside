package shell

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"koiside/locales"
	"koiside/pkg/appstore"
	"koiside/pkg/device"
	"koiside/pkg/installer"
)

var storeRegionPresets = []string{"US", "CN", "JP", "HK", "TW", "GB", "SG"}

func (m *Model) storeView(msg locales.Messages, compact bool) {
	c := ui.Current()
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		ui.Text(msg.StoreTitle()).Style(s.FontSize(26), s.FontWeight(s.Bold))
		ui.Text(msg.StoreSubtitle()).Style(s.TextColor(s.Palette.TextMuted))
	})

	mgr := m.services.Accounts

	restoring := func() bool { return m.storeRestoring.Get() }
	searching := func() bool { return m.storeSearching.Get() }
	signedIn := func() bool {
		_ = m.accountsTick.Get()
		sess := mgr.Store()
		return sess != nil && sess.SignedIn()
	}
	activeCountry := func() string {
		if cc := m.storeCountry.Get(); cc != "" {
			return cc
		}
		_ = m.accountsTick.Get()
		if !m.storeRestoring.Get() {
			if sess := mgr.Store(); sess != nil {
				if cc := sess.CountryCode(); cc != "" {
					return cc
				}
			}
		}
		return "US"
	}

	// Compact Store account status bar
	insetGroup("store-account-banner", func() {
		ui.Show(restoring, func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(10, 14)).Children(func() {
				loginLoading("store-restoring-session", msg.StoreAccountRestoringSession())
			})
		}, func() {
			ui.Row().Style(s.Width(s.Fill), s.Padding(10, 14), s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Icon(phAccount).Style(s.Width(18), s.Height(18), s.TextColor(accentInkColor))
				ui.Show(signedIn, func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
						ui.Text(func() string {
							_ = m.accountsTick.Get()
							if sess := mgr.Store(); sess != nil {
								return msg.StoreAccountSignedIn(sess.Email())
							}
							return ""
						}).Key("store-active-email").Style(s.FontWeight(s.Bold), s.FontSize(12), s.SingleLine(true))
						monoText(func() string {
							_ = m.accountsTick.Get()
							sess := mgr.Store()
							if sess == nil {
								return ""
							}
							country := sess.CountryCode()
							if country == "" {
								country = "—"
							}
							return msg.StoreAccountRegion(country, sess.StoreFront())
						}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					})
					uiBtn("store-switch-account-link", msg.StoreAccountSwitchBtn()).OnClick(func() {
						m.accountTab.Set(accountTabStore)
						m.section.Set("账号")
					})
				}, func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
						ui.Text(msg.StoreAccountNeedTitle()).Style(s.FontWeight(s.Bold), s.FontSize(12), s.SingleLine(true))
						ui.Text(msg.StoreAccountNeedDesc()).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					})
					uiBtn("store-goto-account", msg.StoreAccountOpenBtn()).OnClick(func() {
						m.accountTab.Set(accountTabStore)
						m.section.Set("账号")
					})
				})
			})
		})
	})

	// Region selector + search bar (hidden when drilled into compact detail view)
	ui.Show(func() bool { return !(compact && m.storeNarrowDetail.Get()) }, func() {
		surfaceCard("store-search-card").Style(s.Padding(12, 14), s.Gap(8)).Children(func() {
			doSearch := func() {
				if !m.storeSearching.Peek() && strings.TrimSpace(m.storeQuery.Peek()) != "" {
					cc := m.storeCountry.Peek()
					if cc == "" {
						if sess := mgr.Store(); sess != nil {
							cc = sess.CountryCode()
						}
						if cc == "" {
							cc = "US"
						}
					}
					m.searchAppStore(cc)
				}
			}
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.TextInput(m.storeQuery).
					Placeholder(msg.StoreSearchPlaceholder()).
					OnSubmit(doSearch).
					Key("store-search-input").
					Style(s.Grow(1)).
					Label(msg.StoreSearchBtn())

				uiPrimaryBtn("store-search-btn", msg.StoreSearchBtn()).
					Disabled(func() bool { return searching() || strings.TrimSpace(m.storeQuery.Get()) == "" }).
					OnClick(doSearch)
			})

			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ui.Text(msg.StoreCountryLabel()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				for _, cc := range storeRegionPresets {
					cc := cc
					selected := func() bool { return strings.EqualFold(activeCountry(), cc) }
					btn := ui.ButtonBase().Key("store-cc-"+cc).Style(
						s.Padding(3, 9),
						s.Radius(6),
						s.Cursor(s.CursorPointer),
						s.BorderWidth(1),
						s.Dynamic(func() s.Attr {
							if selected() {
								return s.Of(s.Background(s.Palette.Selection), s.BorderColor(accentInkColor.Alpha(0.55)))
							}
							return s.Of(
								s.Background(s.Palette.Background),
								s.BorderColor(s.Palette.Border),
								s.Hover(s.Background(s.Palette.SurfaceHover)),
							)
						}),
						pressPoseAttr(0.96),
					).Label(cc)
					btn.Children(func() {
						ui.Text(cc).Style(
							s.FontSize(11),
							s.When(selected, s.FontWeight(s.Bold), s.TextColor(accentInkColor)),
						)
					})
					btn.OnClick(func() {
						m.storeCountry.Set(cc)
					})
				}
			})
		})
	})

	ui.Show(searching, func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(14, 16), s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Spinner().Label(msg.StoreSearching())
			ui.Text(msg.StoreSearching()).Style(s.FontSize(13), s.TextColor(accentInkColor))
		})
	}, func() {
		ui.Show(func() bool { return m.storeSearchErr.Get() != "" }, func() {
			ui.Text(func() string { return friendlyError(msg, m.storeSearchErr.Get()) }).Style(s.FontSize(12), s.TextColor(s.Hex("#EF4444")))
		})

		ui.Dynamic(func() {
			results := m.storeResults.Get()
			if len(results) == 0 {
				if m.storeSearchErr.Get() == "" {
					surfaceCard("store-empty-card").Style(s.Padding(24, 22), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Image(phMagnifyingGlassDuotone).Style(s.Width(42), s.Height(42), s.TextColor(s.Palette.TextMuted))
						ui.Text(msg.StoreSearchEmpty()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					})
				}
				return
			}

			selectedIdxFn := func() int {
				idx := m.storeSelected.Get()
				if idx < 0 || idx >= len(results) {
					idx = 0
				}
				return idx
			}

			if compact {
				ui.Show(m.storeNarrowDetail, func() {
					ui.DynamicOn(selectedIdxFn, func(idx int) {
						m.storeDetailCard(msg, results[idx], signedIn, true)
					})
				}, func() {
					m.storeResultsList(results, true, nil)
				})
				return
			}

			winSize := c.Size()
			listWidth := func() s.Length {
				w := winSize.Get().Width
				if w > 0 && w < mediumWidth {
					return s.Px(224)
				}
				return s.Px(264)
			}
			listMaxH := func() s.Length {
				h := winSize.Get().Height
				if h <= 0 {
					return s.Px(360)
				}
				avail := h - 270
				if avail < 220 {
					avail = 220
				} else if avail > 540 {
					avail = 540
				}
				return s.Px(avail)
			}

			ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Start)).Children(func() {
				ui.Column().Style(s.Width(listWidth), s.NoShrink(true)).Children(func() {
					m.storeResultsList(results, false, listMaxH)
				})
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.DynamicOn(selectedIdxFn, func(idx int) {
						m.storeDetailCard(msg, results[idx], signedIn, false)
					})
				})
			})
		})
	})
}

func storeCardMatchID(sw appstore.Software) string {
	if sw.ID != 0 {
		return fmt.Sprintf("%d", sw.ID)
	}
	if sw.BundleID != "" {
		return sw.BundleID
	}
	return sw.Name
}

func (m *Model) storeResultsList(results []appstore.Software, compact bool, maxHeight func() s.Length) {
	insetGroup("store-results-group", func() {
		renderRows := func() {
			seenIDs := map[string]bool{}
			for i, sw := range results {
				i, sw := i, sw
				if i > 0 {
					ui.Divider()
				}
				selected := func() bool {
					idx := m.storeSelected.Get()
					if idx < 0 || idx >= len(results) {
						idx = 0
					}
					return i == idx
				}
				matchID := storeCardMatchID(sw)
				canMatch := compact && matchID != "" && !seenIDs[matchID]
				if canMatch {
					seenIDs[matchID] = true
				}
				row := ui.ButtonBase().Key(fmt.Sprintf("store-res-%d", i)).Style(
					s.Width(s.Fill),
					s.Padding(10, 12),
					s.Cursor(s.CursorPointer),
					s.Dynamic(func() s.Attr {
						if selected() {
							return s.Background(s.Palette.Selection)
						}
						return s.Of(s.Background(s.Palette.Surface), s.Hover(s.Background(s.Palette.SurfaceHover)))
					}),
					pressPoseAttr(0.992),
				).Label(sw.Name)
				if canMatch {
					row.Style(s.Radius(12), ui.Animate(sharedCardTransition("store", matchID)))
				}
				row.Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
								ui.Text(sw.Name).Style(
									s.FontWeight(s.Bold),
									s.FontSize(13),
									s.SingleLine(true),
									s.Grow(1),
									s.When(selected, s.TextColor(accentInkColor)),
								)
								if sw.FormattedPrice != "" {
									ui.Row().Style(s.NoShrink(true), s.Padding(1, 6), s.Radius(5), s.Background(s.Palette.Background)).Children(func() {
										ui.Text(sw.FormattedPrice).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
									})
								}
							})
							meta := "v" + sw.Version
							if sw.FileSizeBytes > 0 {
								meta += " · " + formatBytes(sw.FileSizeBytes)
							}
							if sw.BundleID != "" {
								meta += " · " + sw.BundleID
							}
							monoText(meta).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
						})
						ui.Show(selected, func() {
							ui.Icon(phCaretRight).Style(s.Width(13), s.Height(13), s.TextColor(accentInkColor))
						})
					})
				})
				row.OnClick(func() {
					m.storeSelected.Set(i)
					m.storeVersions.Set(nil)
					m.storeSelectedVer.Set("")
					m.storeVersionsErr.Set("")
					m.storeDownloadErr.Set("")
					m.storeDownloadMsg.Set("")
					if compact {
						m.storeNarrowDetail.Set(true)
					}
				})
			}
		}

		if maxHeight != nil {
			ui.ScrollView().Key("store-results-scroll").Style(s.Width(s.Fill), s.MaxHeight(maxHeight)).Children(renderRows)
		} else {
			renderRows()
		}
	})
}

func (m *Model) storeDetailCard(msg locales.Messages, sw appstore.Software, signedIn func() bool, compact bool) {
	card := surfaceCard("store-detail-card").Style(s.Padding(18, 20), s.Gap(14))
	if compact {
		if matchID := storeCardMatchID(sw); matchID != "" {
			card.Style(ui.Animate(sharedCardTransition("store", matchID)))
		}
	}
	card.Children(func() {
		// App identity header
		ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(sw.Name).Style(s.FontSize(18), s.FontWeight(s.Bold), s.Grow(1))
				if sw.FormattedPrice != "" {
					ui.Row().Style(s.NoShrink(true), s.Padding(2, 8), s.Radius(6), s.Background(s.Palette.Selection)).Children(func() {
						ui.Text(sw.FormattedPrice).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(accentInkColor), s.SingleLine(true))
					})
				}
			})
			if sw.ArtistName != "" {
				ui.Text(sw.ArtistName).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			}
			monoText(sw.BundleID).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		})

		// Compact metadata facts strip (borderless pills to avoid nested-card clutter)
		var facts []string
		if sw.Version != "" {
			facts = append(facts, "v"+sw.Version)
		}
		if sw.FileSizeBytes > 0 {
			facts = append(facts, formatBytes(sw.FileSizeBytes))
		}
		if sw.MinimumOSVersion != "" {
			facts = append(facts, "iOS "+sw.MinimumOSVersion+"+")
		}
		if sw.PrimaryGenreName != "" {
			facts = append(facts, sw.PrimaryGenreName)
		}
		if len(facts) > 0 {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
				for idx, fact := range facts {
					ui.Row().Key(fmt.Sprintf("store-fact-%d", idx)).Style(s.Padding(3, 8), s.Radius(6), s.Background(s.Palette.Background)).Children(func() {
						monoText(fact).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					})
				}
			})
		}
		ui.Divider()

		// Actions row
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8), s.Align(s.Center)).Children(func() {
			instDis := func() bool { return m.storeDownloadBusy.Get() || !signedIn() || !m.hasConnectedDevice() }
			instTip := func() string {
				if !m.hasConnectedDevice() {
					return msg.ToolInstallNeedDevice()
				}
				if !signedIn() {
					return msg.ToolInstallNeedLogin()
				}
				return ""
			}
			uiPrimaryBtnWithTip("store-download-install", msg.StoreDownloadInstallBtn(), instDis, instTip).OnClick(func() {
				m.downloadStoreIPA(sw, m.storeSelectedVer.Peek(), true)
			})

			dlDis := func() bool { return m.storeDownloadBusy.Get() || !signedIn() }
			dlTip := func() string {
				if !signedIn() {
					return msg.ToolInstallNeedLogin()
				}
				return ""
			}
			uiBtnWithTip("store-download-only", msg.StoreDownloadBtn(), dlDis, dlTip).OnClick(func() {
				m.downloadStoreIPA(sw, m.storeSelectedVer.Peek(), false)
			})

			verDis := func() bool { return m.storeVersionsBusy.Get() || !signedIn() }
			uiBtnWithTip("store-fetch-versions", msg.StoreVersionsBtn(), verDis, dlTip).OnClick(func() {
				m.fetchStoreVersions(sw)
			})
		})

		ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
			ui.Checkbox(m.storeBlockUpdates, msg.StoreBlockUpdates()).Key("store-block-updates").Style(s.Cursor(s.CursorPointer))
			ui.Text(msg.StoreBlockUpdatesHint()).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		})

		ui.Dynamic(func() {
			if m.storeVersionsBusy.Get() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Spinner().Label(msg.StoreVersionsLoading())
					ui.Text(msg.StoreVersionsLoading()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				})
				return
			}
			if verErr := m.storeVersionsErr.Get(); verErr != "" {
				ui.Text(friendlyError(msg, verErr)).Style(s.FontSize(12), s.TextColor(s.Hex("#EF4444")))
				return
			}
			versions := m.storeVersions.Get()
			if len(versions) == 0 {
				return
			}
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6), s.Align(s.Center)).Children(func() {
				latestSel := func() bool { return m.storeSelectedVer.Get() == "" }
				latestBtn := ui.ButtonBase().Key("store-ver-latest").Style(
					s.Padding(3, 8),
					s.Radius(6),
					s.Cursor(s.CursorPointer),
					s.BorderWidth(1),
					s.Dynamic(func() s.Attr {
						if latestSel() {
							return s.Of(s.Background(s.Palette.Selection), s.BorderColor(accentInkColor.Alpha(0.55)))
						}
						return s.Of(
							s.Background(s.Palette.Background),
							s.BorderColor(s.Palette.Border),
							s.Hover(s.Background(s.Palette.SurfaceHover)),
						)
					}),
					pressPoseAttr(0.96),
				).Label(msg.StoreVersionLatest())
				latestBtn.Children(func() { ui.Text(msg.StoreVersionLatest()).Style(s.FontSize(11)) })
				latestBtn.OnClick(func() {
					m.storeSelectedVer.Set("")
				})

				limit := len(versions)
				if limit > 8 {
					limit = 8
				}
				for _, entry := range versions[:limit] {
					vid := entry.ExternalVersionID
					chipLabel := vid
					if entry.DisplayVersion != "" {
						chipLabel = fmt.Sprintf("v%s · %s", entry.DisplayVersion, vid)
					}
					sel := func() bool { return m.storeSelectedVer.Get() == vid }
					btn := ui.ButtonBase().Key("store-ver-"+vid).Style(
						s.Padding(3, 8),
						s.Radius(6),
						s.Cursor(s.CursorPointer),
						s.BorderWidth(1),
						s.Dynamic(func() s.Attr {
							if sel() {
								return s.Of(s.Background(s.Palette.Selection), s.BorderColor(accentInkColor.Alpha(0.55)))
							}
							return s.Of(
								s.Background(s.Palette.Background),
								s.BorderColor(s.Palette.Border),
								s.Hover(s.Background(s.Palette.SurfaceHover)),
							)
						}),
						pressPoseAttr(0.96),
					).Label(chipLabel)
					if rd := strings.TrimSpace(entry.ReleaseDate); rd != "" {
						if len(rd) >= 10 && rd[4] == '-' && rd[7] == '-' {
							rd = rd[:10]
						}
						btn.Tooltip(rd)
					}
					btn.Children(func() { monoText(chipLabel).Style(s.FontSize(11)) })
					btn.OnClick(func() {
						m.storeSelectedVer.Set(vid)
					})
				}
			})
		})

		ui.Show(m.storeDownloadBusy, func() {
			smoothProgress("store-download-progress",
				func() float64 { return float64(m.storeDownloadPct.Get()) / 100.0 },
				func() string { return msg.StoreDownloading(m.storeDownloadPct.Get()) },
			).Style(s.Width(s.Fill))
			ui.Text(func() string { return msg.StoreDownloading(m.storeDownloadPct.Get()) }).Style(s.FontSize(12), s.TextColor(accentInkColor))
		})
		ui.Show(func() bool { return m.storeDownloadErr.Get() != "" }, func() {
			ui.Text(func() string { return friendlyError(msg, m.storeDownloadErr.Get()) }).Key("store-dl-err").Style(s.FontSize(12), s.TextColor(s.Hex("#EF4444")), feedbackBannerAttr)
		})
		ui.Show(func() bool { return m.storeDownloadMsg.Get() != "" }, func() {
			ui.Row().Key("store-dl-done").Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), feedbackBannerAttr).Children(func() {
				ui.Text(m.storeDownloadMsg).Style(s.FontSize(12), s.TextColor(s.Hex("#10B981")), s.Grow(1))
				ui.Show(func() bool { return m.storeDownloadedIPA.Get() != "" }, func() {
					uiBtn("store-open-workbench", msg.StoreInspectBtn()).OnClick(func() {
						if p := m.storeDownloadedIPA.Peek(); p != "" {
							m.OpenPaths([]string{p})
						}
					})
				})
			})
		})

		if desc := strings.TrimSpace(sw.Description); desc != "" {
			if len([]rune(desc)) > 240 {
				desc = string([]rune(desc)[:240]) + "…"
			}
			ui.Divider()
			ui.Text(desc).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		}
	})
}

func (m *Model) searchAppStore(country string) {
	if m.storeSearching.Peek() {
		return
	}
	term := strings.TrimSpace(m.storeQuery.Peek())
	m.storeSearching.Set(true)
	m.storeSearchErr.Set("")
	m.storeResults.Set(nil)
	m.storeSelected.Set(0)
	m.storeNarrowDetail.Set(false)
	m.storeVersions.Set(nil)
	m.storeSelectedVer.Set("")

	go func() {
		ctx := context.Background()
		client := m.services.Accounts.StoreClient()
		var res []appstore.Software
		var err error
		if parsed := appstore.ParseAppStoreTarget(term); parsed.TrackID > 0 || parsed.BundleID != "" {
			lookupCC := country
			if parsed.Country != "" {
				lookupCC = parsed.Country
			}
			var sw *appstore.Software
			sw, err = client.LookupApp(ctx, parsed.BundleID, parsed.TrackID, lookupCC)
			if err == nil && sw != nil {
				res = []appstore.Software{*sw}
			} else if err == nil && parsed.BundleID != "" {
				res, err = client.SearchApps(ctx, term, lookupCC, "software", 20)
			}
		} else {
			res, err = client.SearchApps(ctx, term, country, "software", 20)
		}
		m.onUI(func() {
			m.storeSearching.Set(false)
			if err != nil {
				m.storeSearchErr.Set(err.Error())
			} else {
				m.storeResults.Set(res)
			}
		})
	}()
}

func (m *Model) fetchStoreVersions(sw appstore.Software) {
	acc, ok := m.services.Accounts.Store().Account()
	if !ok {
		return
	}
	if m.storeVersionsBusy.Peek() {
		return
	}
	m.storeVersionsBusy.Set(true)
	m.storeVersionsErr.Set("")

	go func() {
		vers, cookies, err := m.services.Accounts.StoreClient().ListVersionDetails(context.Background(), acc, sw, 8)
		if len(cookies) > 0 {
			m.services.Accounts.UpdateStoreCookies(acc.Email, cookies)
		}
		m.onUI(func() {
			m.storeVersionsBusy.Set(false)
			if err != nil {
				m.storeVersionsErr.Set(err.Error())
			} else {
				m.storeVersions.Set(vers)
			}
		})
	}()
}

func (m *Model) downloadStoreIPA(sw appstore.Software, versionID string, installAfter bool) {
	acc, ok := m.services.Accounts.Store().Account()
	if !ok {
		return
	}
	if m.storeDownloadBusy.Peek() {
		return
	}
	devCopy := append([]device.Device(nil), m.devices.Peek()...)
	blockUpdates := m.storeBlockUpdates.Peek()
	m.storeDownloadBusy.Set(true)
	m.storeDownloadPct.Set(5)
	m.storeDownloadErr.Set("")
	m.storeDownloadMsg.Set("")
	m.storeDownloadedIPA.Set("")

	go func() {
		ctx := context.Background()
		client := m.services.Accounts.StoreClient()
		report := func(pct int) {
			m.onUI(func() {
				m.storeDownloadPct.Set(pct)
			})
		}

		if sw.Price <= 0 {
			pRes, _ := client.PurchaseApp(ctx, acc, sw)
			if len(pRes.UpdatedCookies) > 0 {
				acc.Cookies = pRes.UpdatedCookies
				m.services.Accounts.UpdateStoreCookies(acc.Email, pRes.UpdatedCookies)
			}
		}
		report(15)

		dl, cookies, err := client.GetDownloadInfo(ctx, acc, sw, versionID)
		if len(cookies) > 0 {
			m.services.Accounts.UpdateStoreCookies(acc.Email, cookies)
		}
		if err != nil {
			m.finishStoreDownload("", "", err)
			return
		}

		cacheDir := filepath.Join(os.TempDir(), "koiside-downloads")
		if home, hErr := os.UserHomeDir(); hErr == nil {
			cacheDir = filepath.Join(home, "Library", "Application Support", "KoiSide", "downloads")
		}
		safeID := strings.NewReplacer("/", "_", "\\", "_", ":", "_").Replace(sw.BundleID)
		if safeID == "" {
			safeID = fmt.Sprintf("app_%d", sw.ID)
		}
		ver := dl.BundleShortVersionString
		if ver == "" {
			ver = sw.Version
		}
		dest := filepath.Join(cacheDir, fmt.Sprintf("%s_%s.ipa", safeID, ver))

		maxDL := 75
		if !installAfter {
			maxDL = 95
		}
		if err := appstore.DownloadFile(ctx, dl.DownloadURL, dest, appstore.DownloadOptions{
			Resume:      true,
			ExpectedMD5: dl.MD5,
			OnProgress: func(p appstore.DownloadProgress) {
				if p.Total > 0 {
					report(15 + int(p.Downloaded*int64(maxDL-15)/p.Total))
				}
			},
		}); err != nil {
			m.finishStoreDownload("", "", err)
			return
		}

		if err := appstore.InjectSinfAndMetadata(dest, dl.Sinfs, dl.ITunesMetadata); err != nil {
			_ = os.Remove(dest)
			m.finishStoreDownload("", "", err)
			return
		}

		if installAfter && len(devCopy) > 0 {
			if err := installer.InstallStoreIPAWithOptions(ctx, dest, devCopy[0], nil, installer.StoreInstallOptions{
				BundleID:     sw.BundleID,
				BlockUpdates: blockUpdates,
			}, func(pct int, _ string) {
				report(75 + pct/4)
			}); err != nil {
				m.finishStoreDownload(dest, "", err)
				return
			}
			m.onUI(func() { m.detectDevices() })
			m.finishStoreDownload(dest, m.msgPeek().StoreInstallDone(sw.BundleID), nil)
			return
		}

		m.finishStoreDownload(dest, m.msgPeek().StoreDownloadDone(dest), nil)
	}()
}

func (m *Model) finishStoreDownload(ipaPath, doneMsg string, err error) {
	if err != nil {
		m.addLog("store download/install failed: " + err.Error())
	} else {
		m.addLog("store download/install succeeded: " + ipaPath)
	}
	m.onUI(func() {
		m.storeDownloadBusy.Set(false)
		m.storeDownloadedIPA.Set(ipaPath)
		if err != nil {
			m.storeDownloadErr.Set(err.Error())
		} else {
			m.storeDownloadPct.Set(100)
			m.storeDownloadMsg.Set(doneMsg)
		}
	})
}
