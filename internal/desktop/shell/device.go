package shell

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"koiside/locales"
	"koiside/pkg/device"
	"koiside/pkg/installer"
	"koiside/pkg/signing"
)

func (m *Model) hasConnectedDevice() bool {
	return len(m.devices.Get()) > 0 && m.deviceErr.Get() == ""
}

func (m *Model) hasConnectedDevicePeek() bool {
	return len(m.devices.Peek()) > 0 && m.deviceErr.Peek() == ""
}

func computeSideloadedApps(apps []device.InstalledApp, side, lc *device.InstalledApp) []device.InstalledApp {
	var out []device.InstalledApp
	for _, a := range apps {
		isDev := strings.Contains(a.Signer, "Developer") || strings.Contains(a.Signer, "Development")
		sameSideStoreTeam := side != nil && side.TeamID != "" && a.TeamID == side.TeamID
		sameLCTeam := lc != nil && lc.TeamID != "" && a.TeamID == lc.TeamID
		if isDev || sameSideStoreTeam || sameLCTeam {
			out = append(out, a)
		}
	}
	return out
}

func (m *Model) sideloadedApps() []device.InstalledApp {
	if !m.appsQueried.Get() {
		return nil
	}
	return computeSideloadedApps(m.deviceApps.Get(), m.sideStoreApp.Get(), m.lcApp.Get())
}

func (m *Model) sideloadedAppsPeek() []device.InstalledApp {
	if !m.appsQueried.Peek() {
		return nil
	}
	return computeSideloadedApps(m.deviceApps.Peek(), m.sideStoreApp.Peek(), m.lcApp.Peek())
}

func (m *Model) managedRecordsMap() map[string]installer.Record {
	m.mu.Lock()
	if m.cachedManagedMap != nil && time.Since(m.managedMapCachedAt) < 250*time.Millisecond {
		cached := m.cachedManagedMap
		m.mu.Unlock()
		return cached
	}
	m.mu.Unlock()
	store := m.recordStore()
	if store == nil {
		return nil
	}
	records := store.List()
	out := make(map[string]installer.Record, len(records))
	for _, r := range records {
		out[r.InstalledID] = r
	}
	m.mu.Lock()
	m.cachedManagedMap = out
	m.managedMapCachedAt = time.Now()
	m.mu.Unlock()
	return out
}

func (m *Model) findInstalledConflict(bundleID string) (device.InstalledApp, bool) {
	id := strings.TrimSpace(bundleID)
	if id == "" || !m.appsQueried.Get() {
		return device.InstalledApp{}, false
	}
	for _, a := range m.deviceApps.Get() {
		if a.BundleID == id {
			return a, true
		}
		if a.TeamID != "" && a.BundleID == id+"."+a.TeamID {
			return a, true
		}
	}
	return device.InstalledApp{}, false
}

func (m *Model) findInstalledLCApp(bundleID string) (device.LiveContainerApp, bool) {
	id := strings.TrimSpace(bundleID)
	if id == "" {
		return device.LiveContainerApp{}, false
	}
	for _, a := range m.lcApps.Get() {
		if strings.EqualFold(a.BundleID, id) {
			return a, true
		}
	}
	return device.LiveContainerApp{}, false
}

// RefreshDevices runs a read-only usbmuxd/lockdown/installation_proxy probe asynchronously.
func (m *Model) RefreshDevices() {
	m.detectDevices()
}

// StartDeviceWatch subscribes to usbmuxd attach/detach events and refreshes device state automatically.
func (m *Model) StartDeviceWatch(ctx context.Context) {
	if ctx == nil {
		return
	}
	go func() {
		var timer *time.Timer
		trigger := make(chan struct{}, 1)
		go func() {
			for {
				select {
				case <-ctx.Done():
					if timer != nil {
						timer.Stop()
					}
					return
				case <-trigger:
					if timer != nil {
						timer.Stop()
					}
					timer = time.AfterFunc(250*time.Millisecond, func() {
						if ctx.Err() == nil {
							m.onUI(func() {
								m.detectDevices()
							})
						}
					})
				}
			}
		}()
		device.Watch(ctx, func() {
			select {
			case trigger <- struct{}{}:
			default:
			}
		})
	}()
}

func (m *Model) detectDevices() {
	if m.deviceProbing.Peek() {
		return
	}
	m.deviceProbing.Set(true)
	m.addLog("device probe started")
	go func() {
		snap, err := device.ProbeFirst(nil)
		m.onUI(func() {
			m.deviceProbing.Set(false)
			m.SetSnapshot(snap, err)
		})
	}()
}

// SetSnapshot updates the UI state from a read-only device.ProbeFirst result.
func (m *Model) SetSnapshot(snap device.Snapshot, err error) {
	if err != nil {
		m.devices.Set(nil)
		m.deviceErr.Set(err.Error())
		m.deviceInfo.Set(device.Info{})
		m.deviceApps.Set(nil)
		m.appsQueried.Set(false)
		m.sideStoreApp.Set(nil)
		m.sideStoreEmbedded.Set(false)
		m.vpnApp.Set(nil)
		m.lcApp.Set(nil)
		m.lcApps.Set(nil)
		m.latestSideStoreLog.Set(nil)
		m.sideStoreDocs.Set(nil)
		m.sideStoreTree.Set(nil)
		m.docsBundleID.Set("")
		m.usbVerified.Set(false)
		m.devModeKnown.Set(false)
		m.devModeEnabled.Set(false)
		m.sessionErr.Set(nil)
		m.mu.Lock()
		m.transferrer = nil
		m.mu.Unlock()
	} else if snap.Device.ID == 0 && snap.Device.UDID == "" {
		m.devices.Set(nil)
		m.deviceErr.Set("")
		m.deviceInfo.Set(device.Info{})
		m.deviceApps.Set(nil)
		m.appsQueried.Set(false)
		m.sideStoreApp.Set(nil)
		m.sideStoreEmbedded.Set(false)
		m.vpnApp.Set(nil)
		m.lcApp.Set(nil)
		m.lcApps.Set(nil)
		m.latestSideStoreLog.Set(nil)
		m.sideStoreDocs.Set(nil)
		m.sideStoreTree.Set(nil)
		m.docsBundleID.Set("")
		m.usbVerified.Set(false)
		m.devModeKnown.Set(false)
		m.devModeEnabled.Set(false)
		m.sessionErr.Set(nil)
		m.mu.Lock()
		m.transferrer = nil
		m.mu.Unlock()
	} else {
		m.devices.Set([]device.Device{snap.Device})
		m.deviceErr.Set("")
		m.deviceInfo.Set(snap.Info)
		m.deviceApps.Set(append([]device.InstalledApp(nil), snap.Apps...))
		m.appsQueried.Set(snap.SessionErr == nil && len(snap.Apps) > 0)
		m.sideStoreApp.Set(snap.SideStore)
		embedded := snap.SideStoreEmbedded
		if !embedded && snap.SideStore == nil && snap.LiveContainer != nil {
			if snap.LatestSideStoreLog != nil {
				embedded = true
			} else {
				for _, node := range snap.SideStoreTree {
					if node.IsDir && strings.EqualFold(node.Name, "SideStore") {
						embedded = true
						break
					}
				}
			}
		}
		m.sideStoreEmbedded.Set(embedded)
		m.vpnApp.Set(snap.LocalDevVPN)
		m.lcApp.Set(snap.LiveContainer)
		m.lcApps.Set(append([]device.LiveContainerApp(nil), snap.LiveContainerApps...))
		m.latestSideStoreLog.Set(snap.LatestSideStoreLog)
		m.sideStoreDocs.Set(append([]string(nil), snap.SideStoreDocs...))
		m.sideStoreTree.Set(append([]device.DocEntry(nil), snap.SideStoreTree...))
		bundleID := snap.DocsBundleID
		if bundleID == "" {
			if snap.SideStore != nil {
				bundleID = snap.SideStore.BundleID
			} else if snap.LiveContainer != nil {
				bundleID = snap.LiveContainer.BundleID
			}
		}
		m.docsBundleID.Set(bundleID)
		m.usbVerified.Set(snap.USBVerified)
		m.devModeKnown.Set(snap.DeveloperModeKnown)
		m.devModeEnabled.Set(snap.DeveloperModeEnabled)
		m.sessionErr.Set(snap.SessionErr)
		var tr Transferrer
		if snap.USBVerified && snap.SideStore != nil {
			tr = device.USBTransfer{
				DeviceID: snap.Device.ID,
				UDID:     snap.Device.UDID,
				BundleID: snap.SideStore.BundleID,
			}
		} else if snap.USBVerified && snap.LiveContainer != nil {
			tr = device.USBTransfer{
				DeviceID: snap.Device.ID,
				UDID:     snap.Device.UDID,
				BundleID: snap.LiveContainer.BundleID,
			}
		}
		m.mu.Lock()
		m.transferrer = tr
		m.mu.Unlock()
	}

	if err != nil {
		m.addLog("device probe error")
	} else if snap.Device.ID == 0 {
		m.addLog("device disconnected")
	} else {
		m.addLog("device snapshot updated")
	}
}

func (m *Model) deviceStatusText(msg locales.Messages) string {
	if m.deviceErr.Get() != "" {
		return msg.DeviceQueryFailed()
	}
	devs := m.devices.Get()
	if len(devs) == 0 {
		return msg.DeviceDisconnected()
	}
	for _, item := range devs {
		if item.ConnectionType == "USB" {
			return msg.DeviceConnectedUSB()
		}
	}
	return msg.DeviceConnectedUnknown()
}

func (m *Model) sideStoreSummaryText(msg locales.Messages) string {
	if !m.appsQueried.Get() {
		return msg.DeviceSideStoreSummary()
	}
	if m.sideStoreApp.Get() != nil {
		return msg.DeviceSideStoreDetected()
	}
	if m.sideStoreEmbedded.Get() {
		return msg.DeviceSideStoreEmbedded()
	}
	return msg.DeviceSideStoreNotDetected()
}

// SetDevices replaces the discovered device state. Missing fields stay unknown.
func (m *Model) SetDevices(devices []device.Device, err error) {
	m.devices.Set(append([]device.Device(nil), devices...))
	if err != nil {
		m.deviceErr.Set(err.Error())
		m.addLog("device query error")
	} else {
		m.deviceErr.Set("")
		m.addLog("device list updated")
	}
}

// Transferrer supplies the USB document handoff. Tests use a fake.
type Transferrer interface {
	PutIPA(source string) (device.Transfer, error)
}

// SetTransfer records a verified handoff. An error stays a transfer failure.
func (m *Model) SetTransfer(source string, transfer device.Transfer, err error) {
	m.transferring.Set(false)
	if err != nil {
		m.transferState.Set("failed")
		m.transferErr.Set(err.Error())
		m.transfer.Set("交接失败")
		m.addLog("transfer failed: " + filepath.Base(source))
	} else {
		m.transferState.Set("done")
		m.transferErr.Set("")
		m.transfer.Set("文件已传送，尚未安装")
		m.addLog("transfer verified: " + filepath.Base(transfer.Path))
	}
}

func (m *Model) transferStatusText(msg locales.Messages) string {
	state := m.transferState.Get()
	legacy := m.transfer.Get()
	inProgress := m.transferring.Get()
	errDetail := m.transferErr.Get()
	if inProgress {
		return msg.TransferInProgress()
	}
	if state == "" {
		switch legacy {
		case "文件已传送，尚未安装":
			state = "done"
		case "交接失败":
			state = "failed"
		}
	}
	switch state {
	case "done":
		return msg.TransferStatusPrefix(msg.TransferDoneNotInstalled())
	case "failed":
		if errDetail != "" {
			return msg.TransferErrorDetail(friendlyError(msg, errDetail))
		}
		return msg.TransferStatusPrefix(msg.TransferFailed())
	default:
		return msg.TransferNotStarted()
	}
}

func (m *Model) handoffSelected() {
	if m.transferring.Peek() {
		return
	}
	m.mu.Lock()
	tr := m.transferrer
	m.mu.Unlock()
	file, ok := m.selectedArchivePeek()
	if !ok || file.err != "" || tr == nil {
		m.SetTransfer("", device.Transfer{}, device.ErrUnavailable)
		return
	}
	targetPath := m.effectiveArchivePathPeek(file)
	if m.win == nil {
		if prepared, prepErr := m.ensurePreparedArchivePath(file); prepErr == nil && prepared != "" {
			targetPath = prepared
		}
		result, err := tr.PutIPA(targetPath)
		m.SetTransfer(targetPath, result, err)
		return
	}
	exp := m.exportedPath.Peek()
	editMode := m.prepareMode.Peek() == "edit"
	change := m.currentChangePeek()

	m.transferring.Set(true)
	m.transferErr.Set("")
	go func() {
		prepared, prepErr := prepareArchiveSync(file, exp, editMode, change)
		if prepErr != nil {
			m.onUI(func() {
				m.SetTransfer(targetPath, device.Transfer{}, prepErr)
			})
			return
		}
		if prepared != "" {
			targetPath = prepared
		}
		result, err := tr.PutIPA(targetPath)
		m.onUI(func() {
			if prepared != "" && prepared != file.path && prepared != exp {
				m.exportedPath.Set(prepared)
				m.exportMsg.Set(m.msgPeek().DiffExportSuccess(prepared))
			}
			m.SetTransfer(targetPath, result, err)
		})
	}()
}

func (m *Model) filteredDeviceApps() []device.InstalledApp {
	sideloaded := m.sideloadedApps()
	managedMap := m.managedRecordsMap()
	return m.filterDeviceAppsWith(sideloaded, managedMap)
}

func (m *Model) filterDeviceAppsWith(sideloaded []device.InstalledApp, managedMap map[string]installer.Record) []device.InstalledApp {
	all := m.deviceApps.Get()
	filter := m.appFilter.Get()
	q := strings.ToLower(strings.TrimSpace(m.appQuery.Get()))

	source := all
	switch filter {
	case 2:
		var managed []device.InstalledApp
		for _, a := range sideloaded {
			if _, ok := managedMap[a.BundleID]; ok {
				managed = append(managed, a)
			}
		}
		source = managed
	case 1:
		source = sideloaded
	}
	if q == "" {
		return source
	}
	var out []device.InstalledApp
	for _, a := range source {
		if strings.Contains(strings.ToLower(a.Name), q) ||
			strings.Contains(strings.ToLower(a.BundleID), q) ||
			strings.Contains(strings.ToLower(a.TeamID), q) ||
			strings.Contains(strings.ToLower(a.Signer), q) {
			out = append(out, a)
		}
	}
	return out
}

func (m *Model) docTreeView(msg locales.Messages, entries []device.DocEntry, depth int) {
	for _, entry := range entries {
		entry := entry
		indent := float32(18 + depth*18)
		if entry.IsDir {
			open := func() bool { return m.docTreeOpen.Has(entry.Path) }
			row := ui.ButtonBase().Key("doc-dir-"+entry.Path).Style(
				s.Width(s.Fill),
				s.Padding(8, 18, 8, indent),
				s.Background(s.Palette.Surface),
				s.Hover(s.Background(s.Palette.SurfaceHover)),
				s.Cursor(s.CursorPointer),
				pressPoseAttr(0.992),
			).Label(entry.Name)
			row.Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Icon(phCaretRight).Key("doc-chev-"+entry.Path).Style(
						s.Width(13),
						s.Height(13),
						s.TextColor(s.Palette.TextMuted),
						s.Rotate(func() float32 {
							if open() {
								return 90
							}
							return 0
						}),
						ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true}),
					)
					ui.Icon(phFolderFill).Style(s.Width(15), s.Height(15), s.TextColor(accentInkColor))
					ui.Text(entry.Name).Style(s.FontWeight(s.Bold), s.FontSize(12), s.Grow(1))
					ui.Text(msg.DeviceDocsItemsCount(len(entry.Children))).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				})
			})
			row.OnClick(func() {
				m.docTreeOpen.Toggle(entry.Path)
			})
			ui.Column().Key("doc-branch-"+entry.Path).Style(s.Width(s.Fill), s.Overflow(s.Clip), ui.Animate(heightTransition)).Children(func() {
				ui.Show(open, func() {
					if len(entry.Children) == 0 {
						ui.Row().Style(s.Width(s.Fill), s.Padding(6, 18, 6, indent+22)).Children(func() {
							ui.Text(msg.DeviceDocsEmpty()).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						})
					} else {
						m.docTreeView(msg, entry.Children, depth+1)
					}
				})
			})
			continue
		}

		icon := phFileText
		if strings.HasSuffix(strings.ToLower(entry.Name), ".ipa") {
			icon = phFileArchive
		}
		ui.Row().Key("doc-file-"+entry.Path).Style(s.Width(s.Fill), s.Padding(7, 18, 7, indent+18), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Icon(icon).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.TextMuted))
			monoText(entry.Name).Style(s.FontSize(12), s.Grow(1))
			monoText(formatBytes(entry.Size)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			ui.Show(func() bool { return isDeletableDocFile(entry.Path, entry.Name) && m.docsBundleID.Get() != "" }, func() {
				delDisabled := func() bool { return m.docDeleting.Get() == entry.Path || !m.hasConnectedDevice() }
				delTip := func() string {
					if !m.hasConnectedDevice() {
						return msg.ToolInstallNeedDevice()
					}
					return ""
				}
				uiBtnWithTip("doc-del-"+entry.Path, msg.DeviceDocDeleteBtn(), delDisabled, delTip).OnClick(func() {
					m.deleteDeviceDoc(entry.Path, entry.Name)
				})
			})
		})
	}
}

func isDeletableDocFile(_, name string) bool {
	low := strings.ToLower(name)
	return strings.HasSuffix(low, ".ipa") || strings.HasSuffix(low, ".partial")
}

func (m *Model) deleteDeviceDoc(remotePath, name string) {
	devs := m.devices.Peek()
	bundleID := m.docsBundleID.Peek()
	if len(devs) == 0 || bundleID == "" || m.docDeleting.Peek() != "" {
		return
	}
	dev := devs[0]
	m.docDeleting.Set(remotePath)
	m.docDeleteErr.Set("")
	m.docDeleteMsg.Set("")
	go func() {
		err := device.RemoveDocPath(nil, dev.ID, dev.UDID, bundleID, remotePath)
		if err == nil {
			m.addLog("deleted device doc: " + remotePath)
		}
		m.onUI(func() {
			curMsg := m.msgPeek()
			m.docDeleting.Set("")
			if err != nil {
				m.docDeleteErr.Set(err.Error())
			} else {
				m.docDeleteMsg.Set(curMsg.DeviceDocDeleted(name))
				m.detectDevices()
			}
		})
	}()
}

func (m *Model) transferIPAPathToDevice(targetPath string) {
	m.mu.Lock()
	tr := m.transferrer
	m.mu.Unlock()
	if m.transferring.Peek() || tr == nil || targetPath == "" {
		return
	}
	if m.win == nil {
		result, err := tr.PutIPA(targetPath)
		m.SetTransfer(targetPath, result, err)
		m.detectDevices()
		return
	}
	m.transferring.Set(true)
	m.transferErr.Set("")
	go func() {
		result, err := tr.PutIPA(targetPath)
		m.onUI(func() {
			m.SetTransfer(targetPath, result, err)
			m.detectDevices()
		})
	}()
}

func (m *Model) pickIPAToDevice() {
	if m.win == nil {
		return
	}
	win := m.win
	title := m.msgPeek().DeviceDocsImportIPABtn()
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:   win,
			Title:    title,
			Filters:  []mygo.FileFilter{{Name: "iOS App", Extensions: []string{"ipa"}}},
			Multiple: false,
		})
		if err == nil && len(paths) > 0 {
			win.Update(func() {
				m.transferIPAPathToDevice(paths[0])
			})
		}
	}()
}

func (m *Model) deviceView(msg locales.Messages) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		ui.Text(msg.DeviceTitle()).Style(s.FontSize(26), s.FontWeight(s.Bold))
		ui.Text(msg.DeviceSubtitle()).Style(s.TextColor(s.Palette.TextMuted))
	})

	ui.Show(func() bool { return !m.hasConnectedDevice() }, func() {
		surfaceCard("device-disconnected-card").Style(
			s.Padding(26, 24),
			s.Gap(12),
			s.Align(s.Center),
			ui.Animate(sharedCardTransition("device", "primary")),
		).Children(func() {
			ui.Image(phDeviceSlashDuotone).Style(s.Width(56), s.Height(56), s.TextColor(s.Palette.TextMuted))
			ui.Text(msg.DeviceDisconnectedTitle()).Style(s.FontSize(18), s.FontWeight(s.Bold))
			ui.Text(func() string { return m.deviceStatusText(msg) }).Key("device-page-status").Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			ui.Text(msg.DeviceNoIPhoneHint()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.Row().Style(s.Gap(10)).Children(func() {
				uiPrimaryBtn("device-refresh", msg.DeviceRefresh()).OnClick(func() {
					m.detectDevices()
				})
				uiBtn("device-work-offline", msg.DeviceWorkOffline()).OnClick(func() {
					m.goTaskSection("文件", 1)
				})
				uiBtn("device-connect-help", msg.NeedHelp()).OnClick(func() {
					m.openHelp("connect")
				})
			})
		})
	}, func() {
		surfaceCard("device-main-card").Style(
			s.Padding(18, 20),
			ui.Animate(sharedCardTransition("device", "primary")),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Center)).Children(func() {
				ui.Image(phoneBadgeSVG).Style(s.Width(32), s.Height(54))
				ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
					title := func() string {
						if name := m.deviceInfo.Get().Name; name != "" {
							return name
						}
						return msg.DeviceCardTitle()
					}
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Text(title).Style(s.FontWeight(s.Bold), s.FontSize(18))
						ui.Row().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(s.Hex("#10B981")))
					})
					ui.Text(func() string { return m.deviceStatusText(msg) }).Key("device-page-status").Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted))
					monoText(func() string {
						conn := ""
						if devs := m.devices.Get(); len(devs) > 0 {
							conn = devs[0].ConnectionType
						}
						return msg.DeviceConnectionType(valueOrUnknown(msg, conn))
					}).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					ui.Show(func() bool {
						info := m.deviceInfo.Get()
						return info.Type != "" || info.Version != ""
					}, func() {
						monoText(func() string {
							info := m.deviceInfo.Get()
							ver := valueOrUnknown(msg, info.Version)
							if info.Build != "" {
								ver += " (" + info.Build + ")"
							}
							return msg.DeviceModelVersion(valueOrUnknown(msg, info.Type), ver)
						}).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					})
					devModeLabel := func() string {
						if !m.devModeKnown.Get() {
							return msg.DeviceDevModeUnknown()
						}
						if m.devModeEnabled.Get() {
							return msg.DeviceDevModeOn()
						}
						return msg.DeviceDevModeOff()
					}
					devModeColor := func() s.Color {
						if !m.devModeKnown.Get() {
							return s.Palette.TextMuted
						}
						if m.devModeEnabled.Get() {
							return s.Hex("#10B981")
						}
						return s.Hex("#F59E0B")
					}
					ui.Text(devModeLabel).Key("device-devmode-status").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(devModeColor))
					ui.Show(func() bool { return m.devModeErr.Get() != "" }, func() {
						ui.Text(func() string { return msg.DeviceDevModeFailed(friendlyError(msg, m.devModeErr.Get())) }).Style(s.FontSize(11), s.TextColor(s.Hex("#EF4444")))
					}, func() {
						ui.Show(func() bool { return m.devModeMsg.Get() != "" }, func() {
							ui.Text(m.devModeMsg).Style(s.FontSize(11), s.TextColor(accentInkColor))
						})
					})
					ui.Show(func() bool { return m.sessionErr.Get() != nil }, func() {
						ui.Text(func() string {
							sErr := m.sessionErr.Get()
							if sErr == nil {
								return ""
							}
							hint := sErr.Error()
							if errors.Is(sErr, device.ErrLocked) {
								hint = msg.DeviceSessionLocked()
							} else if errors.Is(sErr, device.ErrUntrusted) {
								hint = msg.DeviceSessionUntrusted()
							}
							return friendlyError(msg, hint)
						}).Style(s.FontSize(12), s.TextColor(s.Hex("#F59E0B")))
					})
				})
				ui.Column().Style(s.Gap(6), s.Align(s.End)).Children(func() {
					uiBtn("device-refresh", msg.DeviceRefresh()).OnClick(func() {
						m.detectDevices()
					})
					ui.Show(func() bool { return !m.devModeKnown.Get() || !m.devModeEnabled.Get() }, func() {
						uiBtn("device-enable-devmode", msg.DeviceDevModeEnableBtn()).OnClick(func() {
							m.triggerDeveloperMode()
						})
					})
				})
			})
		})
	})

	ui.Row().Key("device-tabs-row").Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Segmented(m.deviceTab,
			msg.DeviceTabEnvironment(),
			msg.DeviceTabApps(),
			msg.DeviceTabDocs(),
		).Key("device-sub-tab").
			Style(s.Cursor(s.CursorPointer)).Label(msg.DeviceTitle())
	})

	ui.DynamicOn(m.deviceTab.Get, func(tab int) {
		switch tab {
		case 1:
			m.renderDeviceApps(msg)
		case 2:
			m.renderDeviceDocs(msg)
		default:
			m.renderDeviceEnvironment(msg)
		}
	})
}

func (m *Model) renderDeviceEnvironment(msg locales.Messages) {
	c := ui.Current()
	toolStatusText := func(app *device.InstalledApp) string {
		if !m.appsQueried.Get() {
			return msg.DeviceSideStoreStatusUnknown()
		}
		if app != nil {
			return msg.DeviceToolDetected(valueOrUnknown(msg, app.Version))
		}
		return msg.DeviceToolNotDetected()
	}

	winSize := c.Size()
	stackToolRow := func() bool {
		w := winSize.Get().Width
		return w > 0 && w < mediumWidth
	}

	insetGroup("device-sidestore-group", func() {
		renderSSInfo := func() {
			ui.Row().Style(
				s.Width(40),
				s.Height(40),
				s.Radius(10),
				s.Background(s.Palette.Accent),
				s.NoShrink(true),
				s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: s.RGBA(255, 255, 255, 0.22), Inset: true}),
				s.Align(s.Center),
				s.Justify(s.Center),
			).Children(func() {
				ui.Icon(phLightningFill).Style(s.Width(20), s.Height(20), s.TextColor(s.Hex("#FFFFFF")))
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(msg.DeviceSideStoreCardTitle()).Style(s.FontWeight(s.Bold), s.FontSize(15))
					ui.Text(func() string {
						ss := m.sideStoreApp.Get()
						if m.appsQueried.Get() && ss == nil && m.sideStoreEmbedded.Get() {
							return msg.DeviceToolEmbeddedInLC()
						}
						return toolStatusText(ss)
					}).Key("device-sidestore-status").Role(ui.RoleStatus).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				})
				ui.Dynamic(func() {
					if ss := m.sideStoreApp.Get(); ss != nil {
						monoText(msg.LibraryBundleID()+": "+ss.BundleID).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					} else if lc := m.lcApp.Get(); m.sideStoreEmbedded.Get() && lc != nil {
						monoText(msg.LibraryBundleID()+": "+lc.BundleID).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					}
				})
				ui.Show(m.usbVerified, func() {
					ui.Text(msg.DeviceSideStoreUSBReady()).Style(s.FontSize(12), s.TextColor(accentInkColor))
				}, func() {
					ui.Text(msg.DeviceSideStoreDesc()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				})
				ui.Dynamic(func() {
					latestLog := m.latestSideStoreLog.Get()
					if latestLog != nil && latestLog.Operation != "" {
						st := latestLog.Status
						if st == "" {
							st = "unknown"
						}
						monoText(msg.DeviceLatestSideStoreLog(latestLog.Operation, st, latestLog.File)).Role(ui.RoleStatus).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					}
				})
			})
		}
		renderSSActions := func() {
			ui.Row().Style(s.Wrap(true), s.Gap(8)).Children(func() {
				m.deviceBtn(msg, "install-sidestore-btn", msg.ToolInstallSideStoreBtn(), false, false).OnClick(func() {
					m.confirmToolInstall(installer.TargetSideStore)
				})
				uiBtn("sidestore-guide", msg.DeviceViewToolGuide()).OnClick(func() {
					m.openHelp("setup")
				})
			})
		}
		ui.Show(stackToolRow, func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(14, 16), s.Gap(10)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Start)).Children(renderSSInfo)
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(renderSSActions)
			})
		}, func() {
			ui.Row().Style(s.Width(s.Fill), s.Padding(16, 18), s.Gap(14), s.Align(s.Center)).Children(func() {
				renderSSInfo()
				renderSSActions()
			})
		})
		ui.Divider()
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Padding(10, 18), s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Grow(1), s.MinWidth(180)).Children(func() {
				ui.Icon(phShieldFill).Style(s.Width(15), s.Height(15), s.TextColor(s.Hex("#0284C7")))
				ui.Text("LocalDevVPN").Style(s.FontWeight(s.Bold), s.FontSize(12))
				ui.Text(func() string { return toolStatusText(m.vpnApp.Get()) }).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
			uiBtn("device-localdevvpn-appstore", msg.ToolInstallLocalDevVPNBtn()).OnClick(func() {
				c.OpenURL("https://apps.apple.com/app/localdevvpn/id6755608044")
			})
		})
		ui.Divider()
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Padding(10, 18), s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Grow(1), s.MinWidth(180)).Children(func() {
				ui.Icon(phCubeFill).Style(s.Width(15), s.Height(15), s.TextColor(s.Hex("#0D9488")))
				ui.Text("LiveContainer").Style(s.FontWeight(s.Bold), s.FontSize(12))
				ui.Text(func() string { return toolStatusText(m.lcApp.Get()) }).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
			ui.Row().Style(s.Wrap(true), s.Gap(8)).Children(func() {
				m.deviceBtn(msg, "install-lcss-btn", msg.ToolInstallLCSSBtn(), false, false).OnClick(func() {
					m.confirmToolInstall(installer.TargetLiveContainerLCSS)
				})
				m.deviceBtn(msg, "install-lc-btn", msg.ToolInstallLCBtn(), false, false).OnClick(func() {
					m.confirmToolInstall(installer.TargetLiveContainerOnly)
				})
			})
		})
		m.toolInstallStatusRow(msg)
	})

	insetGroup("device-pairing-group", func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(14, 18), s.Gap(10)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Icon(phKey).Style(s.Width(18), s.Height(18), s.TextColor(accentInkColor))
				ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
					ui.Text(msg.PairingSectionTitle()).Style(s.FontWeight(s.Bold), s.FontSize(14))
					ui.Text(msg.PairingSectionDesc()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				})
				m.deviceBtn(msg, "device-pairing-export", msg.PairingExportBtn(), false, false).OnClick(func() {
					m.exportPairingToFile()
				})
				m.deviceBtn(msg, "device-pairing-place", msg.PairingOneClickBtn(), false, m.pairingBusy).OnClick(func() {
					m.placePairingToAll()
				})
			})
			ui.Show(m.pairingBusy, func() {
				ui.Spinner().Label(msg.PairingOneClickBtn())
			}, func() {
				ui.Show(func() bool { return m.pairingErr.Get() != "" }, func() {
					ui.Text(func() string { return msg.PairingWriteFailed(friendlyError(msg, m.pairingErr.Get())) }).Style(s.FontSize(11), s.TextColor(s.Hex("#EF4444")))
				}, func() {
					ui.Show(func() bool { return m.pairingMsg.Get() != "" }, func() {
						ui.Text(m.pairingMsg).Style(s.FontSize(11), s.TextColor(s.Hex("#10B981")))
					})
				})
			})
		})
	})
}

func (m *Model) renderDeviceApps(msg locales.Messages) {
	insetGroup("device-installed-apps-group", func() {
		ui.Dynamic(func() {
			queried := m.appsQueried.Get()
			sideloaded := m.sideloadedApps()
			managedMap := m.managedRecordsMap()
			allApps := m.deviceApps.Get()
			ui.Column().Style(s.Width(s.Fill), s.Padding(16, 18), s.Gap(8)).Children(func() {
				ui.Text(msg.DeviceInstalledAppsTitle()).Style(s.FontWeight(s.Bold), s.FontSize(15))
				ui.Text(msg.DeviceInstalledAppsDesc()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				if !queried {
					ui.Text(msg.DeviceInstalledAppsEmpty()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				} else {
					var managedRecords []installer.Record
					for _, a := range sideloaded {
						if rec, ok := managedMap[a.BundleID]; ok {
							managedRecords = append(managedRecords, rec)
						}
					}
					ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
						ui.Text(msg.DeviceAppsSummary(len(allApps), len(sideloaded))).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(accentInkColor), s.Grow(1))
						if len(managedRecords) > 0 {
							recs := managedRecords
							m.deviceBtn(msg, "renew-all-btn", msg.DeviceAppsRenewAllBtn(len(recs)), false, m.toolInstalling).OnClick(func() {
								m.renewAllManagedProfiles(recs)
							})
						}
					})
					ui.Show(func() bool {
						return m.toolInstalling.Get() || m.toolInstallMsg.Get() != "" || m.toolInstallErr.Get() != ""
					}, func() {
						ui.Column().Key("device-apps-renew-status").Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
							localizedStage := func() string { return progressStageLabel(msg, m.toolInstallMsg.Get()) }
							ui.Show(m.toolInstalling, func() {
								deliveryProgress("apps-renew-progress", localizedStage, func() float64 {
									return float64(m.toolInstallPct.Get()) / 100
								}, func() bool { return false }).Style(s.Width(s.Fill))
								ui.Text(func() string {
									return msg.ToolInstallRunning(localizedStage(), m.toolInstallPct.Get())
								}).Style(s.FontSize(11), s.TextColor(accentInkColor))
							}, func() {
								ui.Show(func() bool { return m.toolInstallErr.Get() != "" }, func() {
									ui.Text(func() string { return msg.ToolInstallFailed(friendlyError(msg, m.toolInstallErr.Get())) }).Key("apps-renew-err").Role(ui.RoleStatus).Style(s.FontSize(11), s.TextColor(s.Hex("#EF4444")))
								}, func() {
									ui.Show(func() bool { return m.toolInstallMsg.Get() != "" }, func() {
										ui.Text(localizedStage).Key("apps-renew-done").Role(ui.RoleStatus).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(successInkColor))
									})
								})
							})
						})
					})
					ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
						ui.Row().Style(s.Grow(1), s.Gap(8), s.Align(s.Center), s.Padding(0, 10, 0, 0)).Children(func() {
							ui.Icon(phSearch).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.TextMuted))
							ui.TextInput(m.appQuery).
								Placeholder(msg.DeviceAppsSearchPlaceholder()).Key("device-app-search").
								Style(s.Width(s.Fill)).Label(msg.DeviceAppsSearchPlaceholder())
						})
						ui.Segmented(m.appFilter,
							msg.DeviceAppsFilterAll(len(allApps)),
							msg.DeviceAppsFilterSideloaded(len(sideloaded)),
							msg.DeviceAppsFilterManaged(len(managedRecords)),
						).Key("device-app-filter").
							Style(s.Cursor(s.CursorPointer)).Label(msg.DeviceInstalledAppsTitle())
					})
				}
			})
			if !queried {
				return
			}
			ui.Dynamic(func() {
				shown := m.filterDeviceAppsWith(sideloaded, managedMap)
				ui.Divider()
				if len(shown) == 0 {
					ui.Row().Style(s.Width(s.Fill), s.Padding(14, 18)).Children(func() {
						ui.Text(msg.DeviceAppsNoMatch()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					})
					return
				}
				now := time.Now().UTC()
				ui.ScrollView().Key("device-apps-scroll").Style(s.Width(s.Fill), s.MaxHeight(360)).Children(func() {
					for idx, a := range shown {
						a := a
						if idx > 0 {
							ui.Divider()
						}
						rec, isManaged := managedMap[a.BundleID]
						ui.Row().Key(fmt.Sprintf("app-row-%d-%s", idx, a.BundleID)).Style(s.Width(s.Fill), s.Padding(10, 18), s.Align(s.Center), s.Gap(10)).Children(func() {
							ui.Column().Style(s.Width(156), s.Gap(1)).Children(func() {
								ui.Text(valueOrUnknown(msg, a.Name)).Style(s.FontWeight(s.Bold), s.FontSize(12), s.SingleLine(true))
								if a.TeamID != "" {
									monoText("Team "+a.TeamID).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
								}
							})
							monoText(a.BundleID).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Grow(1))
							if isManaged && !rec.ProfileExpiry.IsZero() {
								if rec.ProfileExpiry.Before(now) {
									ui.Text(msg.DeviceAppsExpired()).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Hex("#EF4444")))
								} else {
									rem := rec.ProfileExpiry.Sub(now)
									days := int(rem.Hours() / 24)
									hours := int(rem.Hours()) % 24
									text := msg.DeviceAppsDaysLeft(days)
									if days == 0 {
										text = msg.DeviceAppsHoursLeft(hours)
									}
									col := successInkColor
									if days <= 1 {
										col = s.Hex("#F59E0B")
									}
									ui.Text(text).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(col))
								}
								uiBtn(fmt.Sprintf("renew-btn-%s", a.BundleID), msg.DeviceAppsRenewBtn()).OnClick(func() {
									m.renewAppProfile(rec)
								})
							} else {
								monoText(valueOrUnknown(msg, a.Version)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
							}
						})
					}
				})
			})
		})
	})
}

func (m *Model) renderDeviceDocs(msg locales.Messages) {
	insetGroup("device-docs-group", func() {
		countFn := func() int {
			if n := len(m.sideStoreTree.Get()); n > 0 {
				return n
			}
			return len(m.sideStoreDocs.Get())
		}
		docsTitle := func() string {
			if ss := m.sideStoreApp.Get(); ss == nil {
				if lc := m.lcApp.Get(); lc != nil && m.docsBundleID.Get() == lc.BundleID {
					return msg.DeviceLCDocsTitle()
				}
			}
			return msg.DeviceDocsTitle()
		}
		ui.Row().Style(s.Width(s.Fill), s.Padding(14, 18), s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Icon(phFolderOpen).Style(s.Width(18), s.Height(18), s.TextColor(accentInkColor))
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				ui.Text(docsTitle).Style(s.FontWeight(s.Bold), s.FontSize(14))
				ui.Show(func() bool { return m.docDeleteErr.Get() != "" }, func() {
					ui.Text(func() string { return friendlyError(msg, m.docDeleteErr.Get()) }).Style(s.FontSize(11), s.TextColor(s.Hex("#EF4444")))
				}, func() {
					ui.Show(func() bool { return m.docDeleteMsg.Get() != "" }, func() {
						ui.Text(m.docDeleteMsg).Style(s.FontSize(11), s.TextColor(s.Hex("#10B981")))
					})
				})
			})
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text(func() string { return msg.DeviceDocsItemsCount(countFn()) }).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				noDev := func() bool { return !m.hasConnectedDevice() }
				devTip := func() string {
					if noDev() {
						return msg.ToolInstallNeedDevice()
					}
					return ""
				}
				uiBtnWithTip("device-docs-import-ipa", msg.DeviceDocsImportIPABtn(), noDev, devTip).OnClick(func() {
					m.pickIPAToDevice()
				})
			})
		})
		ui.Divider()
		dragOver := ui.NewSignal(false)
		dropBox := ui.Column().Key("device-docs-dropzone").Style(
			s.Width(s.Fill),
			s.Padding(12, 18),
			s.Gap(6),
			s.Background(s.Palette.Selection),
			s.BorderWidth(1),
			s.BorderColor(accentInkColor.Alpha(0.3)),
			s.Radius(8),
			ui.Animate(dropZoneTransition),
			s.When(dragOver,
				s.BorderWidth(2),
				s.BorderColor(accentInkColor),
				s.Shadow(s.BoxShadow{X: 0, Y: 0, Blur: 2, Spread: 0, Color: accentInkColor.Alpha(0.25), Inset: true}),
			),
		)
		dropBox.OnFileDragOver(func(over bool) { dragOver.Set(over) })
		dropBox.OnFileDrop(func(files []string) {
			for _, f := range files {
				if strings.HasSuffix(strings.ToLower(f), ".ipa") {
					m.transferIPAPathToDevice(f)
					break
				}
			}
		})
		dropBox.Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Icon(phExport).Style(s.Width(16), s.Height(16), s.TextColor(accentInkColor))
				ui.Text(msg.DeviceDocsDropHint()).Style(s.FontSize(12), s.TextColor(accentInkColor), s.Grow(1))
				completeFn := func() bool { return !m.transferring.Get() && m.transferState.Get() == "done" }
				ui.Show(func() bool { return m.transferring.Get() || completeFn() }, func() {
					deliveryProgress("docs-transfer-progress", func() string {
						if completeFn() {
							return msg.HandoffStageBadgeTransferred()
						}
						return msg.TransferInProgress()
					}, func() float64 { return -1 }, completeFn).Style(s.Width(48))
				})
				ui.Show(completeFn, func() {
					ui.Text(msg.HandoffStageBadgeTransferred()).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(successInkColor))
				}, func() {
					ui.Show(m.transferring, func() {
						ui.Text(msg.TransferInProgress()).Style(s.FontSize(11), s.TextColor(accentInkColor))
					}, func() {
						ui.Show(func() bool { return m.transferErr.Get() != "" }, func() {
							ui.Text(func() string { return msg.TransferErrorDetail(friendlyError(msg, m.transferErr.Get())) }).Style(s.FontSize(11), s.TextColor(s.Hex("#EF4444")))
						})
					})
				})
			})
		})
		ui.Divider()
		ui.Show(func() bool { return !m.usbVerified.Get() }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Padding(14, 18)).Children(func() {
				ui.Text(msg.TransferUSBUnverified()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
		}, func() {
			ui.ScrollView().Key("device-docs-scroll").Style(s.Width(s.Fill), s.MaxHeight(260)).Children(func() {
				ui.Dynamic(func() {
					tree := m.sideStoreTree.Get()
					docs := m.sideStoreDocs.Get()
					if len(tree) > 0 {
						m.docTreeView(msg, tree, 0)
					} else if len(docs) > 0 {
						for _, name := range docs {
							name := name
							icon := phFileText
							if strings.HasSuffix(strings.ToLower(name), ".ipa") {
								icon = phFileArchive
							}
							remote := "/Documents/" + name
							ui.Row().Key("doc-flat-"+name).Style(s.Width(s.Fill), s.Padding(7, 18), s.Gap(8), s.Align(s.Center)).Children(func() {
								ui.Icon(icon).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.TextMuted))
								monoText(name).Style(s.FontSize(12), s.Grow(1))
								ui.Show(func() bool { return isDeletableDocFile(remote, name) && m.docsBundleID.Get() != "" }, func() {
									noDev := func() bool { return !m.hasConnectedDevice() }
									delTip := func() string {
										if noDev() {
											return msg.ToolInstallNeedDevice()
										}
										return ""
									}
									uiBtnWithTip("doc-flat-del-"+name, msg.DeviceDocDeleteBtn(), noDev, delTip).OnClick(func() {
										m.deleteDeviceDoc(remote, name)
									})
								})
							})
						}
					} else {
						ui.Row().Style(s.Width(s.Fill), s.Padding(12, 18)).Children(func() {
							ui.Text(msg.DeviceDocsEmpty()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
						})
					}
				})
			})
		})
	})
}

// extensionCount counts the app extensions a direct install registers.
func extensionCount(file archiveState) int {
	n := 0
	for _, comp := range file.report.Components {
		if comp.Kind == "extension" || comp.Kind == "watch-extension" {
			n++
		}
	}
	return n
}

func (m *Model) transferView(msg locales.Messages, compact bool) {
	c := ui.Current()
	m.taskHeaderAndSteps(msg, 4)

	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		ui.Text(msg.HandoffStageTitle()).Style(s.FontSize(26), s.FontWeight(s.Bold))
		ui.Text(msg.HandoffStageSubtitle()).Style(s.TextColor(s.Palette.TextMuted))
	})

	targetFilenameFn := func() string {
		if file, hasFile := m.selectedArchive(); hasFile {
			return filepath.Base(m.effectiveArchivePath(file))
		}
		return "App.ipa"
	}
	targetBundleIDFn := func() string {
		if file, hasFile := m.selectedArchive(); hasFile {
			return m.effectiveBundleID(file)
		}
		return ""
	}
	isLC := func() bool { return m.installRoute.Get() == "livecontainer" }
	isLCInside := func() bool { return isLC() && m.lcPlacement.Get() != "outside" }
	isDirectPreferred := func() bool {
		return m.installRoute.Get() == "advanced" || (isLC() && m.lcPlacement.Get() == "outside")
	}
	detectedAnywhere := func() bool {
		bid := targetBundleIDFn()
		_, installedOnDevice := m.findInstalledConflict(bid)
		_, lcInstalled := m.findInstalledLCApp(bid)
		return installedOnDevice || (isLCInside() && lcInstalled)
	}

	statusPill := func(label string, activeFn func() bool) {
		ui.Row().Style(
			s.Padding(4, 10),
			s.Radius(8),
			s.BorderWidth(1),
			s.Gap(6),
			s.Align(s.Center),
			s.Dynamic(func() s.Attr {
				if activeFn() {
					return s.Of(s.Background(s.Palette.Selection), s.BorderColor(accentInkColor.Alpha(0.5)))
				}
				return s.Of(s.Background(s.Palette.Surface), s.BorderColor(s.Palette.Border))
			}),
		).Children(func() {
			ui.Show(activeFn, func() {
				ui.Icon(phCheckCircleFill).Style(s.Width(13), s.Height(13), s.TextColor(s.Hex("#10B981")))
			})
			ui.Text(label).Style(
				s.FontSize(11),
				s.FontWeight(s.Bold),
				s.TextColor(func() s.Color {
					if activeFn() {
						return accentInkColor
					}
					return s.Palette.TextMuted
				}),
			)
		})
	}

	ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		statusPill(msg.HandoffStageBadgeExported(), func() bool { return m.exportedPath.Get() != "" })
		statusPill(msg.HandoffStageBadgeTransferred(), func() bool { return m.transferState.Get() == "done" })
		statusPill(msg.HandoffStageBadgeDetected(), detectedAnywhere)
		statusPill(msg.HandoffStageBadgeUserConfirmed(), m.userConfirmed.Get)
	})

	mainPane := func() {
		ui.Show(isLC, func() {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(10, 14),
				s.Gap(10),
				s.Radius(10),
				s.Background(s.Palette.Selection),
				s.BorderWidth(1),
				s.BorderColor(accentInkColor.Alpha(0.35)),
				s.Align(s.Center),
			).Children(func() {
				ui.Icon(phInfo).Style(s.Width(18), s.Height(18), s.TextColor(accentInkColor))
				ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
					ui.Text(func() string {
						if isLCInside() {
							return msg.HandoffPlacementBadgeInside()
						}
						return msg.HandoffPlacementBadgeOutside()
					}).Style(s.FontWeight(s.Bold), s.FontSize(12))
					ui.Text(msg.TransferLiveContainerNote()).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				})
				ui.Show(isLCInside, func() {
					uiBtn("handoff-switch-outside", msg.HandoffSwitchToOutside()).OnClick(func() {
						m.lcPlacement.Set("outside")
					})
				}, func() {
					uiBtn("handoff-switch-inside", msg.HandoffSwitchToInside()).OnClick(func() {
						m.lcPlacement.Set("inside")
					})
				})
			})
		})

		ui.Dynamic(func() {
			file, hasFile := m.selectedArchive()
			if !hasFile {
				return
			}
			surfaceCard("transfer-ipa-card").Style(s.Padding(14, 18)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(14), s.Align(s.Center)).Children(func() {
					appIconBadgeHero(file, 40)
					ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
						ui.Text(func() string {
							name := file.report.DisplayName
							if en := m.editName.Get(); en != "" && m.prepareMode.Get() == "edit" {
								name = en
							}
							if name == "" {
								name = targetFilenameFn()
							}
							return name
						}).Style(s.FontWeight(s.Bold), s.FontSize(15))
						monoText(func() string { return msg.LibraryBundleID() + ": " + valueOrUnknown(msg, targetBundleIDFn()) }).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					})
				})
			})
		})

		readyToConfirm := func() bool { return m.transferState.Get() == "done" || detectedAnywhere() }
		usbBtnLabel := func() string {
			if isLCInside() {
				return msg.HandoffSendToLCBtn()
			}
			return msg.TransferStartHandoff()
		}

		usbTransferRow := func(primary bool) {
			ui.Row().Style(s.Width(s.Fill), s.Padding(14, 18), s.Gap(14), s.Align(s.Center)).Children(func() {
				ui.Icon(phUSB).Style(s.Width(22), s.Height(22), s.TextColor(accentInkColor))
				ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
					ui.Text(msg.TransferUSBStatusLabel()).Style(s.FontWeight(s.Bold), s.FontSize(14))
					ui.Text(func() string {
						if m.usbVerified.Get() {
							return msg.TransferUSBVerified()
						}
						return msg.TransferUSBUnverified()
					}).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					ui.Row().Style(s.Wrap(true), s.Gap(6), s.Align(s.Center)).Children(func() {
						status := func() string { return m.transferStatusText(msg) }
						complete := func() bool { return !m.transferring.Get() && m.transferState.Get() == "done" }
						ui.Show(func() bool { return m.transferring.Get() || complete() }, func() {
							deliveryProgress("usb-transfer-progress", status, func() float64 { return -1 }, complete).Style(s.Width(48))
						})
						ui.Text(status).Key("transfer-status-line").Role(ui.RoleStatus).Style(
							s.FontSize(12),
							s.TextColor(func() s.Color {
								if complete() {
									return successInkColor
								}
								if m.transferState.Get() == "failed" {
									return s.Hex("#EF4444")
								}
								return accentInkColor
							}),
						)
					})
				})
				ui.Show(func() bool { return primary && !readyToConfirm() }, func() {
					m.deviceBtn(msg, "transfer-handoff-btn", usbBtnLabel, true, m.transferring).OnClick(func() {
						m.handoffSelected()
					})
				}, func() {
					m.deviceBtn(msg, "transfer-handoff-btn", usbBtnLabel, false, m.transferring).OnClick(func() {
						m.handoffSelected()
					})
				})
			})
		}

		directInstallRow := func(primary bool) {
			ui.Row().Style(s.Width(s.Fill), s.Padding(14, 18), s.Gap(14), s.Align(s.Center)).Children(func() {
				ui.Icon(phLightningFill).Style(s.Width(22), s.Height(22), s.TextColor(accentInkColor))
				ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
					ui.Text(msg.TransferDirectInstallTitle()).Style(s.FontWeight(s.Bold), s.FontSize(14))
					ui.Text(msg.TransferDirectInstallDesc()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					dOn := func() bool { return m.directInstallOn.Get() }
					dDone := func() string { return m.directDoneMsg.Get() }
					dErr := func() string { return m.directErr.Get() }
					ui.Show(func() bool { return dOn() || dDone() != "" }, func() {
						ui.Row().Style(s.Wrap(true), s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.Show(dOn, func() {
								deliveryProgress("direct-install-progress",
									func() string { return progressStageLabel(msg, m.directStage.Get()) },
									func() float64 { return float64(m.directPct.Get()) / 100 },
									func() bool { return false },
								).Style(s.Width(160))
								ui.Text(func() string {
									return msg.ToolInstallRunning(progressStageLabel(msg, m.directStage.Get()), m.directPct.Get())
								}).Style(s.FontSize(11), s.TextColor(accentInkColor))
							}, func() {
								deliveryProgress("direct-install-progress", dDone, func() float64 { return 1 }, func() bool { return true }).Style(s.Width(160))
								ui.Text(dDone).Key("direct-install-done").Role(ui.RoleStatus).Style(s.FontSize(11), s.TextColor(successInkColor), feedbackBannerAttr)
							})
						})
					}, func() {
						ui.Show(func() bool { return dErr() != "" }, func() {
							ui.Text(func() string { return msg.ToolInstallFailed(friendlyError(msg, dErr())) }).Key("direct-install-err").Style(s.FontSize(11), s.TextColor(s.Hex("#EF4444")), feedbackBannerAttr)
						})
					})
					ui.Dynamic(func() {
						file, hasFile := m.selectedArchive()
						if !hasFile || m.directInstallOn.Get() {
							return
						}
						if extCount := extensionCount(file); extCount > 0 {
							skip := ui.NewSignal(m.skipExtensionsFor.Peek() == file.path)
							ui.Watch(func() bool { return m.skipExtensionsFor.Get() == file.path }, func(v, _ bool) {
								skip.Set(v)
							})
							ui.Column().Style(s.Width(s.Fill), s.Padding(6, 0, 0, 0), s.Gap(3)).Children(func() {
								ui.Text(msg.TransferExtensionsNote(extCount)).Key("direct-ext-note").
									Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
								chk := ui.Checkbox(skip, msg.TransferSkipExtensions()).Key("direct-skip-ext").
									Style(s.Cursor(s.CursorPointer))
								chk.OnChange(func() {
									if skip.Peek() {
										m.skipExtensionsFor.Set(file.path)
									} else {
										m.skipExtensionsFor.Set("")
									}
								})
							})
						}
						ui.Column().Style(s.Width(s.Fill), s.Padding(6, 0, 0, 0), ui.Animate(heightTransition)).Children(func() {
							ui.Collapsible(msg.DirectOptsTitle(), m.showDirectOpts, func() {
								ui.Column().Style(s.Width(s.Fill), s.Padding(6, 0, 2, 0), s.Gap(6)).Children(func() {
									ui.Checkbox(m.directHighMem, msg.DirectOptsHighMem()).Key("direct-opt-highmem").Style(s.Cursor(s.CursorPointer))
									ui.Checkbox(m.directFileSharing, msg.DirectOptsFileSharing()).Key("direct-opt-filesharing").Style(s.Cursor(s.CursorPointer))
									ui.Text(msg.DirectOptsCustomName()).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
									ui.TextInput(m.directCustomName).
										Placeholder(msg.DirectOptsCustomNamePlaceholder()).Key("direct-opt-custom-name").
										Style(s.Width(s.Fill)).Label(msg.DirectOptsCustomName())
								})
							}).Key("direct-opts-collapsible").Style(s.Cursor(s.CursorPointer))
						})
					})
				})
				isDirectPrimary := func() bool {
					_, installedOnDevice := m.findInstalledConflict(targetBundleIDFn())
					return primary && !installedOnDevice
				}
				ui.Show(isDirectPrimary, func() {
					m.deviceBtn(msg, "transfer-direct-install-btn", msg.TransferDirectInstallBtn(), true, m.directInstallOn).OnClick(func() {
						m.directInstallSelected()
					})
				}, func() {
					m.deviceBtn(msg, "transfer-direct-install-btn", msg.TransferDirectInstallBtn(), false, m.directInstallOn).OnClick(func() {
						m.directInstallSelected()
					})
				})
			})
		}

		insetGroup("transfer-methods-group", func() {
			ui.Show(isDirectPreferred, func() {
				directInstallRow(true)
				ui.Divider()
				usbTransferRow(false)
			}, func() {
				usbTransferRow(true)
				ui.Divider()
				directInstallRow(false)
			})
			ui.Divider()
			ui.Row().Style(s.Width(s.Fill), s.Padding(14, 18), s.Gap(14), s.Align(s.Center)).Children(func() {
				ui.Icon(phExport).Style(s.Width(22), s.Height(22), s.TextColor(s.Palette.TextMuted))
				ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
					ui.Text(msg.TransferExportAlt()).Style(s.FontWeight(s.Bold), s.FontSize(14))
					ui.Text(msg.TransferExportAltDesc()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				})
				uiBtn("transfer-save-copy", msg.DiffExportBtn()).OnClick(func() {
					m.SaveCopy()
				})
			})
		})

		ui.Show(func() bool { return m.transferState.Get() == "done" }, func() {
			surfaceCard("transferred-path-card").Style(s.Padding(14, 16), s.Gap(6)).Children(func() {
				ui.Text(msg.HandoffDevicePathTitle()).Style(s.FontWeight(s.Bold), s.FontSize(13))
				monoText(func() string {
					if isLCInside() {
						return msg.HandoffLCDevicePathValue(targetFilenameFn())
					}
					return msg.HandoffDevicePathValue(targetFilenameFn())
				}).Style(s.FontSize(12), s.TextColor(accentInkColor))
			})
		})
		ui.Show(func() bool { return m.exportedPath.Get() != "" }, func() {
			surfaceCard("exported-mac-path-card").Style(s.Padding(14, 16), s.Gap(6)).Children(func() {
				ui.Text(msg.HandoffMacPathTitle()).Style(s.FontWeight(s.Bold), s.FontSize(13))
				monoText(m.exportedPath).Style(s.FontSize(12), s.TextColor(accentInkColor))
			})
		})

		surfaceCard("verify-install-card").Style(s.Padding(16, 18), s.Gap(10)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Text(msg.HandoffVerifyTitle()).Style(s.FontWeight(s.Bold), s.FontSize(15), s.Grow(1))
				uiBtn("verify-refresh-device", msg.HandoffVerifyCheckBtn()).OnClick(func() {
					m.detectDevices()
				})
			})
			ui.Dynamic(func() {
				bid := targetBundleIDFn()
				lcMatch, lcInstalled := m.findInstalledLCApp(bid)
				installedMatch, installedOnDevice := m.findInstalledConflict(bid)
				lc := m.lcApp.Get()
				if isLCInside() && lcInstalled {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Icon(phCheckCircleFill).Style(s.Width(18), s.Height(18), s.TextColor(s.Hex("#10B981")))
						ui.Text(msg.HandoffVerifyLCDetected(valueOrUnknown(msg, lcMatch.Name), lcMatch.BundleID, valueOrUnknown(msg, lcMatch.Version))).Key("verify-status-text").Role(ui.RoleStatus).Style(s.FontSize(12), s.Grow(1))
					})
				} else if isLCInside() && lc != nil {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Icon(phCheckCircleFill).Style(s.Width(18), s.Height(18), s.TextColor(s.Hex("#10B981")))
						ui.Text(msg.HandoffVerifyLCReady(lc.BundleID)).Key("verify-status-text").Role(ui.RoleStatus).Style(s.FontSize(12), s.Grow(1))
					})
				} else if installedOnDevice {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Icon(phCheckCircleFill).Style(s.Width(18), s.Height(18), s.TextColor(s.Hex("#10B981")))
						ui.Text(msg.HandoffVerifyMatch(valueOrUnknown(msg, installedMatch.Name), installedMatch.BundleID, valueOrUnknown(msg, installedMatch.Version))).Key("verify-status-text").Role(ui.RoleStatus).Style(s.FontSize(12), s.Grow(1))
					})
				} else {
					ui.Text(msg.HandoffVerifyNotFound(valueOrUnknown(msg, bid))).Key("verify-status-text").Role(ui.RoleStatus).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				}
			})
			ui.Row().Style(s.Gap(10)).Children(func() {
				uiBtn("transfer-back", msg.NavBack()).OnClick(func() {
					m.goTaskSection("文件", 3)
				})
				confirmLabel := func() string {
					if isLCInside() {
						return msg.HandoffVerifyLCConfirmBtn()
					}
					return msg.HandoffUserConfirmBtn()
				}
				onConfirm := func() {
					m.userConfirmed.Set(true)
					m.goTaskSection("维护", 5)
				}
				ui.Show(readyToConfirm, func() {
					uiPrimaryBtn("handoff-user-confirm", confirmLabel).OnClick(onConfirm)
				}, func() {
					uiBtn("handoff-user-confirm", confirmLabel).OnClick(onConfirm)
				})
			})
		})
	}

	sidePane := func() {
		insetGroup("transfer-next-steps-group", func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(16, 18), s.Gap(8)).Children(func() {
				ui.Show(isLCInside, func() {
					ui.Text(msg.HandoffLCStepsTitle()).Style(s.FontWeight(s.Bold), s.FontSize(14))
					ui.Text(msg.HandoffLCStep1()).Style(s.FontSize(12))
					ui.Text(msg.HandoffLCStep2()).Style(s.FontSize(12))
					ui.Text(func() string { return msg.HandoffLCStep3(targetFilenameFn()) }).Style(s.FontSize(12))
				}, func() {
					ui.Text(msg.TransferNextSteps()).Style(s.FontWeight(s.Bold), s.FontSize(14))
					ui.Text(msg.TransferNextStep1()).Style(s.FontSize(12))
					ui.Text(msg.TransferNextStep2()).Style(s.FontSize(12))
					ui.Text(msg.TransferNextStep3()).Style(s.FontSize(12))
				})
			})
		})
		ui.Show(isLCInside, func() {
			insetGroup("transfer-lc-advanced-group", func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(14, 16), s.Gap(8), ui.Animate(heightTransition)).Children(func() {
					ui.Collapsible(msg.LcAdvancedTitle(), m.showLCAdvanced, func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(4, 0, 0, 0)).Children(func() {
							ui.Text(msg.LcAdvancedMultiTitle()).Style(s.FontWeight(s.Bold), s.FontSize(12))
							ui.Text(msg.LcAdvancedMultiDesc()).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
							uiBtn("handoff-iphone-shortcuts", msg.ShortcutsTitle()).OnClick(func() {
								m.openHelp(helpShortcutLaunch)
							})
						})
					}).Key("lc-advanced-collapsible").
						Style(s.Cursor(s.CursorPointer))
				})
			})
		})
		uiBtn("transfer-missing-file-help", msg.HelpTopicMissingFileTitle()).OnClick(func() {
			m.openHelp("missing")
		})
	}

	winSize := c.Size()
	stack := func() bool {
		w := winSize.Get().Width
		return compact || (w > 0 && w < mediumWidth)
	}
	ui.Show(stack, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
			mainPane()
			sidePane()
		})
	}, func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(18), s.Align(s.Stretch)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(14)).Children(mainPane)
			ui.Column().Style(s.Width(248), s.NoShrink(true), s.Gap(14)).Children(sidePane)
		})
	})
}

func (m *Model) maintainView(msg locales.Messages, _ bool) {
	c := ui.Current()
	m.taskHeaderAndSteps(msg, 5)

	ui.Show(m.recoveryMode, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Text(msg.MaintainRecoveryTitle()).Style(s.FontSize(26), s.FontWeight(s.Bold))
			ui.Text(msg.MaintainRecoverySubtitle()).Style(s.TextColor(s.Palette.TextMuted))
		})
		insetGroup("recovery-branches-group", func() {
			ui.Row().Style(s.Width(s.Fill), s.Padding(16, 18), s.Gap(14), s.Align(s.Center)).Children(func() {
				ui.Icon(phCheckCircleFill).Style(s.Width(20), s.Height(20), s.TextColor(s.Hex("#10B981")))
				ui.Column().Style(s.Grow(1), s.Gap(3)).Children(func() {
					ui.Text(msg.MaintainRecoveryOpenableTitle()).Style(s.FontWeight(s.Bold), s.FontSize(14))
					ui.Text(msg.MaintainRecoveryOpenableDesc()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				})
				uiBtn("recovery-back-maintain", msg.MaintainBackToMaintain()).OnClick(func() {
					m.recoveryMode.Set(false)
				})
			})
			ui.Divider()
			m.recoveryInstallRow(msg)
			m.toolInstallStatusRow(msg)
		})
	}, func() {
		ui.Show(m.userConfirmed, func() {
			ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
				brandLogoBadge(42)
				ui.Text(msg.MaintainTitle()).Style(s.FontSize(26), s.FontWeight(s.Bold))
			})
		})
		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Show(func() bool { return !m.userConfirmed.Get() }, func() {
				ui.Text(msg.MaintainTitle()).Style(s.FontSize(26), s.FontWeight(s.Bold))
			})
			ui.Text(msg.MaintainSubtitle()).Style(s.TextColor(s.Palette.TextMuted))
			ui.Show(func() bool { return m.maintainApp.Get() != "" }, func() {
				ui.Text(func() string { return msg.MaintainTargetApp(m.maintainApp.Get()) }).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(accentInkColor))
			})
		})

		surfaceCard("maintain-steps-card").Style(s.Padding(18, 20), s.Gap(10)).Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Icon(phRefresh).Style(s.Width(20), s.Height(20), s.TextColor(accentInkColor))
				ui.Text(msg.MaintainStepsTitle()).Style(s.FontWeight(s.Bold), s.FontSize(15))
			})
			ui.Show(func() bool { return m.installRoute.Get() == "livecontainer" && m.lcPlacement.Get() != "outside" }, func() {
				ui.Row().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(8), s.Radius(8), s.Background(s.Palette.Selection), s.Align(s.Center)).Children(func() {
					ui.Icon(phInfo).Style(s.Width(16), s.Height(16), s.TextColor(accentInkColor))
					ui.Text(msg.MaintainLCHint()).Style(s.FontSize(12), s.Grow(1))
				})
			})
			ui.Text(msg.MaintainStep1()).Style(s.FontSize(13))
			ui.Text(msg.MaintainStep2()).Style(s.FontSize(13))
			ui.Text(msg.MaintainStep3()).Style(s.FontSize(13))
			ui.Divider()
			ui.Text(msg.MaintainExpiryNote()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			uiBtn("maintain-verify-profile", msg.MaintainVerifyProfile()).OnClick(func() {
				c.OpenURL("https://livecontainer.github.io/docs/guides/refresh-verification")
			})
		})
		ui.Row().Style(s.Gap(10)).Children(func() {
			uiBtn("maintain-recovery-btn", msg.MaintainRecoveryBtn()).OnClick(func() {
				m.recoveryMode.Set(true)
			})
			uiPrimaryBtn("maintain-home-btn", msg.GuideFinish()).OnClick(func() {
				m.section.Set("准备")
			})
		})
		m.shortcutsPanel(msg)
	})
}

func (m *Model) recoveryInstallRow(msg locales.Messages) {
	c := ui.Current()
	ui.Column().Style(s.Width(s.Fill), s.Padding(16, 18), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Icon(phWarningFill).Style(s.Width(20), s.Height(20), s.TextColor(s.Hex("#F59E0B")))
			ui.Text(msg.MaintainRecoveryExpiredTitle()).Style(s.Grow(1), s.FontWeight(s.Bold), s.FontSize(14))
		})
		ui.Text(msg.MaintainRecoveryExpiredDesc()).Style(s.FontSize(13))
		ui.Text(msg.MaintainRecoveryOriginalInstaller()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.Show(func() bool { return m.lcApp.Get() != nil }, func() {
			monoText(func() string {
				if lc := m.lcApp.Get(); lc != nil {
					return msg.MaintainRecoveryTarget(lc.BundleID)
				}
				return ""
			}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		})
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
			m.deviceBtn(msg, "recover-lcss-btn", msg.MaintainRecoveryLCBtn(), true, func() bool {
				return m.toolInstalling.Get() || m.lcApp.Get() == nil
			}).OnClick(func() {
				if lc := m.lcApp.Peek(); lc != nil {
					m.installEcosystemTool(installer.TargetLiveContainerLCSS, lc.BundleID)
				}
			})
			uiBtn("recovery-open-setup", msg.ToolsOpenGuide()).OnClick(func() {
				c.OpenURL("https://livecontainer.github.io/docs/installation/lc_sidestore")
			})
		})
	})
}

func (m *Model) toolInstallStatusRow(msg locales.Messages) {
	ui.Show(func() bool {
		return m.toolInstalling.Get() || m.toolInstallMsg.Get() != "" || m.toolInstallErr.Get() != ""
	}, func() {
		ui.Divider()
		ui.Column().Style(s.Width(s.Fill), s.Padding(10, 18), s.Gap(6)).Children(func() {
			localizedStage := func() string { return progressStageLabel(msg, m.toolInstallMsg.Get()) }
			ui.Show(func() bool { return m.toolInstalling.Get() || m.toolInstallDone.Get() }, func() {
				deliveryProgress("tool-install-progress", localizedStage, func() float64 {
					return float64(m.toolInstallPct.Get()) / 100
				}, m.toolInstallDone.Get).Style(s.Width(s.Fill))
			})
			ui.Show(m.toolInstalling, func() {
				ui.Text(func() string {
					return msg.ToolInstallRunning(localizedStage(), m.toolInstallPct.Get())
				}).Style(s.FontSize(12), s.TextColor(accentInkColor))
			}, func() {
				ui.Show(func() bool { return m.toolInstallErr.Get() != "" }, func() {
					ui.Text(func() string { return msg.ToolInstallFailed(friendlyError(msg, m.toolInstallErr.Get())) }).Key("tool-install-err").Style(s.FontSize(12), s.TextColor(s.Hex("#EF4444")), feedbackBannerAttr)
				}, func() {
					ui.Show(func() bool { return m.toolInstallMsg.Get() != "" }, func() {
						ui.Text(localizedStage).Key("tool-install-done").Role(ui.RoleStatus).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(successInkColor), feedbackBannerAttr)
						ui.Show(m.toolInstallDone, func() {
							ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(4), s.Radius(8), s.Background(s.Palette.Selection)).Children(func() {
								ui.Text(msg.PostInstallChecklistTitle()).Style(s.FontWeight(s.Bold), s.FontSize(12))
								ui.Text(msg.PostInstallStepDevMode()).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
								ui.Text(msg.PostInstallStepTrust()).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
								ui.Text(msg.PostInstallStepRefresh()).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
								ui.Text(msg.PostInstallStepLCSS()).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
							})
						})
					})
				})
			})
		})
	})
}

func (m *Model) triggerDeveloperMode() {
	if !m.hasConnectedDevicePeek() {
		return
	}
	dev := m.devices.Peek()[0]
	m.devModeErr.Set("")
	m.devModeMsg.Set("")

	go func() {
		sess, err := device.DialSession(nil, dev.ID, dev.UDID)
		if err == nil {
			defer sess.Close()
			err = sess.RevealDeveloperMode()
			if err == nil {
				_ = sess.EnableDeveloperMode()
			}
		}
		m.onUI(func() {
			curMsg := m.msgPeek()
			if err != nil {
				m.devModeErr.Set(err.Error())
			} else {
				m.devModeMsg.Set(curMsg.DeviceDevModeRevealed())
			}
		})
	}()
}

func (m *Model) confirmToolInstall(target installer.ToolTarget) {
	m.skipToolExtensions.Set(false)
	m.pendingToolInstall.Set(target)
}

func (m *Model) toolInstallConfirmModal(msg locales.Messages) {
	ui.DialogFor(m.pendingToolInstall, func(target installer.ToolTarget, panel ui.Element) {
		panel.Key("tool-confirm-modal").Style(s.Width(420), s.Gap(12))

		var toolName, body, conflict string
		embedded := m.sideStoreEmbedded.Peek()
		standalone := m.sideStoreApp.Peek() != nil
		switch target {
		case installer.TargetSideStore:
			toolName = "SideStore"
			body = msg.ToolConfirmSideStoreDesc()
			if embedded {
				conflict = msg.ToolConfirmConflictEmbedded()
			}
		case installer.TargetLiveContainerLCSS:
			toolName = "LiveContainer + SideStore"
			body = msg.ToolConfirmLCSSDesc()
			if standalone {
				conflict = msg.ToolConfirmConflictStandalone()
			}
		case installer.TargetLiveContainerOnly:
			toolName = "LiveContainer"
			body = msg.ToolConfirmLCOnlyDesc()
		default:
			toolName = string(target)
		}

		ui.Text(msg.ToolConfirmTitle(toolName)).Style(s.FontWeight(s.Bold), s.FontSize(16))
		ui.Text(body).Style(s.FontSize(12))
		if conflict != "" {
			ui.Row().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(8), s.Radius(8), s.Background(s.Palette.SurfaceHover), s.BorderWidth(1), s.BorderColor(s.Hex("#F59E0B")), s.Align(s.Start)).Children(func() {
				ui.Icon(phWarningFill).Style(s.Width(16), s.Height(16), s.TextColor(s.Hex("#F59E0B")))
				ui.Text(conflict).Style(s.FontSize(11), s.Grow(1))
			})
		}
		if target == installer.TargetLiveContainerLCSS || target == installer.TargetLiveContainerOnly {
			keep := ui.NewSignal(!m.skipToolExtensions.Peek())
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				chk := ui.Checkbox(keep, msg.LcToolKeepExtensions()).Key("tool-keep-extensions").
					Style(s.Cursor(s.CursorPointer))
				chk.OnChange(func() {
					m.skipToolExtensions.Set(!keep.Peek())
				})
				ui.Text(msg.LcToolKeepExtensionsDesc()).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
		}
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End)).Children(func() {
			uiBtn("tool-confirm-cancel", msg.LibraryCancel()).OnClick(func() {
				m.pendingToolInstall.Set("")
			})
			m.deviceBtn(msg, "tool-confirm-ok", msg.ToolConfirmInstallBtn(), true, false).OnClick(func() {
				m.pendingToolInstall.Set("")
				m.installEcosystemTool(target, "")
			})
		})
	})
}

func (m *Model) recordStore() *installer.RecordStore {
	return installer.NewRecordStore(filepath.Join(localDataDir(), "installed_records.json"))
}

func (m *Model) installEcosystemTool(target installer.ToolTarget, recoveryBundleID string) {
	msg := m.msgPeek()
	devs := m.devices.Peek()
	if len(devs) == 0 || m.deviceErr.Peek() != "" {
		m.toolInstallErr.Set(msg.ToolInstallNeedDevice())
		return
	}
	if m.services.Accounts == nil || !m.services.Accounts.Developer().SignedIn() {
		m.toolInstallErr.Set(msg.ToolInstallNeedLogin())
		source := "device"
		if recoveryBundleID != "" {
			source = "task"
		}
		m.navigateToAccountForLogin(source, m.section.Peek(), m.taskStage.Peek())
		return
	}
	lc := m.lcApp.Peek()
	if recoveryBundleID != "" && (lc == nil || lc.BundleID != recoveryBundleID) {
		m.toolInstallErr.Set(msg.MaintainRecoveryOriginalInstaller())
		return
	}
	if m.toolInstalling.Peek() {
		return
	}
	dev := devs[0]
	info := m.deviceInfo.Peek()
	skipExtensions := m.skipToolExtensions.Peek()
	m.toolInstalling.Set(true)
	m.toolInstallPct.Set(5)
	m.toolInstallMsg.Set(string(target))
	m.toolInstallErr.Set("")
	m.toolInstallDone.Set(false)
	m.addLog("tool install started: " + string(target))

	go func() {
		res, err := installer.InstallDirect(context.Background(), installer.InstallRequest{
			Target:           target,
			RecoveryBundleID: recoveryBundleID,
			SkipExtensions:   skipExtensions,
			CacheDir:         filepath.Join(localDataDir(), "downloads"),
			Device:           dev,
			DeviceInfo:       info,
			Accounts:         m.services.Accounts,
			OnMaxCerts:       m.promptMaxCerts,
			RecordStore:      m.recordStore(),
			OnProgress: func(pct int, stage string) {
				m.addLog(fmt.Sprintf("tool install %d%%: %s", pct, stage))
				m.onUI(func() {
					m.toolInstallPct.Set(pct)
					m.toolInstallMsg.Set(stage)
				})
			},
		})
		if err != nil {
			m.addLog("tool install failed: " + err.Error())
		} else {
			m.addLog("tool install succeeded: " + res.BundleID)
		}
		m.onUI(func() {
			curMsg := m.msgPeek()
			m.toolInstalling.Set(false)
			if errors.Is(err, signing.ErrRecoveryBundleIDMismatch) {
				m.toolInstallErr.Set(curMsg.MaintainRecoveryOriginalInstaller())
			} else if err != nil {
				m.toolInstallErr.Set(err.Error())
			} else {
				m.toolInstallPct.Set(100)
				m.toolInstallDone.Set(true)
				doneMsg := curMsg.ToolInstallSucceeded(res.BundleID)
				if recoveryBundleID != "" {
					doneMsg += "\n" + curMsg.MaintainRecoveryAfterInstall()
				}
				if res.PairingWarning != "" {
					doneMsg += " (" + friendlyError(curMsg, res.PairingWarning) + ")"
				}
				m.toolInstallMsg.Set(doneMsg)
				m.detectDevices()
			}
		})
	}()
}

func (m *Model) renewAppProfile(rec installer.Record) {
	devs := m.devices.Peek()
	if len(devs) == 0 || m.deviceErr.Peek() != "" {
		return
	}
	dev := devs[0]
	m.toolInstallPct.Set(10)
	m.toolInstallMsg.Set("certificate")
	m.toolInstalling.Set(true)
	m.toolInstallErr.Set("")
	m.toolInstallDone.Set(false)

	go func() {
		res, err := installer.RefreshProfiles(context.Background(), dev, nil, m.services.Accounts, rec, m.recordStore(), func(pct int, stage string) {
			m.onUI(func() {
				m.toolInstallPct.Set(pct)
				m.toolInstallMsg.Set(stage)
			})
		})
		m.onUI(func() {
			curMsg := m.msgPeek()
			m.mu.Lock()
			m.cachedManagedMap = nil
			m.mu.Unlock()
			m.toolInstalling.Set(false)
			if err != nil {
				m.toolInstallErr.Set(err.Error())
			} else {
				m.toolInstallPct.Set(100)
				m.toolInstallDone.Set(true)
				m.toolInstallMsg.Set(curMsg.ToolInstallSucceeded(res.InstalledID))
				m.deviceApps.Set(append([]device.InstalledApp(nil), m.deviceApps.Peek()...))
			}
		})
	}()
}

func (m *Model) renewAllManagedProfiles(records []installer.Record) {
	if len(records) == 0 || m.toolInstalling.Peek() {
		return
	}
	msg := m.msgPeek()
	if !m.hasConnectedDevicePeek() {
		m.toolInstallErr.Set(msg.ToolInstallNeedDevice())
		return
	}
	if m.services.Accounts == nil || !m.services.Accounts.Developer().SignedIn() {
		m.toolInstallErr.Set(msg.ToolInstallNeedLogin())
		m.navigateToAccountForLogin("device", m.section.Peek(), m.taskStage.Peek())
		return
	}
	dev := m.devices.Peek()[0]
	recs := append([]installer.Record(nil), records...)
	m.toolInstallPct.Set(5)
	m.toolInstallMsg.Set("certificate")
	m.toolInstalling.Set(true)
	m.toolInstallErr.Set("")
	m.toolInstallDone.Set(false)
	m.addLog(fmt.Sprintf("batch profile renewal started (%d apps)", len(recs)))

	go func() {
		res, err := installer.RefreshAllProfiles(context.Background(), dev, nil, m.services.Accounts, recs, m.recordStore(), func(pct int, stage string) {
			m.onUI(func() {
				m.toolInstallPct.Set(pct)
				m.toolInstallMsg.Set(stage)
			})
		})
		m.onUI(func() {
			curMsg := m.msgPeek()
			m.mu.Lock()
			m.cachedManagedMap = nil
			m.mu.Unlock()
			m.toolInstalling.Set(false)
			if err != nil {
				m.toolInstallErr.Set(err.Error())
				m.addLog("batch profile renewal failed: " + err.Error())
				return
			}
			if len(res.Failed) > 0 {
				var details []string
				for id, fErr := range res.Failed {
					details = append(details, fmt.Sprintf("%s (%s)", id, friendlyError(curMsg, fErr.Error())))
				}
				summary := curMsg.DeviceAppsRenewAllPartial(len(res.Succeeded), len(res.Failed), strings.Join(details, "; "))
				m.toolInstallErr.Set(summary)
				m.addLog("batch profile renewal partial: " + summary)
			} else {
				m.toolInstallPct.Set(100)
				m.toolInstallDone.Set(true)
				summary := curMsg.DeviceAppsRenewAllDone(len(res.Succeeded))
				m.toolInstallMsg.Set(summary)
				m.addLog("batch profile renewal done: " + summary)
			}
			m.deviceApps.Set(append([]device.InstalledApp(nil), m.deviceApps.Peek()...))
		})
	}()
}

func (m *Model) placePairingToAll() {
	msg := m.msgPeek()
	if !m.hasConnectedDevicePeek() {
		m.pairingErr.Set(msg.ToolInstallNeedDevice())
		return
	}
	if m.pairingBusy.Peek() {
		return
	}
	dev := m.devices.Peek()[0]
	info := m.deviceInfo.Peek()
	apps := append([]device.InstalledApp(nil), m.deviceApps.Peek()...)
	m.pairingBusy.Set(true)
	m.pairingErr.Set("")
	m.pairingMsg.Set("")

	go func() {
		targets := device.DetectPairingTargets(apps)
		var names []string
		var lastErr error
		if len(targets) == 0 {
			lastErr = errors.New("no compatible pairing app detected on device")
		} else {
			storage := m.services.Accounts.Storage()
			for _, tgt := range targets {
				if err := installer.PlacePairingToTarget(nil, dev, info, storage, tgt); err != nil {
					lastErr = err
				} else {
					names = append(names, tgt.Name)
				}
			}
		}
		m.onUI(func() {
			curMsg := m.msgPeek()
			m.pairingBusy.Set(false)
			if len(names) > 0 {
				txt := curMsg.PairingWriteDone(strings.Join(names, ", "))
				if lastErr != nil {
					txt += " (" + friendlyError(curMsg, lastErr.Error()) + ")"
				}
				m.pairingMsg.Set(txt)
			} else if lastErr != nil {
				m.pairingErr.Set(friendlyError(curMsg, lastErr.Error()))
			}
		})
	}()
}

func (m *Model) exportPairingToFile() {
	if m.win == nil || !m.hasConnectedDevicePeek() {
		return
	}
	dev := m.devices.Peek()[0]
	info := m.deviceInfo.Peek()
	win := m.win
	title := m.msgPeek().PairingExportBtn()

	go func() {
		raw, err := installer.ExportPairingBytes(nil, dev, info, m.services.Accounts.Storage())
		if err != nil && len(raw) == 0 {
			win.Update(func() {
				m.pairingErr.Set(err.Error())
			})
			return
		}
		outPath, saveErr := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      win,
			Title:       title,
			DefaultPath: "pairingFile.plist",
			Filters:     []mygo.FileFilter{{Name: "Pairing File", Extensions: []string{"plist", "mobiledevicepairing"}}},
		})
		if saveErr != nil || outPath == "" {
			return
		}
		writeErr := os.WriteFile(outPath, raw, 0o600)
		win.Update(func() {
			if writeErr != nil {
				m.pairingErr.Set(writeErr.Error())
			} else {
				m.pairingMsg.Set(m.msgPeek().PairingWriteDone(filepath.Base(outPath)))
			}
		})
	}()
}

func (m *Model) directInstallSelected() {
	msg := m.msgPeek()
	if !m.hasConnectedDevicePeek() {
		m.directErr.Set(msg.ToolInstallNeedDevice())
		return
	}
	if m.services.Accounts == nil || !m.services.Accounts.Developer().SignedIn() {
		m.directErr.Set(msg.ToolInstallNeedLogin())
		m.navigateToAccountForLogin("task", m.section.Peek(), m.taskStage.Peek())
		return
	}
	file, ok := m.selectedArchivePeek()
	if !ok || file.err != "" {
		return
	}
	targetIPA := m.effectiveArchivePathPeek(file)
	if prepared, prepErr := m.ensurePreparedArchivePath(file); prepErr == nil && prepared != "" {
		targetIPA = prepared
	}
	if m.directInstallOn.Peek() {
		return
	}
	dev := m.devices.Peek()[0]
	info := m.deviceInfo.Peek()
	skipExt := m.skipExtensionsFor.Peek() == file.path
	disableHighMem := !m.directHighMem.Peek()
	fileSharing := m.directFileSharing.Peek()
	customName := strings.TrimSpace(m.directCustomName.Peek())
	m.directInstallOn.Set(true)
	m.directPct.Set(5)
	m.directStage.Set("preparing")
	m.directErr.Set("")
	m.directDoneMsg.Set("")

	go func() {
		res, err := installer.InstallDirect(context.Background(), installer.InstallRequest{
			Target:                      installer.TargetCustomIPA,
			LocalIPAPath:                targetIPA,
			SkipExtensions:              skipExt,
			DisableIncreasedMemoryLimit: disableHighMem,
			CustomDisplayName:           customName,
			EnableFileSharing:           fileSharing,
			Device:                      dev,
			DeviceInfo:                  info,
			Accounts:                    m.services.Accounts,
			RecordStore:    m.recordStore(),
			OnMaxCerts:     m.promptMaxCerts,
			OnProgress: func(pct int, stage string) {
				m.onUI(func() {
					m.directPct.Set(pct)
					m.directStage.Set(stage)
				})
			},
		})
		m.onUI(func() {
			curMsg := m.msgPeek()
			m.directInstallOn.Set(false)
			if err != nil {
				m.directErr.Set(err.Error())
			} else {
				m.directPct.Set(100)
				m.directDoneMsg.Set(curMsg.ToolInstallSucceeded(res.BundleID))
				m.detectDevices()
			}
		})
	}()
}

func (m *Model) directInstallStoreIPA(ipaPath, bundleID string) {
	msg := m.msgPeek()
	if !m.hasConnectedDevicePeek() {
		m.directErr.Set(msg.ToolInstallNeedDevice())
		return
	}
	if m.directInstallOn.Peek() {
		return
	}
	dev := m.devices.Peek()[0]
	m.directInstallOn.Set(true)
	m.directPct.Set(5)
	m.directStage.Set("usb_install")
	m.directErr.Set("")
	m.directDoneMsg.Set("")

	go func() {
		err := installer.InstallStoreIPAWithOptions(context.Background(), ipaPath, dev, nil, installer.StoreInstallOptions{
			BundleID: bundleID,
		}, func(pct int, stage string) {
			m.onUI(func() {
				m.directPct.Set(pct)
				m.directStage.Set(stage)
			})
		})
		m.onUI(func() {
			curMsg := m.msgPeek()
			m.directInstallOn.Set(false)
			if err != nil {
				m.directErr.Set(err.Error())
			} else {
				m.directPct.Set(100)
				if bundleID == "" {
					bundleID = filepath.Base(ipaPath)
				}
				m.directDoneMsg.Set(curMsg.StoreInstallDone(bundleID))
				m.detectDevices()
			}
		})
	}()
}
