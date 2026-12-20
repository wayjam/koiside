package shell

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"koiside/locales"
	"koiside/pkg/ipa"
)

var validBundleIDRe = regexp.MustCompile(`^[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+$`)

type archiveState struct {
	path      string
	sizeBytes int64
	report    ipa.Report
	diff      ipa.Diff
	err       string
	ready     bool
}

func (m *Model) archives() []archiveState {
	files := m.files.Get()
	out := make([]archiveState, len(files))
	copy(out, files)
	return out
}

func (m *Model) archivesPeek() []archiveState {
	files := m.files.Peek()
	out := make([]archiveState, len(files))
	copy(out, files)
	return out
}

func (m *Model) selectedArchive() (archiveState, bool) {
	files := m.archives()
	if len(files) == 0 {
		return archiveState{}, false
	}
	idx := m.selected.Get()
	if idx < 0 || idx >= len(files) {
		return files[0], true
	}
	return files[idx], true
}

func (m *Model) selectedArchivePeek() (archiveState, bool) {
	files := m.archivesPeek()
	if len(files) == 0 {
		return archiveState{}, false
	}
	idx := m.selected.Peek()
	if idx < 0 || idx >= len(files) {
		return files[0], true
	}
	return files[idx], true
}

func (m *Model) resetArchiveSession(file archiveState) {
	if file.report.DisplayName != "" {
		m.editName.Set(file.report.DisplayName)
	} else {
		m.editName.Set(filepath.Base(file.path))
	}
	m.editBundleID.Set(file.report.BundleID)
	m.editLocalizedName.Set("")
	m.removePaths.Set(map[string]bool{})
	m.showEncDetails.Set(false)
	m.exportMsg.Set("")
	m.exportErr.Set("")
	m.exportedPath.Set("")
	m.transferState.Set("")
	m.transferErr.Set("")
	m.transfer.Set("")
	m.transferring.Set(false)
	m.userConfirmed.Set(false)
	m.taskStage.Set(1)
	m.prepareMode.Set("choice")
	m.sourceKind.Set("local")
}

func (m *Model) selectArchiveIndex(idx int) {
	files := m.files.Peek()
	if idx < 0 || idx >= len(files) {
		return
	}
	m.selected.Set(idx)
	m.resetArchiveSession(files[idx])
}

func (m *Model) removeArchiveIndex(idx int) {
	files := append([]archiveState(nil), m.files.Peek()...)
	if idx < 0 || idx >= len(files) {
		return
	}
	files = append(files[:idx], files[idx+1:]...)
	m.files.Set(files)
	if len(files) == 0 {
		m.selected.Set(0)
	} else {
		sel := m.selected.Peek()
		if sel >= len(files) {
			sel = len(files) - 1
			m.selected.Set(sel)
		}
		m.resetArchiveSession(files[sel])
	}
}

func (m *Model) inspect(path string) {
	var sizeBytes int64
	if info, err := os.Stat(path); err == nil {
		sizeBytes = info.Size()
	}
	report, err := ipa.Inspect(path)
	state := archiveState{path: path, sizeBytes: sizeBytes, report: report, ready: err == nil}
	if err != nil {
		state.err = err.Error()
		m.addLog("inspect failed: " + filepath.Base(path))
	} else {
		state.diff = ipa.Preview(report, ipa.Change{})
		m.addLog("inspected: " + filepath.Base(path))
	}
	files := append([]archiveState(nil), m.files.Peek()...)
	files = append(files, state)
	m.files.Set(files)
	m.selected.Set(len(files) - 1)
	m.resetArchiveSession(state)
}

func (m *Model) inspectPathsAsync(paths []string) {
	if len(paths) == 0 {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.mu.Lock()
	if m.inspectCancel != nil {
		m.inspectCancel()
	}
	m.inspectCancel = cancel
	m.mu.Unlock()
	m.inspecting.Set(true)
	m.inspectName.Set(filepath.Base(paths[0]))
	m.section.Set("文件")
	m.lastTaskSection.Set("文件")
	m.taskStage.Set(1)

	go func() {
		defer cancel()
		for _, p := range paths {
			if ctx.Err() != nil {
				break
			}
			base := filepath.Base(p)
			m.onUI(func() { m.inspectName.Set(base) })

			var sizeBytes int64
			if info, err := os.Stat(p); err == nil {
				sizeBytes = info.Size()
			}
			report, err := ipa.Inspect(p)
			if ctx.Err() != nil {
				break
			}
			state := archiveState{path: p, sizeBytes: sizeBytes, report: report, ready: err == nil}
			if err != nil {
				state.err = err.Error()
			} else {
				state.diff = ipa.Preview(report, ipa.Change{})
			}
			m.onUI(func() {
				files := append([]archiveState(nil), m.files.Peek()...)
				files = append(files, state)
				m.files.Set(files)
				m.selected.Set(len(files) - 1)
				m.resetArchiveSession(state)
			})
		}
		m.mu.Lock()
		m.inspectCancel = nil
		m.mu.Unlock()
		m.onUI(func() {
			m.inspecting.Set(false)
		})
	}()
}

func (m *Model) cancelInspect() {
	msg := m.msgPeek()
	m.mu.Lock()
	cancel := m.inspectCancel
	m.inspectCancel = nil
	m.mu.Unlock()
	m.inspecting.Set(false)
	m.dialogNote.Set(msg.LibraryCanceled())
	if cancel != nil {
		cancel()
	}
	m.addLog("inspect canceled")
}

func (m *Model) currentChange() ipa.Change {
	var remove []string
	for p, on := range m.removePaths.Get() {
		if on {
			remove = append(remove, p)
		}
	}
	return ipa.Change{
		DisplayName:   m.editName.Get(),
		BundleID:      m.editBundleID.Get(),
		LocalizedName: m.editLocalizedName.Get(),
		Remove:        remove,
	}
}

func (m *Model) currentChangePeek() ipa.Change {
	var remove []string
	for p, on := range m.removePaths.Peek() {
		if on {
			remove = append(remove, p)
		}
	}
	return ipa.Change{
		DisplayName:   m.editName.Peek(),
		BundleID:      m.editBundleID.Peek(),
		LocalizedName: m.editLocalizedName.Peek(),
		Remove:        remove,
	}
}

func (m *Model) effectiveBundleID(file archiveState) string {
	if (m.prepareMode.Get() == "edit" || m.section.Get() == "差异") && strings.TrimSpace(m.editBundleID.Get()) != "" {
		return strings.TrimSpace(m.editBundleID.Get())
	}
	return file.report.BundleID
}

func (m *Model) effectiveArchivePath(file archiveState) string {
	if exp := m.exportedPath.Get(); exp != "" {
		return exp
	}
	return file.path
}

func (m *Model) effectiveArchivePathPeek(file archiveState) string {
	if exp := m.exportedPath.Peek(); exp != "" {
		return exp
	}
	return file.path
}

func prepareArchiveSync(file archiveState, exp string, editMode bool, change ipa.Change) (string, error) {
	if exp != "" {
		return exp, nil
	}
	if !editMode {
		return file.path, nil
	}
	diff := ipa.Preview(file.report, change)
	if len(diff.Items) == 0 {
		return file.path, nil
	}
	prepDir := filepath.Join(localDataDir(), "prepared")
	if err := os.MkdirAll(prepDir, 0o755); err != nil {
		return "", err
	}
	base := filepath.Base(file.path)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	if stem == "" {
		stem = "app"
	}
	outPath := filepath.Join(prepDir, stem+"-koiside.ipa")
	record, err := ipa.Export(file.path, outPath, change)
	if err != nil {
		return "", err
	}
	return record.OutputPath, nil
}

func (m *Model) ensurePreparedArchivePath(file archiveState) (string, error) {
	exp := m.exportedPath.Peek()
	editMode := m.prepareMode.Peek() == "edit"
	change := m.currentChangePeek()
	outPath, err := prepareArchiveSync(file, exp, editMode, change)
	if err != nil || outPath == "" || outPath == file.path || outPath == exp {
		return outPath, err
	}
	m.exportedPath.Set(outPath)
	m.exportMsg.Set(m.msgPeek().DiffExportSuccess(outPath))
	return outPath, nil
}

func (m *Model) exportSelectedAsync(outputPath string) {
	file, ok := m.selectedArchivePeek()
	if !ok || !file.ready {
		return
	}
	change := m.currentChangePeek()
	m.exporting.Set(true)
	m.exportMsg.Set("")
	m.exportErr.Set("")
	m.exportedPath.Set("")
	go func() {
		record, err := ipa.Export(file.path, outputPath, change)
		if err != nil {
			m.addLog("export failed: " + filepath.Base(outputPath))
		} else {
			m.addLog("exported IPA: " + filepath.Base(record.OutputPath))
		}
		m.onUI(func() {
			msg := m.msgPeek()
			m.exporting.Set(false)
			if err != nil {
				m.exportErr.Set(err.Error())
			} else {
				m.exportMsg.Set(msg.DiffExportSuccess(record.OutputPath))
				m.exportedPath.Set(record.OutputPath)
			}
		})
	}()
}

func (m *Model) taskHeaderAndSteps(msg locales.Messages, stage int) {
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		ui.Text(msg.NavTask()).Style(style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(style.Palette.TextMuted), style.Grow(1))
		uiBtn("task-need-help", msg.NeedHelp()).OnClick(func() {
			m.openHelp("")
		})
	})
	stepIndicatorBar(func() int { return stage }, []string{
		msg.TaskStage1(),
		msg.TaskStage2(),
		msg.TaskStage3(),
		msg.TaskStage4(),
		msg.TaskStage5(),
	}, func(n int) {
		switch n {
		case 1:
			m.goTaskSection("文件", 1)
		case 2:
			m.goTaskSection("文件", 2)
		case 3:
			if m.prepareMode.Peek() == "edit" {
				m.goTaskSection("差异", 3)
			} else {
				m.goTaskSection("文件", 3)
			}
		case 4:
			m.goTaskSection("交接", 4)
		case 5:
			m.goTaskSection("维护", 5)
		}
	})
}

func (m *Model) filesView(msg locales.Messages, compact bool) {
	stageFn := func() int {
		st := m.taskStage.Get()
		if st < 1 || st > 5 {
			return 1
		}
		return st
	}
	ui.DynamicOn(stageFn, func(stage int) {
		m.taskHeaderAndSteps(msg, stage)

		ui.Show(m.inspecting, func() {
			m.checkingCard(msg)
		}, func() {
			ui.Show(func() bool { return len(m.archives()) == 0 }, func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
					ui.Text(msg.LibraryTitle()).Style(style.FontSize(26), style.FontWeight(style.Bold))
					ui.Text(func() string { return m.deviceStatusText(msg) }).Key("device").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
				})
				dragOver := ui.NewSignal(false)
				emptyCard := surfaceCard("empty-ipa-card").Style(
					style.Padding(32, 24),
					style.Gap(12),
					style.Align(style.Center),
					ui.Animate(dropZoneTransition),
					style.When(dragOver,
						style.BorderWidth(2),
						style.BorderColor(accentInkColor),
						style.Background(style.Palette.Selection),
						style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 2, Spread: 0, Color: accentInkColor.Alpha(0.25), Inset: true}),
					),
				)
				emptyCard.OnFileDragOver(func(over bool) { dragOver.Set(over) })
				emptyCard.OnFileDrop(func(dropped []string) {
					if len(dropped) == 0 {
						return
					}
					m.dropped.Set(append([]string(nil), dropped...))
					for _, f := range dropped {
						m.inspect(f)
					}
				})
				emptyCard.Children(func() {
					ui.Image(phPackageDuotone).Style(style.Width(56), style.Height(56), style.TextColor(accentInkColor))
					ui.Text(msg.LibraryEmptyTitle()).Style(style.FontSize(18), style.FontWeight(style.Bold))
					ui.Text(msg.LibraryEmptySubtitle()).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(13))
					ui.Row().Style(style.Gap(10)).Children(func() {
						uiPrimaryBtn("empty-import", msg.ImportIPA()).OnClick(func() {
							m.pickIPA()
						})
						uiBtn("open-by-path", msg.OpenPathBtn()).OnClick(func() {
							m.openPathErr.Set("")
							m.openPathModal.Set(true)
						})
					})
					ui.Text(msg.HomeImportDragHint()).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
					ui.Text(msg.LibraryOfflineSupported()).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				})
			}, func() {
				switch stage {
				case 2:
					m.routeView(msg, compact)
				case 3:
					m.prepareChoiceView(msg, compact)
				default:
					// Stage 1: Check & Summary (single focused task, no duplicate handoff box)
					ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
						ui.Text(msg.LibraryTitle()).Style(style.FontSize(26), style.FontWeight(style.Bold))
						ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Center)).Children(func() {
							ui.Text(func() string { return m.deviceStatusText(msg) }).Key("device").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted), style.Grow(1))
							ui.Text(msg.LibrarySubtitle()).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
						})
					})
					if compact {
						ui.Show(m.narrowDetail, func() {
							ui.Column().Style(style.Width(style.Fill), style.Gap(14)).Children(func() {
								m.archiveSummary(msg)
							})
						}, func() {
							ui.Column().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
								m.archiveList(msg, true)
								uiBtn("files-import-more", msg.ImportIPA()).Style(style.Width(style.Fill)).OnClick(func() {
									m.pickIPA()
								})
								uiBtn("open-by-path", msg.OpenPathBtn()).Style(style.Width(style.Fill)).OnClick(func() {
									m.openPathErr.Set("")
									m.openPathModal.Set(true)
								})
							})
						})
						return
					}

					ui.Row().Style(style.Width(style.Fill), style.Gap(18), style.Align(style.Stretch)).Children(func() {
						ui.Column().Style(style.Width(248), style.NoShrink(true), style.Gap(10)).Children(func() {
							m.archiveList(msg, false)
							uiBtn("files-import-more", msg.ImportIPA()).Style(style.Width(style.Fill)).OnClick(func() {
								m.pickIPA()
							})
							uiBtn("open-by-path", msg.OpenPathBtn()).Style(style.Width(style.Fill)).OnClick(func() {
								m.openPathErr.Set("")
								m.openPathModal.Set(true)
							})
						})
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(14)).Children(func() {
							m.archiveSummary(msg)
						})
					})
				}
			})
		})
	})
}

func (m *Model) checkingCard(msg locales.Messages) {
	card := surfaceCard("checking-ipa-card").Style(style.Padding(28, 24), style.Gap(16), style.Align(style.Center))
	card.Children(func() {
		ui.Image(phMagnifyingGlassDuotone).Style(style.Width(56), style.Height(56), style.TextColor(accentInkColor))
		ui.Text(msg.LibraryCheckingTitle()).Style(style.FontSize(18), style.FontWeight(style.Bold))
		ui.Show(func() bool { return m.inspectName.Get() != "" }, func() {
			monoText(m.inspectName).Style(style.FontSize(13), style.FontWeight(style.Bold), style.TextColor(accentInkColor))
		})
		ui.Text(msg.LibraryCheckingSubtitle()).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		ui.ProgressBar(-1).Style(style.Width(280)).Label(msg.LibraryCheckingTitle())
		uiBtn("cancel-inspect", msg.LibraryCancel()).OnClick(func() {
			m.cancelInspect()
		})
	})
}

func (m *Model) archiveList(msg locales.Messages, compact bool) {
	ui.Text(msg.NavLibrary()).Style(style.FontWeight(style.Bold), style.FontSize(14), style.TextColor(style.Palette.TextMuted))
	insetGroup("archive-list-group", func() {
		ui.Dynamic(func() {
			files := m.archives()
			sel := m.selected.Get()
			seenPaths := map[string]bool{}
			for i, file := range files {
				i, file := i, file
				baseName := filepath.Base(file.path)
				name := file.report.DisplayName
				if name == "" {
					name = baseName
				}
				selected := i == sel
				cardBg := style.Palette.Surface
				if selected {
					cardBg = style.Palette.Selection
				}
				canMatch := compact && file.path != "" && !seenPaths[file.path]
				if canMatch {
					seenPaths[file.path] = true
				}
				item := ui.ButtonBase().Key(fmt.Sprintf("archive-%d", i)).Style(
					style.Width(style.Fill),
					style.Padding(10, 12),
					style.Background(cardBg),
					style.When(!selected, style.Hover(style.Background(style.Palette.SurfaceHover))),
					style.Cursor(style.CursorPointer),
					rowInsertAttr,
					pressPoseAttr(0.992),
				).Label(name)
				if canMatch {
					item.Style(style.Radius(12), ui.Animate(sharedCardTransition("archive", file.path)))
				}
				item.Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Center)).Children(func() {
						if canMatch {
							appIconBadgeHero(file, 34)
						} else {
							appIconBadge(file, 34)
						}
						ui.Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
							ui.Text(name).Style(style.FontWeight(style.Bold), style.FontSize(13))
							sub := msg.LibraryFileInfo(baseName, valueOrUnknown(msg, file.report.Version))
							if file.sizeBytes > 0 {
								sub = sub + " · " + formatBytes(file.sizeBytes)
							}
							monoText(sub).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
						})
						if selected {
							ui.Icon(phCaretRight).Style(style.Width(14), style.Height(14), style.TextColor(accentInkColor))
						}
					})
				})
				item.OnClick(func() {
					m.selectArchiveIndex(i)
					if compact {
						m.narrowDetail.Set(true)
					}
				})
				if selected {
					ui.Row().Style(style.Width(style.Fill), style.Padding(0, 12, 8, 56), style.Justify(style.End)).Children(func() {
						uiBtn(fmt.Sprintf("archive-rm-%d", i), msg.ArchiveRemoveBtn()).OnClick(func() {
							m.removeArchiveIndex(i)
						})
					})
				}
				if i < len(files)-1 {
					ui.Divider()
				}
			}
		})
	})
}

func hasUncertainMachO(report ipa.Report) bool {
	for _, f := range report.Findings {
		if f.Code == "cryptid" || f.Code == "macho" {
			return true
		}
	}
	return false
}

func (m *Model) archiveSummary(msg locales.Messages) {
	c := ui.Current()
	ui.Dynamic(func() {
		file, ok := m.selectedArchive()
		if !ok {
			ui.Text(msg.NoRecentFiles()).Style(style.TextColor(style.Palette.TextMuted))
			return
		}
		baseName := filepath.Base(file.path)
		var cardMatch style.Attr
		if file.path != "" {
			cardMatch = ui.Animate(sharedCardTransition("archive", file.path))
		}
		if file.err != "" {
			ui.Column().Key("summary-err-card").Style(
				style.Width(style.Fill),
				style.Padding(18, 20),
				style.Gap(10),
				style.Radius(14),
				style.Background(style.Palette.Surface),
				style.BorderWidth(1),
				style.BorderColor(style.Hex("#EF4444")),
				cardMatch,
			).Children(func() {
				ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
					ui.Icon(phXCircleFill).Style(style.Width(22), style.Height(22), style.TextColor(style.Hex("#EF4444")))
					ui.Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
						ui.Text(msg.CheckDamagedTitle()).Style(style.FontSize(17), style.FontWeight(style.Bold))
						monoText(baseName).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					})
				})
				ui.Text(msg.CheckDamagedDesc()).Style(style.FontSize(13))
				ui.Text(msg.LibraryInspectFailed(friendlyError(msg, file.err))).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				ui.Text(msg.LibraryInspectFailedHint()).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				uiPrimaryBtn("damaged-choose-another", msg.LibraryChooseAnother()).OnClick(func() {
					m.pickIPA()
				})
			})
			return
		}
		if !file.ready {
			ui.Text(msg.LibraryWaitingInspect())
			return
		}

		if hasBlockedFairPlay(file.report) {
			if file.report.HasSinf {
				ui.Column().Key("store-sinf-ipa-card").Style(
					style.Width(style.Fill),
					style.Padding(20, 22),
					style.Gap(12),
					style.Radius(14),
					style.Background(style.Palette.Surface),
					style.BorderWidth(1),
					style.BorderColor(accentInkColor.Alpha(0.55)),
					cardMatch,
				).Children(func() {
					ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
						appIconBadgeHero(file, 44)
						ui.Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
							ui.Text(valueOrUnknown(msg, file.report.DisplayName)).Style(style.FontSize(17), style.FontWeight(style.Bold))
							monoText(fmt.Sprintf("%s · v%s", valueOrUnknown(msg, file.report.BundleID), valueOrUnknown(msg, file.report.Version))).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
						})
					})
					ui.Row().Style(
						style.Width(style.Fill),
						style.Padding(10, 14),
						style.Gap(10),
						style.Radius(10),
						style.Background(style.Palette.Selection),
						style.BorderWidth(1),
						style.BorderColor(style.Hex("#10B981").Alpha(0.5)),
						style.Align(style.Center),
					).Children(func() {
						ui.Icon(phCheckCircleFill).Style(style.Width(18), style.Height(18), style.TextColor(style.Hex("#10B981")))
						ui.Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
							ui.Text(msg.StoreSinfReadyTitle()).Style(style.FontWeight(style.Bold), style.FontSize(13))
							ui.Text(msg.StoreSinfReadyDesc()).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
						})
					})
					busyFn := func() bool { return m.directInstallOn.Get() }
					completeFn := func() bool { return !m.directInstallOn.Get() && m.directDoneMsg.Get() != "" }
					ui.Show(func() bool { return m.directInstallOn.Get() || m.directDoneMsg.Get() != "" }, func() {
						deliveryProgress("store-sinf-install-progress", func() string {
							if !m.directInstallOn.Get() {
								return m.directDoneMsg.Get()
							}
							return progressStageLabel(msg, m.directStage.Get())
						}, func() float64 {
							return float64(m.directPct.Get()) / 100
						}, completeFn).Style(style.Width(style.Fill))
					})
					ui.Show(busyFn, func() {
						ui.Text(func() string {
							return fmt.Sprintf("%d%% · %s", m.directPct.Get(), progressStageLabel(msg, m.directStage.Get()))
						}).Style(style.FontSize(12), style.TextColor(accentInkColor))
					})
					ui.Show(func() bool { return m.directErr.Get() != "" }, func() {
						ui.Text(func() string { return friendlyError(msg, m.directErr.Get()) }).Key("store-sinf-err").Style(style.FontSize(12), style.TextColor(style.Hex("#EF4444")), feedbackBannerAttr)
					})
					ui.Show(func() bool { return m.directDoneMsg.Get() != "" }, func() {
						ui.Text(m.directDoneMsg).Key("store-sinf-done").Role(ui.RoleStatus).Style(style.FontSize(12), style.TextColor(successInkColor), feedbackBannerAttr)
					})
					ui.Row().Style(style.Gap(10)).Children(func() {
						m.deviceBtn(msg, "store-sinf-usb-install", msg.StoreSinfDirectInstallBtn(), true, busyFn).OnClick(func() {
							m.directInstallStoreIPA(file.path, file.report.BundleID)
						})
						uiBtn("choose-another-ipa", msg.LibraryChooseAnother()).OnClick(func() {
							m.pickIPA()
						})
						uiBtn("enc-view-details", msg.LibraryViewDetails()).OnClick(func() {
							m.showEncDetails.Update(func(v bool) bool { return !v })
						})
					})
					ui.Show(m.showEncDetails, func() {
						m.advancedDetailsBox(msg, file)
					})
				})
				return
			}
			ui.Column().Key("encrypted-ipa-card").Style(
				style.Width(style.Fill),
				style.Padding(24, 22),
				style.Gap(12),
				style.Align(style.Center),
				style.Radius(14),
				style.Background(style.Palette.Surface),
				style.BorderWidth(1),
				style.BorderColor(style.Hex("#F59E0B")),
				cardMatch,
			).Children(func() {
				ui.Image(phLockKeyDuotone).Style(style.Width(56), style.Height(56), style.TextColor(style.Hex("#F59E0B")))
				ui.Text(msg.LibraryEncryptedTitle()).Style(style.FontSize(18), style.FontWeight(style.Bold))
				ui.Text(msg.LibraryEncryptedSubtitle()).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
				ui.Row().Style(style.Gap(10)).Children(func() {
					uiPrimaryBtn("choose-another-ipa", msg.LibraryChooseAnother()).OnClick(func() {
						m.pickIPA()
					})
					uiBtn("enc-view-details", msg.LibraryViewDetails()).OnClick(func() {
						m.showEncDetails.Update(func(v bool) bool { return !v })
					})
				})
				ui.Show(m.showEncDetails, func() {
					m.advancedDetailsBox(msg, file)
				})
			})
			return
		}

		name := file.report.DisplayName
		if name == "" {
			name = msg.LibraryUnknownName()
		}

		card := surfaceCard("summary-card").Style(style.Padding(18, 20), style.Gap(14), cardMatch)
		card.Children(func() {
			ui.Row().Style(style.Gap(14), style.Align(style.Center)).Children(func() {
				appIconBadgeHero(file, 48)
				ui.Column().Style(style.Grow(1), style.Gap(3)).Children(func() {
					ui.Text(name).Style(style.FontSize(18), style.FontWeight(style.Bold))
					monoText(msg.LibraryFileInfo(baseName, valueOrUnknown(msg, file.report.Version))).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				})
			})

			if hasUncertainMachO(file.report) {
				ui.Row().Style(
					style.Width(style.Fill),
					style.Padding(10, 14),
					style.Gap(10),
					style.Radius(10),
					style.Background(style.Palette.SurfaceHover),
					style.BorderWidth(1),
					style.BorderColor(style.Hex("#F59E0B")),
					style.Align(style.Center),
				).Children(func() {
					ui.Icon(phWarningFill).Style(style.Width(18), style.Height(18), style.TextColor(style.Hex("#F59E0B")))
					ui.Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
						ui.Text(msg.CheckUncertainTitle()).Key("summary-banner-title").Role(ui.RoleStatus).Style(style.FontWeight(style.Bold), style.FontSize(13))
						ui.Text(msg.CheckUncertainDesc()).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					})
				})
			} else {
				ui.Row().Style(
					style.Width(style.Fill),
					style.Padding(10, 14),
					style.Gap(10),
					style.Radius(10),
					style.Background(style.Palette.Selection),
					style.BorderWidth(1),
					style.BorderColor(style.Hex("#10B981").Alpha(0.55)),
					style.Align(style.Center),
				).Children(func() {
					ui.Icon(phCheckCircleFill).Style(style.Width(18), style.Height(18), style.TextColor(style.Hex("#10B981")))
					ui.Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
						ui.Text(msg.CheckReadyBannerTitle()).Key("summary-banner-title").Role(ui.RoleStatus).Style(style.FontWeight(style.Bold), style.FontSize(13))
						ui.Text(msg.CheckReadyBannerDesc()).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					})
				})
			}

			sourceToIdx := func(kind string) int {
				switch kind {
				case "github":
					return 0
				case "self":
					return 1
				default:
					return 2
				}
			}
			sourceIdx := ui.NewSignal(sourceToIdx(m.sourceKind.Peek()))
			ui.Watch(func() int { return sourceToIdx(m.sourceKind.Get()) }, func(v, _ int) {
				sourceIdx.Set(v)
			})
			ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
				ui.Text(msg.CheckSourceLabel()).Style(style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(style.Palette.TextMuted))
				sourceLabels := []string{
					msg.CheckSourceGitHub(),
					msg.CheckSourceSelfBuilt(),
					msg.CheckSourceLocalUnknown(),
				}
				seg := ui.SegmentedBase(sourceIdx)
				seg.Group.Key("source-kind-seg").Style(style.Width(style.Fill), style.Wrap(true), style.Gap(6)).Label(msg.CheckSourceLabel()).Children(func() {
					for idx, lbl := range sourceLabels {
						idx, lbl := idx, lbl
						selected := func() bool { return sourceIdx.Get() == idx }
						sBtn := seg.Segment().Style(
							style.Padding(5, 11),
							style.Radius(8),
							style.MaxWidth(style.Percent(100)),
							style.Cursor(style.CursorPointer),
							style.BorderWidth(1),
							style.Dynamic(func() style.Attr {
								if selected() {
									return style.Of(style.Background(style.Palette.Selection), style.BorderColor(accentInkColor.Alpha(0.55)))
								}
								return style.Of(
									style.Background(style.Palette.Background),
									style.BorderColor(style.Palette.Border),
									style.Hover(style.Background(style.Palette.SurfaceHover)),
								)
							}),
							pressPoseAttr(0.975),
						)
						sBtn.Children(func() {
							ui.Text(lbl).Style(
								style.FontSize(12),
								style.When(selected, style.FontWeight(style.Bold), style.TextColor(accentInkColor)),
							)
						})
					}
				})
				seg.Group.OnChange(func() {
					kinds := []string{"github", "self", "local"}
					m.sourceKind.Set(kinds[sourceIdx.Peek()])
				})
				ui.Text(msg.CheckSourceNote()).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
			})

			ui.Divider()

			ui.Column().Style(style.Width(style.Fill), style.Gap(9)).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
					ui.Text(msg.LibraryBundleID()).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted), style.Width(112))
					monoText(valueOrUnknown(msg, file.report.BundleID)).Style(style.FontSize(13), style.FontWeight(style.Bold))
				})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
					ui.Text(msg.LibraryVersion()).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted), style.Width(112))
					monoText(valueOrUnknown(msg, file.report.Version)).Style(style.FontSize(13))
				})
				if len(file.report.Components) > 0 && file.report.Components[0].MinimumOS != "" {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
						ui.Text(msg.LibraryMinOS()).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted), style.Width(112))
						monoText("iOS " + file.report.Components[0].MinimumOS + "+").Style(style.FontSize(13))
					})
				}
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
					ui.Text(msg.LibraryCheckStatus()).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted), style.Width(112))
					badgeText := statusLabel(msg, file.report)
					ui.Row().Style(
						style.Padding(2, 8),
						style.Radius(6),
						style.Background(func() style.Color {
							bg, _ := statusBadgeColors(c.Theme(), badgeText, msg.SeverityBlock(), msg.SeverityWarn())
							return bg
						}),
					).Children(func() {
						ui.Text(badgeText).Key("summary-status-badge").Role(ui.RoleStatus).Style(
							style.FontSize(12),
							style.FontWeight(style.Bold),
							style.TextColor(func() style.Color {
								_, fg := statusBadgeColors(c.Theme(), badgeText, msg.SeverityBlock(), msg.SeverityWarn())
								return fg
							}),
						)
					})
				})
				if len(file.report.MachOs) > 0 {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
						ui.Text(msg.LibraryArch()).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted), style.Width(112))
						monoText(file.report.MachOs[0].Arch).Style(style.FontSize(13))
					})
				}
			})

			ui.Column().Key("advanced-wrap").Style(style.Width(style.Fill), ui.Animate(heightTransition)).Children(func() {
				ui.Collapsible(msg.LibraryAdvanced(), m.showAdvanced, func() {
					m.advancedDetailsBox(msg, file)
				}).Key("advanced-collapsible").
					Style(style.Cursor(style.CursorPointer))
			})

			ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Justify(style.End)).Children(func() {
				uiBtn("preview", msg.LibraryPrepareBtn()).OnClick(func() {
					m.prepareMode.Set("edit")
					m.goTaskSection("差异", 3)
				})
				uiPrimaryBtn("choose-route-btn", msg.CheckChooseRouteBtn()).OnClick(func() {
					m.goTaskSection("文件", 2)
				})
			})
		})
	})
}

func (m *Model) routeView(msg locales.Messages, compact bool) {
	c := ui.Current()
	ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
		ui.Text(msg.RouteTitle()).Style(style.FontSize(26), style.FontWeight(style.Bold))
		ui.Text(msg.RouteSubtitle()).Style(style.TextColor(style.Palette.TextMuted))
	})

	ui.Show(func() bool { return m.appsQueried.Get() && len(m.sideloadedApps()) > 0 }, func() {
		ui.Row().Style(
			style.Width(style.Fill),
			style.Padding(10, 14),
			style.Gap(10),
			style.Radius(10),
			style.Background(style.Palette.Selection),
			style.BorderWidth(1),
			style.BorderColor(accentInkColor.Alpha(0.35)),
			style.Align(style.Center),
		).Children(func() {
			ui.Icon(phInfo).Style(style.Width(18), style.Height(18), style.TextColor(accentInkColor))
			ui.Text(func() string { return msg.RouteSlotNotice(len(m.sideloadedApps())) }).Style(style.FontSize(12), style.Grow(1))
		})
	})

	routeStatusBadge := func(id string) (text string, bg, fg style.Color) {
		switch id {
		case "sidestore":
			if !m.appsQueried.Get() {
				return msg.RouteStatusUnknown(), style.Palette.Background, style.Palette.TextMuted
			}
			if ss := m.sideStoreApp.Get(); ss != nil {
				return msg.RouteStatusInstalled(valueOrUnknown(msg, ss.Version)), style.Palette.Selection, style.Hex("#10B981")
			}
			if m.sideStoreEmbedded.Get() {
				return msg.RouteStatusEmbeddedLC(), style.Palette.Selection, style.Hex("#10B981")
			}
			return msg.RouteStatusNotInstalled(),
				style.LightDark(style.Hex("#FEF3C7"), style.Hex("#3A2E1B")),
				style.LightDark(style.Hex("#D97706"), style.Hex("#FCD34D"))
		case "livecontainer":
			if !m.appsQueried.Get() {
				return msg.RouteStatusUnknown(), style.Palette.Background, style.Palette.TextMuted
			}
			if lc := m.lcApp.Get(); lc != nil {
				return msg.RouteStatusInstalled(valueOrUnknown(msg, lc.Version)), style.Palette.Selection, style.Hex("#10B981")
			}
			return msg.RouteStatusNotInstalled(),
				style.LightDark(style.Hex("#FEF3C7"), style.Hex("#3A2E1B")),
				style.LightDark(style.Hex("#D97706"), style.Hex("#FCD34D"))
		default:
			return msg.RouteStatusPhase2(), style.Palette.Background, style.Palette.TextMuted
		}
	}

	routeOption := func(id, title, desc string) {
		selected := func() bool { return m.installRoute.Get() == id }
		btn := ui.ButtonBase().Key("route-"+id).Style(
			style.Width(style.Fill),
			style.Padding(14, 16),
			style.Cursor(style.CursorPointer),
			style.Dynamic(func() style.Attr {
				if selected() {
					return style.Background(style.Palette.Selection)
				}
				return style.Of(style.Background(style.Palette.Surface), style.Hover(style.Background(style.Palette.SurfaceHover)))
			}),
			pressPoseAttr(0.992),
		).Label(title).Description(func() string {
			badgeText, _, _ := routeStatusBadge(id)
			return badgeText + " · " + desc
		}).Checked(selected)
		btn.Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {
				ui.Row().Style(
					style.Width(18),
					style.Height(18),
					style.Radius(9),
					style.BorderWidth(2),
					style.BorderColor(func() style.Color {
						if selected() {
							return accentInkColor
						}
						return style.Palette.Border
					}),
					style.Align(style.Center),
					style.Justify(style.Center),
					ui.Animate(colorTransition),
				).Children(func() {
					ui.Show(selected, func() {
						ui.Row().Key("route-radio-dot").Style(
							style.Width(9),
							style.Height(9),
							style.Radius(5),
							style.Background(accentInkColor),
							ui.Animate(radioDotTransition("route")),
						)
					})
				})
				ui.Column().Style(style.Grow(1), style.Gap(4)).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
						ui.Text(title).Style(style.FontWeight(style.Bold), style.FontSize(14), style.Grow(1))
						ui.Row().Style(
							style.Padding(2, 8),
							style.Radius(6),
							style.Background(func() style.Color {
								_, bg, _ := routeStatusBadge(id)
								return bg
							}),
						).Children(func() {
							ui.Text(func() string {
								txt, _, _ := routeStatusBadge(id)
								return txt
							}).Style(
								style.FontSize(11),
								style.FontWeight(style.Bold),
								style.SingleLine(true),
								style.TextColor(func() style.Color {
									_, _, fg := routeStatusBadge(id)
									return fg
								}),
							)
						})
					})
					ui.Text(desc).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				})
			})
		})
		btn.OnClick(func() {
			m.installRoute.Set(id)
		})
	}

	mainPane := func() {
		insetGroup("route-options-group", func() {
			routeOption("sidestore", msg.RouteSideStoreTitle(), msg.RouteSideStoreDesc())
			ui.Divider()
			routeOption("livecontainer", msg.RouteContainerTitle(), msg.RouteContainerDesc())
			ui.Divider()
			routeOption("advanced", msg.RouteAdvancedTitle(), msg.RouteAdvancedDesc())
		})

		m.routePrecheckGroup(msg)

		ui.DynamicOn(m.installRoute.Get, func(route string) {
			if route == "livecontainer" {
				placementOption := func(id, title, desc string) {
					selected := func() bool {
						cur := m.lcPlacement.Get()
						if cur != "outside" {
							cur = "inside"
						}
						return cur == id
					}
					btn := ui.ButtonBase().Key("lc-place-"+id).Style(
						style.Width(style.Fill),
						style.Padding(12, 16),
						style.Cursor(style.CursorPointer),
						style.Dynamic(func() style.Attr {
							if selected() {
								return style.Background(style.Palette.Selection)
							}
							return style.Of(style.Background(style.Palette.Surface), style.Hover(style.Background(style.Palette.SurfaceHover)))
						}),
						pressPoseAttr(0.992),
					).Label(title).Description(desc).Checked(selected)
					btn.Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Center)).Children(func() {
							ui.Row().Style(
								style.Width(16),
								style.Height(16),
								style.Radius(8),
								style.BorderWidth(2),
								style.BorderColor(func() style.Color {
									if selected() {
										return accentInkColor
									}
									return style.Palette.Border
								}),
								style.Align(style.Center),
								style.Justify(style.Center),
								ui.Animate(colorTransition),
							).Children(func() {
								ui.Show(selected, func() {
									ui.Row().Key("lc-place-radio-dot").Style(
										style.Width(8),
										style.Height(8),
										style.Radius(4),
										style.Background(accentInkColor),
										ui.Animate(radioDotTransition("lc-place")),
									)
								})
							})
							ui.Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
								ui.Text(title).Style(style.FontWeight(style.Bold), style.FontSize(13))
								ui.Text(desc).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
							})
						})
					})
					btn.OnClick(func() {
						m.lcPlacement.Set(id)
					})
				}
				surfaceCard("lc-placement-card").Style(style.Padding(14, 16), style.Gap(8)).Children(func() {
					ui.Text(msg.RouteLCPlacementTitle()).Style(style.FontWeight(style.Bold), style.FontSize(14))
					insetGroup("lc-placement-group", func() {
						placementOption("inside", msg.RouteLCPlacementInsideTitle(), msg.RouteLCPlacementInsideDesc())
						ui.Divider()
						placementOption("outside", msg.RouteLCPlacementOutsideTitle(), msg.RouteLCPlacementOutsideDesc())
					})
				})

				ui.Show(func() bool { return m.appsQueried.Get() && m.lcApp.Get() == nil }, func() {
					ui.Row().Style(
						style.Width(style.Fill),
						style.Padding(12, 14),
						style.Gap(10),
						style.Radius(10),
						style.Background(style.Palette.SurfaceHover),
						style.BorderWidth(1),
						style.BorderColor(style.Hex("#F59E0B")),
						style.Align(style.Center),
					).Children(func() {
						ui.Icon(phWarningFill).Style(style.Width(18), style.Height(18), style.TextColor(style.Hex("#F59E0B")))
						ui.Text(msg.RouteLiveContainerNotInstalledWarn()).Style(style.FontSize(12), style.Grow(1))
						uiBtn("lc-install-help", msg.DeviceViewToolGuide()).OnClick(func() {
							m.openHelp("setup")
						})
					})
				})
			} else if route == "advanced" {
				surfaceCard("adv-eval-card").Style(style.Padding(16, 18), style.Gap(8)).Children(func() {
					ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
						ui.Icon(phInfo).Style(style.Width(18), style.Height(18), style.TextColor(accentInkColor))
						ui.Text(msg.RouteAdvancedTitle()).Style(style.FontWeight(style.Bold), style.FontSize(14))
					})
					ui.Text(msg.RouteAdvancedPhaseNotice()).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				})
			}
		})

		ui.Row().Style(style.Gap(10)).Children(func() {
			uiBtn("route-back-check", msg.NavBack()).OnClick(func() {
				m.goTaskSection("文件", 1)
			})
			uiPrimaryBtn("route-continue", msg.RouteContinueBtn()).OnClick(func() {
				m.goTaskSection("文件", 3)
			})
		})
	}

	sidePane := func() {
		ui.Dynamic(func() {
			if file, ok := m.selectedArchive(); ok {
				surfaceCard("route-file-side").Style(style.Padding(14, 16), style.Gap(8)).Children(func() {
					ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
						appIconBadge(file, 34)
						ui.Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
							ui.Text(valueOrUnknown(msg, file.report.DisplayName)).Style(style.FontWeight(style.Bold), style.FontSize(13))
							monoText(valueOrUnknown(msg, file.report.BundleID)).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
						})
					})
				})
			}
		})
		surfaceCard("route-help-side").Style(style.Padding(14, 16), style.Gap(6)).Children(func() {
			ui.Text(msg.ToolsSectionTitle()).Style(style.FontWeight(style.Bold), style.FontSize(13))
			ui.Text(msg.GuideStep3Note()).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			uiBtn("route-open-tools", msg.HomeOpenHelp()).OnClick(func() {
				m.openHelp("setup")
			})
		})
	}

	winSize := c.Size()
	stack := func() bool {
		w := winSize.Get().Width
		return compact || (w > 0 && w < mediumWidth)
	}
	ui.Show(stack, func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(14)).Children(func() {
			mainPane()
			sidePane()
		})
	}, func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(18), style.Align(style.Stretch)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(14)).Children(mainPane)
			ui.Column().Style(style.Width(240), style.NoShrink(true), style.Gap(14)).Children(sidePane)
		})
	})
}

func (m *Model) routePrecheckGroup(msg locales.Messages) {
	c := ui.Current()
	insetGroup("route-precheck-group", func() {
		ui.Row().Style(style.Width(style.Fill), style.Padding(12, 16), style.Gap(10), style.Align(style.Center)).Children(func() {
			ui.Text(msg.RoutePrecheckTitle()).Style(style.FontWeight(style.Bold), style.FontSize(14), style.Grow(1))
			uiBtn("route-precheck-refresh", msg.DeviceRefresh()).OnClick(func() {
				m.detectDevices()
			})
		})
		ui.Divider()

		// 1. Device + Developer Mode
		ui.Row().Style(style.Width(style.Fill), style.Padding(10, 16), style.Gap(10), style.Align(style.Center)).Children(func() {
			ui.Show(m.hasConnectedDevice, func() {
				ui.Icon(phCheckCircleFill).Style(style.Width(16), style.Height(16), style.TextColor(style.Hex("#10B981")))
				devName := func() string {
					if name := m.deviceInfo.Get().Name; name != "" {
						return name
					}
					return msg.DeviceCardTitle()
				}
				ui.Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
					ui.Text(func() string { return msg.RoutePrecheckDeviceOK(devName()) }).Key("route-precheck-device").Role(ui.RoleStatus).Style(style.FontSize(12), style.FontWeight(style.Bold))
					ui.Show(func() bool { return m.devModeKnown.Get() && !m.devModeEnabled.Get() }, func() {
						ui.Text(msg.DeviceDevModeOff()).Key("route-precheck-devmode").Style(style.FontSize(11), style.TextColor(style.Hex("#F59E0B")))
					})
				})
				ui.Show(func() bool { return m.devModeKnown.Get() && !m.devModeEnabled.Get() }, func() {
					uiBtn("route-enable-devmode", msg.DeviceDevModeEnableBtn()).OnClick(func() {
						m.triggerDeveloperMode()
					})
				})
			}, func() {
				ui.Icon(phInfo).Style(style.Width(16), style.Height(16), style.TextColor(style.Palette.TextMuted))
				ui.Text(msg.RoutePrecheckDeviceMissing()).Key("route-precheck-device").Role(ui.RoleStatus).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.Grow(1))
			})
		})
		ui.Divider()

		// 2. Apple Account status & login jump with floating return card
		ui.Dynamic(func() {
			_ = m.accountsTick.Get()
			signedIn := false
			accountEmail := ""
			teamKind := msg.AccountTeamFree()
			if m.services.Accounts != nil {
				devSess := m.services.Accounts.Developer()
				signedIn = devSess.SignedIn()
				accountEmail = devSess.Email()
				if team, ok := devSess.ActiveTeam(); ok && !team.IsFreePersonal() {
					teamKind = msg.AccountTeamPaid()
				}
			}
			ui.Row().Style(style.Width(style.Fill), style.Padding(10, 16), style.Gap(10), style.Align(style.Center)).Children(func() {
				if signedIn {
					ui.Icon(phCheckCircleFill).Style(style.Width(16), style.Height(16), style.TextColor(style.Hex("#10B981")))
					ui.Text(msg.RoutePrecheckAccountOK(accountEmail, teamKind)).Key("route-precheck-account").Role(ui.RoleStatus).Style(style.FontSize(12), style.Grow(1))
				} else {
					ui.Icon(phWarningFill).Style(style.Width(16), style.Height(16), style.TextColor(style.Hex("#F59E0B")))
					ui.Text(msg.RoutePrecheckAccountMissing()).Key("route-precheck-account").Role(ui.RoleStatus).Style(style.FontSize(12), style.Grow(1))
					uiBtn("route-signin-apple", msg.RoutePrecheckSignInBtn()).OnClick(func() {
						m.navigateToAccountForLogin("task", "文件", 2)
					})
				}
			})
		})

		// 3. Companion tools status (SideStore / LiveContainer / LocalDevVPN)
		ui.Dynamic(func() {
			if !m.hasConnectedDevice() || !m.appsQueried.Get() {
				return
			}
			route := m.installRoute.Get()
			needHost := (route == "sidestore" && m.sideStoreApp.Get() == nil && m.lcApp.Get() == nil) ||
				(route == "livecontainer" && m.lcApp.Get() == nil)
			hasVPN := m.vpnApp.Get() != nil
			ui.Divider()
			ui.Row().Style(style.Width(style.Fill), style.Padding(10, 16), style.Gap(10), style.Align(style.Center)).Children(func() {
				if !needHost && hasVPN {
					ui.Icon(phCheckCircleFill).Style(style.Width(16), style.Height(16), style.TextColor(style.Hex("#10B981")))
					ui.Text(msg.RoutePrecheckToolsReady()).Style(style.FontSize(12), style.Grow(1))
				} else {
					ui.Icon(phWarningFill).Style(style.Width(16), style.Height(16), style.TextColor(style.Hex("#F59E0B")))
					ui.Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
						if needHost {
							ui.Text(msg.RoutePrecheckToolsMissing()).Style(style.FontSize(12))
						}
						if !hasVPN {
							ui.Text(msg.RoutePrecheckVPNMissing()).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
						}
					})
					if needHost {
						if route == "livecontainer" {
							uiBtn("route-install-lcss", msg.ToolInstallLCSSBtn()).OnClick(func() {
								m.confirmToolInstall("livecontainer-sidestore")
							})
						} else {
							uiBtn("route-install-ss", msg.ToolInstallSideStoreBtn()).OnClick(func() {
								m.confirmToolInstall("sidestore")
							})
						}
					}
					if !hasVPN {
						uiBtn("route-install-vpn", msg.ToolInstallLocalDevVPNBtn()).OnClick(func() {
							c.OpenURL("https://apps.apple.com/app/localdevvpn/id6755608044")
						})
					}
				}
			})
			m.toolInstallStatusRow(msg)
		})
	})
}

func (m *Model) prepareChoiceView(msg locales.Messages, compact bool) {
	c := ui.Current()
	ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
		ui.Text(msg.PrepareTitle()).Style(style.FontSize(26), style.FontWeight(style.Bold))
		ui.Text(msg.PrepareSubtitle()).Style(style.TextColor(style.Palette.TextMuted))
	})

	mainPane := func() {
		insetGroup("prepare-choice-group", func() {
			ui.Row().Style(style.Width(style.Fill), style.Padding(16, 18), style.Gap(14), style.Align(style.Center)).Children(func() {
				ui.Icon(phCheckCircleFill).Style(style.Width(22), style.Height(22), style.TextColor(style.Hex("#10B981")))
				ui.Column().Style(style.Grow(1), style.Gap(3)).Children(func() {
					ui.Text(msg.PrepareKeepAsIsTitle()).Style(style.FontWeight(style.Bold), style.FontSize(15))
					ui.Text(msg.PrepareKeepAsIsDesc()).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				})
				uiPrimaryBtn("prepare-keep-btn", msg.PrepareKeepAsIsBtn()).OnClick(func() {
					m.prepareMode.Set("choice")
					m.goTaskSection("交接", 4)
				})
			})
			ui.Divider()
			ui.Row().Style(style.Width(style.Fill), style.Padding(16, 18), style.Gap(14), style.Align(style.Center)).Children(func() {
				ui.Icon(phWrench).Style(style.Width(22), style.Height(22), style.TextColor(accentInkColor))
				ui.Column().Style(style.Grow(1), style.Gap(3)).Children(func() {
					ui.Text(msg.PrepareEditTitle()).Style(style.FontWeight(style.Bold), style.FontSize(15))
					ui.Text(msg.PrepareEditDesc()).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				})
				uiBtn("prepare-edit-btn", msg.PrepareEditBtn()).OnClick(func() {
					m.prepareMode.Set("edit")
					m.goTaskSection("差异", 3)
				})
			})
		})

		ui.Dynamic(func() {
			if file, hasFile := m.selectedArchive(); hasFile {
				m.conflictBanner(msg, func() string { return file.report.BundleID })
			}
		})

		ui.Row().Style(style.Gap(10)).Children(func() {
			uiBtn("prepare-back-route", msg.NavBack()).OnClick(func() {
				m.goTaskSection("文件", 2)
			})
		})
	}

	sidePane := func() {
		ui.Dynamic(func() {
			if file, hasFile := m.selectedArchive(); hasFile {
				surfaceCard("prepare-orig-side").Style(style.Padding(14, 16), style.Gap(8)).Children(func() {
					ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
						appIconBadge(file, 36)
						ui.Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
							ui.Text(valueOrUnknown(msg, file.report.DisplayName)).Style(style.FontWeight(style.Bold), style.FontSize(14))
							monoText(valueOrUnknown(msg, file.report.BundleID)).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
						})
					})
				})
			}
		})
	}

	winSize := c.Size()
	stack := func() bool {
		w := winSize.Get().Width
		return compact || (w > 0 && w < mediumWidth)
	}
	ui.Show(stack, func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(14)).Children(func() {
			mainPane()
			sidePane()
		})
	}, func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(18), style.Align(style.Stretch)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(14)).Children(mainPane)
			ui.Column().Style(style.Width(240), style.NoShrink(true), style.Gap(14)).Children(sidePane)
		})
	})
}

func (m *Model) conflictBanner(msg locales.Messages, targetIDFn func() string) {
	ui.Dynamic(func() {
		if !m.appsQueried.Get() {
			ui.Row().Style(
				style.Width(style.Fill),
				style.Padding(12, 14),
				style.Gap(10),
				style.Radius(10),
				style.Background(style.Palette.Surface),
				style.BorderWidth(1),
				style.BorderColor(style.Palette.Border),
				style.Align(style.Center),
			).Children(func() {
				ui.Icon(phInfo).Style(style.Width(18), style.Height(18), style.TextColor(style.Palette.TextMuted))
				ui.Text(msg.PrepareConflictUnknown()).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.Grow(1))
				uiBtn("conflict-refresh-device", msg.DeviceRefresh()).OnClick(func() {
					m.detectDevices()
				})
			})
			return
		}
		targetID := targetIDFn()
		if match, ok := m.findInstalledConflict(targetID); ok {
			ui.Row().Style(
				style.Width(style.Fill),
				style.Padding(12, 14),
				style.Gap(10),
				style.Radius(10),
				style.Background(style.Palette.SurfaceHover),
				style.BorderWidth(1),
				style.BorderColor(style.Hex("#F59E0B")),
				style.Align(style.Center),
			).Children(func() {
				ui.Icon(phWarningFill).Style(style.Width(18), style.Height(18), style.TextColor(style.Hex("#F59E0B")))
				ui.Text(msg.PrepareConflictFound(valueOrUnknown(msg, match.Name), match.BundleID, valueOrUnknown(msg, match.Version))).Style(style.FontSize(12), style.Grow(1))
			})
			return
		}
		if targetID != "" {
			ui.Row().Style(
				style.Width(style.Fill),
				style.Padding(12, 14),
				style.Gap(10),
				style.Radius(10),
				style.Background(style.Palette.Selection),
				style.BorderWidth(1),
				style.BorderColor(style.Hex("#10B981").Alpha(0.5)),
				style.Align(style.Center),
			).Children(func() {
				ui.Icon(phCheckCircleFill).Style(style.Width(18), style.Height(18), style.TextColor(style.Hex("#10B981")))
				ui.Text(msg.PrepareConflictClear(targetID)).Style(style.FontSize(12), style.Grow(1))
			})
		}
	})
}

func (m *Model) componentSwitchList(msg locales.Messages, file archiveState) bool {
	hasExtra := false
	for _, comp := range file.report.Components {
		if comp.Kind != "app" && comp.Kind != "主应用" {
			hasExtra = true
			break
		}
	}
	if !hasExtra {
		return false
	}
	ui.Text(msg.LibraryComponentsList()).Style(style.FontSize(12), style.FontWeight(style.Bold))
	for _, comp := range file.report.Components {
		comp := comp
		if comp.Kind == "app" || comp.Kind == "主应用" {
			continue
		}
		kind := componentKindLabel(msg, comp.Kind)
		label := msg.LibraryRemoveComponent(comp.Path, kind)
		checked := ui.NewSignal(m.removePaths.Peek()[comp.Path])
		ui.Watch(func() bool { return m.removePaths.Get()[comp.Path] }, func(on, _ bool) {
			checked.Set(on)
		})
		ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Center)).Children(func() {
			sw := ui.Switch(checked, "").Key("rm-" + comp.Path).Style(style.Cursor(style.CursorPointer)).Label(label)
			sw.OnChange(func() {
				on := checked.Peek()
				m.removePaths.Update(func(mp map[string]bool) map[string]bool {
					next := make(map[string]bool, len(mp)+1)
					for k, v := range mp {
						next[k] = v
					}
					next[comp.Path] = on
					return next
				})
			})
			monoText(label).Style(style.FontSize(11), style.TextColor(style.Palette.Text), style.Grow(1))
		})
	}
	return true
}

func (m *Model) advancedDetailsBox(msg locales.Messages, file archiveState) {
	ui.Column().Style(style.Width(style.Fill), style.Padding(12, 14), style.Gap(8), style.Radius(10), style.Background(style.Palette.Background), style.BorderWidth(1), style.BorderColor(style.Palette.Border)).Children(func() {
		if file.report.SHA256 != "" {
			shortHash := file.report.SHA256
			if len(shortHash) > 24 {
				shortHash = shortHash[:24] + "…"
			}
			monoText(msg.LibrarySHA256()+": "+shortHash).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		}
		ui.Text(msg.LibraryComponentCount(len(file.report.Components))).Style(style.FontSize(12))
		ui.Text(msg.LibraryDylibCount(len(file.report.Dylibs))).Style(style.FontSize(12))

		hasExtra := m.componentSwitchList(msg, file)
		for _, comp := range file.report.Components {
			if comp.Kind == "app" || comp.Kind == "主应用" {
				kind := componentKindLabel(msg, comp.Kind)
				monoText(fmt.Sprintf("• %s (%s) — %s", comp.Path, kind, valueOrUnknown(msg, comp.BundleID))).Style(style.FontSize(11))
			}
			if len(comp.URLSchemes) > 0 {
				monoText(msg.LibraryURLSchemes(strings.Join(comp.URLSchemes, ", "))).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
			}
		}
		if !hasExtra && len(file.report.Components) > 0 {
			ui.Text(msg.LibraryComponentsEmpty()).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		}
		if len(file.report.Findings) > 0 {
			ui.Divider()
			ui.Text(msg.LibraryFindingsTitle()).Style(style.FontSize(12), style.FontWeight(style.Bold))
			for _, f := range file.report.Findings {
				ui.Textf("• [%s] %s", severityLabel(msg, f.Severity), findingDetail(msg, f)).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
			}
		}
	})
}

func (m *Model) diffView(msg locales.Messages, compact bool) {
	c := ui.Current()
	m.taskHeaderAndSteps(msg, 3)

	ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
		ui.Text(msg.DiffTitle()).Style(style.FontSize(26), style.FontWeight(style.Bold))
		ui.Text(msg.DiffSubtitle()).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
	})

	ui.DynamicOn(func() string {
		file, ok := m.selectedArchive()
		if !ok || !file.ready {
			return ""
		}
		return file.path
	}, func(path string) {
		file, ok := m.selectedArchivePeek()
		if path == "" || !ok || !file.ready {
			ui.Text(msg.DiffNoPreview()).Style(style.TextColor(style.Palette.TextMuted))
			return
		}

		origName := file.report.DisplayName
		if origName == "" {
			origName = filepath.Base(file.path)
		}
		origID := file.report.BundleID

		afterName := func() string {
			if n := m.editName.Get(); n != "" {
				return n
			}
			return origName
		}
		afterID := func() string {
			if id := m.editBundleID.Get(); id != "" {
				return id
			}
			return origID
		}
		bundleValid := func() bool {
			id := strings.TrimSpace(afterID())
			return id == "" || validBundleIDRe.MatchString(id)
		}

		leftPane := func() {
			surfaceCard("diff-meta-card").Style(style.Padding(16, 18), style.Gap(10)).Children(func() {
				ui.Text(msg.PrepareIntentTitle()).Style(style.FontWeight(style.Bold), style.FontSize(14))
				intentToIdx := func(v string) int {
					if v == "update" {
						return 0
					}
					return 1
				}
				intentIdx := ui.NewSignal(intentToIdx(m.editIntent.Peek()))
				ui.Watch(func() int { return intentToIdx(m.editIntent.Get()) }, func(v, _ int) {
					intentIdx.Set(v)
				})
				intentSeg := ui.Segmented(intentIdx,
					msg.PrepareIntentUpdate(),
					msg.PrepareIntentCopy(),
				).FillEqually().Key("edit-intent-seg").
					Style(style.Cursor(style.CursorPointer)).Label(msg.PrepareIntentTitle())
				intentSeg.OnChange(func() {
					if intentIdx.Peek() == 0 {
						m.editIntent.Set("update")
						m.editBundleID.Set(origID)
					} else {
						m.editIntent.Set("copy")
						if m.editBundleID.Peek() == origID && origID != "" {
							m.editBundleID.Set(origID + ".copy")
						}
					}
				})
				ui.Text(func() string {
					if m.editIntent.Get() == "update" {
						return msg.PrepareIntentUpdateHint()
					}
					return msg.PrepareIntentCopyHint()
				}).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))

				ui.Divider()

				ui.Text(msg.DiffMetadataTitle()).Style(style.FontWeight(style.Bold), style.FontSize(15))
				ui.Text(msg.DiffDisplayName()).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				ui.TextInput(m.editName).Placeholder(msg.DiffDisplayNamePlaceholder()).Key("edit-display-name").Style(style.Width(style.Fill)).Label(msg.DiffDisplayName())

				ui.Text(msg.DiffBundleID()).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				bundleInput := ui.TextInput(m.editBundleID).Placeholder(msg.DiffBundleIDPlaceholder()).Key("edit-bundle-id").Style(style.Width(style.Fill)).Label(msg.DiffBundleID())
				applyErrorShake(bundleInput, func() bool { return !bundleValid() })
				ui.Show(func() bool { return !bundleValid() }, func() {
					ui.Text(msg.PrepareBundleIDInvalid()).Key("bundle-id-err").Style(style.FontSize(11), style.TextColor(style.Hex("#EF4444")), feedbackBannerAttr)
				})
				ui.Text(msg.DiffLocalizedName()).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				ui.TextInput(m.editLocalizedName).Placeholder(msg.DiffLocalizedNamePlaceholder()).Key("edit-localized-name").Style(style.Width(style.Fill)).Label(msg.DiffLocalizedName())

				m.componentSwitchList(msg, file)
			})

			m.conflictBanner(msg, afterID)

			insetGroup("diff-notices-group", func() {
				ui.Row().Style(style.Width(style.Fill), style.Padding(12, 14), style.Gap(10), style.Align(style.Center)).Children(func() {
					ui.Icon(phWarningFill).Style(style.Width(18), style.Height(18), style.TextColor(style.Hex("#F59E0B")))
					ui.Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
						ui.Text(msg.DiffResignTitle()).Style(style.FontWeight(style.Bold), style.FontSize(13))
						ui.Text(msg.DiffResignDesc()).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
					})
				})
				ui.Divider()
				ui.Row().Style(style.Width(style.Fill), style.Padding(12, 14), style.Gap(10), style.Align(style.Center)).Children(func() {
					ui.Icon(phInfo).Style(style.Width(18), style.Height(18), style.TextColor(accentInkColor))
					ui.Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
						ui.Text(msg.DiffIDChangedTitle()).Style(style.FontWeight(style.Bold), style.FontSize(13))
						ui.Text(msg.DiffIDChangedDesc()).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
					})
				})
			})

			ui.Row().Style(style.Gap(10)).Children(func() {
				uiBtn("back-summary", msg.NavBack()).OnClick(func() {
					m.prepareMode.Set("choice")
					m.goTaskSection("文件", 3)
				})
				uiPrimaryBtn("export-btn", msg.DiffExportBtn()).
					Disabled(func() bool { return !bundleValid() }).
					OnClick(func() {
						m.SaveCopy()
					})
			})
			m.choiceNote(msg)
		}

		rightPane := func() {
			surfaceCard("visual-diff-card").Style(style.Padding(16, 18), style.Gap(14)).Children(func() {
				ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
					appIconBadgeHero(file, 32)
					ui.Text(msg.DiffPreviewTitle()).Style(style.FontWeight(style.Bold), style.FontSize(15))
				})
				ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Stretch)).Children(func() {
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Padding(12, 14), style.Gap(4), style.Radius(10), style.Background(style.Palette.Background), style.BorderWidth(1), style.BorderColor(style.Palette.Border)).Children(func() {
						ui.Text(msg.DiffBefore()).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
						ui.Text(origName).Style(style.FontWeight(style.Bold), style.FontSize(14))
						monoText(origID).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
					})
					ui.Row().Style(style.AlignSelf(style.Center), style.NoShrink(true)).Children(func() {
						ui.Icon(phArrowRight).Style(style.Width(18), style.Height(18), style.TextColor(style.Palette.TextMuted))
					})
					ui.Column().Style(
						style.Grow(1),
						style.MinWidth(0),
						style.Padding(12, 14),
						style.Gap(4),
						style.Radius(10),
						style.Background(style.Palette.Selection),
						style.BorderWidth(1),
						style.BorderColor(accentInkColor.Alpha(0.45)),
					).Children(func() {
						ui.Text(msg.DiffAfter()).Style(style.FontSize(11), style.TextColor(accentInkColor))
						ui.Text(afterName).Style(style.FontWeight(style.Bold), style.FontSize(14))
						monoText(afterID).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
					})
				})
			})

			surfaceCard("diff-items-card").Style(style.Padding(14, 16), style.Gap(8)).Children(func() {
				ui.Text(msg.DiffItemsTitle()).Style(style.FontWeight(style.Bold), style.FontSize(14))
				ui.Dynamic(func() {
					diff := ipa.Preview(file.report, m.currentChange())
					if len(diff.Items) == 0 {
						ui.Text(msg.DiffNoChanges()).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					}
					for _, item := range diff.Items {
						monoText(fmt.Sprintf("%s · %s: %s → %s", item.Path, diffFieldLabel(msg, item.Field), diffActionLabel(msg, item.Before), diffActionLabel(msg, item.After))).Style(style.FontSize(11))
					}
					if len(diff.Findings) > 0 {
						ui.Divider()
						ui.Text(msg.DiffFindingsTitle()).Style(style.FontSize(14), style.FontWeight(style.Bold))
						for _, finding := range diff.Findings {
							ui.Textf("[%s] %s", severityLabel(msg, finding.Severity), findingDetail(msg, finding)).Style(style.FontSize(12))
						}
					}
				})
			})
		}

		winSize := c.Size()
		stack := func() bool {
			w := winSize.Get().Width
			return compact || (w > 0 && w < mediumWidth)
		}
		ui.Show(stack, func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(14)).Children(func() {
				leftPane()
				rightPane()
			})
		}, func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(16), style.Align(style.Stretch)).Children(func() {
				ui.Column().Style(style.Width(316), style.NoShrink(true), style.Gap(14)).Children(leftPane)
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(14)).Children(rightPane)
			})
		})
	})
}
