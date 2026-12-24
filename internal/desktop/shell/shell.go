// Package shell is the phase-one native window.
// It calls application services and owns no IPA or device protocol.
package shell

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	app "koiside/internal/desktop/app"
	"koiside/locales"
	"koiside/pkg/appleauth"
	"koiside/pkg/appstore"
	"koiside/pkg/device"
	"koiside/pkg/devportal"
	"koiside/pkg/installer"
)

const (
	accentLight  = "#1769D2"
	accentDark   = "#64A8FF"
	narrowWidth  = 720
	mediumWidth  = 920
	sidebarFullW = 216
	sidebarIconW = 64
)

// Model is the window state. Tests drive it without opening a window.
type Model struct {
	services app.Services
	win      *mygo.Window

	sidebar         float32
	section         *ui.Signal[string]
	lastTaskSection *ui.Signal[string]
	taskStage       *ui.Signal[int] // 1: Check, 2: Route, 3: Prepare, 4: Handoff/Verify, 5: Maintain
	selected        *ui.Signal[int]

	sourceKind    *ui.Signal[string] // "github", "self", "local"
	installRoute  *ui.Signal[string] // "sidestore", "livecontainer", "advanced"
	lcPlacement   *ui.Signal[string] // "inside", "outside"
	prepareMode   *ui.Signal[string] // "choice", "edit"
	editIntent    *ui.Signal[string] // "update", "copy"
	recoveryMode  *ui.Signal[bool]
	userConfirmed *ui.Signal[bool]
	maintainApp   *ui.Signal[string]

	query             *ui.Signal[string]
	editName          *ui.Signal[string]
	editBundleID      *ui.Signal[string]
	editLocalizedName *ui.Signal[string]
	removePaths       *ui.Signal[map[string]bool]
	showAdvanced      *ui.Signal[bool]
	showLCAdvanced    *ui.Signal[bool]
	showEncDetails    *ui.Signal[bool]
	showLogs          *ui.Signal[bool]
	sidebarCollapsed  *ui.Signal[bool]
	narrowDetail      *ui.Signal[bool]
	appearance        *ui.Signal[string]
	language          *ui.Signal[string]
	guideStep         *ui.Signal[int]
	settingsSection   *ui.Signal[string]

	serverSettingsState serverSettingsState

	helpTopic               *ui.Signal[string]
	helpStep                *ui.Signal[int]
	helpFileError           *ui.Signal[string]
	shortcutLaunchURL       *ui.Signal[string]
	shortcutSchedule        *ui.Signal[bool]
	shortcutTroubleshooting *ui.Signal[bool]

	appQuery    *ui.Signal[string]
	appFilter   *ui.Signal[int] // 0: all, 1: sideloaded
	deviceTab   *ui.Signal[int] // 0: environment, 1: apps, 2: documents
	accountTab  *ui.Signal[int] // 0: Apple Developer (signing), 1: App Store (downloads & regions)
	docTreeOpen *ui.Set[string]

	dropped       *ui.Signal[[]string]
	chosen        *ui.Signal[[]string]
	saved         *ui.Signal[string]
	dialogNote    *ui.Signal[string]
	logExportMsg  *ui.Signal[string]
	openPathModal *ui.Signal[bool]
	openPathInput *ui.Signal[string]
	openPathErr   *ui.Signal[string]
	openPathShake *ui.Signal[uint64]
	inspecting    *ui.Signal[bool]
	inspectName   *ui.Signal[string]
	inspectCancel context.CancelFunc

	exporting    *ui.Signal[bool]
	exportMsg    *ui.Signal[string]
	exportErr    *ui.Signal[string]
	exportedPath *ui.Signal[string]
	exportCancel context.CancelFunc

	files              *ui.Signal[[]archiveState]
	devices            *ui.Signal[[]device.Device]
	deviceInfo         *ui.Signal[device.Info]
	deviceInfoErr      *ui.Signal[string]
	deviceErr          *ui.Signal[string]
	deviceApps         *ui.Signal[[]device.InstalledApp]
	appsQueried        *ui.Signal[bool]
	deviceAppsGen      uint64
	sideloadedCacheGen uint64
	cachedSideloaded   []device.InstalledApp
	cachedManagedMap   map[string]installer.Record
	managedMapCachedAt time.Time
	sideStoreApp       *ui.Signal[*device.InstalledApp]
	sideStoreEmbedded  *ui.Signal[bool]
	vpnApp             *ui.Signal[*device.InstalledApp]
	lcApp              *ui.Signal[*device.InstalledApp]
	lcApps             *ui.Signal[[]device.LiveContainerApp]
	latestSideStoreLog *ui.Signal[*device.SideStoreLogSummary]
	sideStoreDocs      *ui.Signal[[]string]
	sideStoreTree      *ui.Signal[[]device.DocEntry]
	docsBundleID       *ui.Signal[string]
	docDeleting        *ui.Signal[string]
	docDeleteMsg       *ui.Signal[string]
	docDeleteErr       *ui.Signal[string]
	usbVerified        *ui.Signal[bool]
	devModeKnown       *ui.Signal[bool]
	devModeEnabled     *ui.Signal[bool]
	devModeMsg         *ui.Signal[string]
	devModeErr         *ui.Signal[string]
	deviceProbing      *ui.Signal[bool]
	sessionErr         *ui.Signal[error]
	transfer           *ui.Signal[string]
	transferState      *ui.Signal[string]
	transferErr        *ui.Signal[string]
	transferring       *ui.Signal[bool]
	transferrer        Transferrer

	accountsTick       *ui.Signal[uint64]
	loginEmail         *ui.Signal[string]
	loginPassword      *ui.Signal[string]
	loginRemember      *ui.Signal[bool]
	loginBusy          *ui.Signal[bool]
	developerRestoring *ui.Signal[bool]
	loginErr           *ui.Signal[string]
	anisetteInput      *ui.Signal[string]
	anisetteNotice     *ui.Signal[string]
	anisettePreset     *ui.Signal[string]
	twoFactorPrompt    *ui.Signal[*appleauth.TwoFactorPrompt]
	twoFactorRespCh    chan appleauth.TwoFactorResponse
	twoFactorAwaiting  *ui.Signal[bool]
	twoFactorCode      *ui.Signal[string]
	loginVerification  *ui.Signal[loginVerification]
	maxCertsList       *ui.Signal[[]devportal.DevelopmentCertificate]
	maxCertsRespCh     chan []string
	maxCertsAwaiting   *ui.Signal[bool]
	maxCertsSelected   *ui.Signal[map[string]bool]
	portalCerts        *ui.Signal[[]devportal.DevelopmentCertificate]
	portalCertsLoaded  *ui.Signal[bool]
	portalCertErr      *ui.Signal[string]
	portalQuotaKnown   *ui.Signal[bool]
	portalAppIDsAvail  *ui.Signal[int64]
	portalAppIDsMax    *ui.Signal[int64]
	portalAppIDs       *ui.Signal[[]devportal.AppID]
	appIDDeleting      *ui.Signal[string]
	certsLoading       *ui.Signal[bool]
	returnTarget       *ui.Signal[*accountReturnContext]
	pendingToolInstall *ui.Signal[installer.ToolTarget]
	pendingRevokeCert  *ui.Signal[*devportal.DevelopmentCertificate]
	toolInstalling     *ui.Signal[bool]
	toolInstallPct     *ui.Signal[int]
	toolInstallMsg     *ui.Signal[string]
	toolInstallErr     *ui.Signal[string]
	toolInstallDone    *ui.Signal[bool]
	shortcutExporting  *ui.Signal[string]
	shortcutResults    *ui.Signal[map[string]shortcutResult]
	pairingBusy        *ui.Signal[bool]
	pairingMsg         *ui.Signal[string]
	pairingErr         *ui.Signal[string]
	directInstallOn    *ui.Signal[bool]
	directPct          *ui.Signal[int]
	directStage        *ui.Signal[string]
	directErr          *ui.Signal[string]
	directDoneMsg      *ui.Signal[string]
	skipExtensionsFor  *ui.Signal[string]
	reauthOpen         *ui.Signal[bool]
	reauthPassword     *ui.Signal[string]
	showDirectOpts     *ui.Signal[bool]
	directHighMem      *ui.Signal[bool]
	directFileSharing  *ui.Signal[bool]
	directCustomName   *ui.Signal[string]
	lcContainerPick    *ui.Signal[map[string]string]
	skipToolExtensions *ui.Signal[bool]

	storeLoginEmail    *ui.Signal[string]
	storeLoginPass     *ui.Signal[string]
	storeLoginBusy     *ui.Signal[bool]
	storeRestoring     *ui.Signal[bool]
	storeLoginErr      *ui.Signal[string]
	store2FAEmail      *ui.Signal[string]
	store2FARespCh     chan string
	store2FAAwaiting   *ui.Signal[bool]
	store2FACode       *ui.Signal[string]
	storeQuery         *ui.Signal[string]
	storeCountry       *ui.Signal[string]
	storeSearching     *ui.Signal[bool]
	storeSearchErr     *ui.Signal[string]
	storeResults       *ui.Signal[[]appstore.Software]
	storeSelected      *ui.Signal[int]
	storeNarrowDetail  *ui.Signal[bool]
	storeVersionsBusy  *ui.Signal[bool]
	storeVersionsErr   *ui.Signal[string]
	storeVersions      *ui.Signal[[]appstore.VersionEntry]
	storeSelectedVer   *ui.Signal[string]
	storeBlockUpdates  *ui.Signal[bool]
	storeDownloadBusy  *ui.Signal[bool]
	storeDownloadPct   *ui.Signal[int]
	storeDownloadErr   *ui.Signal[string]
	storeDownloadMsg   *ui.Signal[string]
	storeDownloadedIPA *ui.Signal[string]

	logs    *ui.Signal[[]string]
	rawLogs []string
	mu      sync.Mutex
	uiMu    sync.Mutex
}

type accountReturnContext struct {
	section   string
	taskStage int
	sourceKey string // "task", "device", "guide"
}

// New returns the phase-one window state.
func New(services app.Services) *Model {
	m := &Model{
		services:            services,
		sidebar:             216,
		section:             ui.NewSignal("准备"),
		lastTaskSection:     ui.NewSignal("文件"),
		taskStage:           ui.NewSignal(1),
		selected:            ui.NewSignal(0),
		sourceKind:          ui.NewSignal("local"),
		installRoute:        ui.NewSignal("sidestore"),
		lcPlacement:         ui.NewSignal("inside"),
		prepareMode:         ui.NewSignal("choice"),
		editIntent:          ui.NewSignal(""),
		recoveryMode:        ui.NewSignal(false),
		userConfirmed:       ui.NewSignal(false),
		maintainApp:         ui.NewSignal(""),
		query:               ui.NewSignal(""),
		editName:            ui.NewSignal(""),
		editBundleID:        ui.NewSignal(""),
		editLocalizedName:   ui.NewSignal(""),
		removePaths:         ui.NewSignalFunc(map[string]bool{}, nil),
		showAdvanced:        ui.NewSignal(false),
		showLCAdvanced:      ui.NewSignal(false),
		showEncDetails:      ui.NewSignal(false),
		showLogs:            ui.NewSignal(true),
		sidebarCollapsed:    ui.NewSignal(false),
		narrowDetail:        ui.NewSignal(false),
		appearance:          ui.NewSignal(""),
		language:            ui.NewSignal(""),
		guideStep:           ui.NewSignal(1),
		settingsSection:     ui.NewSignal("general"),
		serverSettingsState: newServerSettingsState(),
		helpTopic:               ui.NewSignal(""),
		helpStep:                ui.NewSignal(0),
		helpFileError:           ui.NewSignal(""),
		shortcutLaunchURL:       ui.NewSignal(""),
		shortcutSchedule:        ui.NewSignal(false),
		shortcutTroubleshooting: ui.NewSignal(false),
		appQuery:                ui.NewSignal(""),
		appFilter:               ui.NewSignal(0),
		deviceTab:               ui.NewSignal(0),
		accountTab:              ui.NewSignal(0),
		docTreeOpen:             ui.NewSet("/Documents"),
		dropped:                 ui.NewSignalFunc([]string(nil), nil),
		chosen:                  ui.NewSignalFunc([]string(nil), nil),
		saved:                   ui.NewSignal(""),
		dialogNote:              ui.NewSignal(""),
		logExportMsg:            ui.NewSignal(""),
		openPathModal:           ui.NewSignal(false),
		openPathInput:           ui.NewSignal(""),
		openPathErr:             ui.NewSignal(""),
		openPathShake:           ui.NewSignal(uint64(0)),
		inspecting:              ui.NewSignal(false),
		inspectName:             ui.NewSignal(""),
		exporting:               ui.NewSignal(false),
		exportMsg:               ui.NewSignal(""),
		exportErr:               ui.NewSignal(""),
		exportedPath:            ui.NewSignal(""),
		files:                   ui.NewSignalFunc([]archiveState(nil), nil),
		devices:                 ui.NewSignalFunc([]device.Device(nil), nil),
		deviceInfo:              ui.NewSignalFunc(device.Info{}, nil),
		deviceInfoErr:           ui.NewSignal(""),
		deviceErr:               ui.NewSignal(""),
		deviceApps:              ui.NewSignalFunc([]device.InstalledApp(nil), nil),
		appsQueried:             ui.NewSignal(false),
		sideStoreApp:            ui.NewSignal[*device.InstalledApp](nil),
		sideStoreEmbedded:       ui.NewSignal(false),
		vpnApp:                  ui.NewSignal[*device.InstalledApp](nil),
		lcApp:                   ui.NewSignal[*device.InstalledApp](nil),
		lcApps:                  ui.NewSignalFunc([]device.LiveContainerApp(nil), nil),
		latestSideStoreLog:      ui.NewSignal[*device.SideStoreLogSummary](nil),
		sideStoreDocs:           ui.NewSignalFunc([]string(nil), nil),
		sideStoreTree:           ui.NewSignalFunc([]device.DocEntry(nil), nil),
		docsBundleID:            ui.NewSignal(""),
		docDeleting:             ui.NewSignal(""),
		docDeleteMsg:            ui.NewSignal(""),
		docDeleteErr:            ui.NewSignal(""),
		usbVerified:             ui.NewSignal(false),
		devModeKnown:            ui.NewSignal(false),
		devModeEnabled:          ui.NewSignal(false),
		devModeMsg:              ui.NewSignal(""),
		devModeErr:              ui.NewSignal(""),
		deviceProbing:           ui.NewSignal(false),
		sessionErr:              ui.NewSignalFunc[error](nil, nil),
		transfer:                ui.NewSignal(""),
		transferState:           ui.NewSignal(""),
		transferErr:             ui.NewSignal(""),
		transferring:            ui.NewSignal(false),
		accountsTick:            ui.NewSignal(uint64(0)),
		loginEmail:              ui.NewSignal(""),
		loginPassword:           ui.NewSignal(""),
		loginRemember:           ui.NewSignal(false),
		loginBusy:               ui.NewSignal(false),
		developerRestoring:      ui.NewSignal(false),
		loginErr:                ui.NewSignal(""),
		anisetteInput:           ui.NewSignal(""),
		anisetteNotice:          ui.NewSignal(""),
		anisettePreset:          ui.NewSignal(""),
		twoFactorPrompt:         ui.NewSignalFunc[*appleauth.TwoFactorPrompt](nil, nil),
		twoFactorAwaiting:       ui.NewSignal(false),
		twoFactorCode:           ui.NewSignal(""),
		loginVerification:       ui.NewSignal(loginVerification(0)),
		maxCertsList:            ui.NewSignalFunc([]devportal.DevelopmentCertificate(nil), nil),
		maxCertsAwaiting:        ui.NewSignal(false),
		maxCertsSelected:        ui.NewSignalFunc(map[string]bool{}, nil),
		portalCerts:             ui.NewSignalFunc([]devportal.DevelopmentCertificate(nil), nil),
		portalCertsLoaded:       ui.NewSignal(false),
		portalCertErr:           ui.NewSignal(""),
		portalQuotaKnown:        ui.NewSignal(false),
		portalAppIDsAvail:       ui.NewSignal(int64(0)),
		portalAppIDsMax:         ui.NewSignal(int64(0)),
		portalAppIDs:            ui.NewSignalFunc([]devportal.AppID(nil), nil),
		appIDDeleting:           ui.NewSignal(""),
		certsLoading:            ui.NewSignal(false),
		returnTarget:            ui.NewSignalFunc[*accountReturnContext](nil, nil),
		pendingToolInstall:      ui.NewSignal(installer.ToolTarget("")),
		pendingRevokeCert:       ui.NewSignalFunc[*devportal.DevelopmentCertificate](nil, nil),
		toolInstalling:          ui.NewSignal(false),
		toolInstallPct:          ui.NewSignal(0),
		toolInstallMsg:          ui.NewSignal(""),
		toolInstallErr:          ui.NewSignal(""),
		toolInstallDone:         ui.NewSignal(false),
		shortcutExporting:       ui.NewSignal(""),
		shortcutResults:         ui.NewSignalFunc(map[string]shortcutResult{}, nil),
		pairingBusy:             ui.NewSignal(false),
		pairingMsg:              ui.NewSignal(""),
		pairingErr:              ui.NewSignal(""),
		directInstallOn:         ui.NewSignal(false),
		directPct:               ui.NewSignal(0),
		directStage:             ui.NewSignal(""),
		directErr:               ui.NewSignal(""),
		directDoneMsg:           ui.NewSignal(""),
		skipExtensionsFor:       ui.NewSignal(""),
		reauthOpen:              ui.NewSignal(false),
		reauthPassword:          ui.NewSignal(""),
		showDirectOpts:          ui.NewSignal(false),
		directHighMem:           ui.NewSignal(true),
		directFileSharing:       ui.NewSignal(false),
		directCustomName:        ui.NewSignal(""),
		lcContainerPick:         ui.NewSignalFunc(map[string]string{}, nil),
		skipToolExtensions:      ui.NewSignal(false),
		storeLoginEmail:         ui.NewSignal(""),
		storeLoginPass:          ui.NewSignal(""),
		storeLoginBusy:          ui.NewSignal(false),
		storeRestoring:          ui.NewSignal(false),
		storeLoginErr:           ui.NewSignal(""),
		store2FAEmail:           ui.NewSignal(""),
		store2FAAwaiting:        ui.NewSignal(false),
		store2FACode:            ui.NewSignal(""),
		storeQuery:              ui.NewSignal(""),
		storeCountry:            ui.NewSignal(""),
		storeSearching:          ui.NewSignal(false),
		storeSearchErr:          ui.NewSignal(""),
		storeResults:            ui.NewSignalFunc([]appstore.Software(nil), nil),
		storeSelected:           ui.NewSignal(0),
		storeNarrowDetail:       ui.NewSignal(false),
		storeVersionsBusy:       ui.NewSignal(false),
		storeVersionsErr:        ui.NewSignal(""),
		storeVersions:           ui.NewSignalFunc([]appstore.VersionEntry(nil), nil),
		storeSelectedVer:        ui.NewSignal(""),
		storeBlockUpdates:       ui.NewSignal(false),
		storeDownloadBusy:       ui.NewSignal(false),
		storeDownloadPct:        ui.NewSignal(0),
		storeDownloadErr:        ui.NewSignal(""),
		storeDownloadMsg:        ui.NewSignal(""),
		storeDownloadedIPA:      ui.NewSignal(""),
		logs:                    ui.NewSignalFunc([]string(nil), nil),
	}
	if services.Accounts != nil {
		u := services.Accounts.AnisetteURL()
		m.anisetteInput.Set(u)
		m.anisettePreset.Set(matchAnisettePreset(u, m.msgPeek().AccountAnisetteCustom()))
	}
	return m
}

func (m *Model) onUI(fn func()) {
	if m.win != nil {
		m.win.Update(fn)
		return
	}
	m.uiMu.Lock()
	defer m.uiMu.Unlock()
	fn()
}

func (m *Model) bumpAccounts() {
	m.accountsTick.Update(func(n uint64) uint64 { return n + 1 })
}

// Content is the native view. Pass it to NewWindow. Attach the created
// window before the user can open a file dialog.
func (m *Model) Content() mygo.Content { return ui.View(m.view) }

// Attach binds the window used by file dialogs and background refresh.
func (m *Model) Attach(win *mygo.Window) {
	m.win = win
	m.loadServerSettingsAsync()
}

// Open returns a Model optionally bound to win. Passing nil skips window
// attachment so headless render/tests do not start background discovery.
func Open(win *mygo.Window, services app.Services) *Model {
	m := New(services)
	if win != nil {
		m.Attach(win)
	}
	return m
}

func (m *Model) addLog(entry string) {
	m.mu.Lock()
	line := fmt.Sprintf("[%s] %s", time.Now().Format("15:04:05"), entry)
	m.rawLogs = append(m.rawLogs, line)
	if len(m.rawLogs) > 80 {
		m.rawLogs = m.rawLogs[len(m.rawLogs)-80:]
	}
	cp := append([]string(nil), m.rawLogs...)
	m.mu.Unlock()
	fmt.Fprintln(os.Stderr, line)
	m.onUI(func() {
		m.logs.Set(cp)
	})
}

func (m *Model) openHelp(topic string) {
	sec := m.section.Peek()
	if m.isTaskSection(sec) {
		m.lastTaskSection.Set(sec)
	}
	if topic != "" {
		m.startHelpGuide(topic)
		return
	}
	m.section.Set("工具")
}

func (m *Model) isTaskSection(sec string) bool {
	return sec == "文件" || sec == "差异" || sec == "交接" || sec == "维护"
}

func (m *Model) goTaskSection(sec string, stage int) {
	m.section.Set(sec)
	m.lastTaskSection.Set(sec)
	if stage > 0 {
		m.taskStage.Set(stage)
	}
}

func (m *Model) view() {
	c := ui.Current()
	ui.Effect(func() {
		switch m.appearanceMode() {
		case "light":
			c.SetTheme(shellLightTheme)
		case "dark":
			c.SetTheme(shellDarkTheme)
		default:
			c.SetThemes(shellLightTheme, shellDarkTheme)
		}
	})
	vibrancy := c.Vibrancy()
	c.Root().Style(s.When(vibrancy.Get, s.Background(s.Transparent)))

	m.shortcuts()

	ui.DynamicOn(m.effectiveLocale, func(_ string) {
		msg := m.msgPeek()
		ui.Show(func() bool { return m.section.Get() == "检查" }, func() {
			m.risk(msg)
		}, func() {
			winSize := c.Size()
			compact := func() bool {
				w := winSize.Get().Width
				return w > 0 && w < narrowWidth
			}
			attachWorkspaceDrop := func(el ui.Element) {
				dragOver := ui.NewSignal(false)
				el.OnFileDragOver(func(over bool) { dragOver.Set(over) })
				el.OnFileDrop(func(files []string) {
					if len(files) == 0 {
						return
					}
					m.dropped.Set(append([]string(nil), files...))
					m.addLog(fmt.Sprintf("dropped %d file(s)", len(files)))
					for _, f := range files {
						m.inspect(f)
					}
					m.goTaskSection("文件", 1)
				})
				el.Style(
					ui.Animate(dropZoneTransition),
					s.When(dragOver,
						s.BorderWidth(2),
						s.BorderColor(accentInkColor),
						s.Background(s.Palette.Selection),
						s.Shadow(s.BoxShadow{X: 0, Y: 0, Blur: 2, Spread: 0, Color: accentInkColor.Alpha(0.25), Inset: true}),
					),
				)
			}

			ui.Show(compact, func() {
				body := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background))
				attachWorkspaceDrop(body)
				body.Children(func() {
					m.compactTopBar(msg)
					ui.ScrollView().Key("workspace-scroll").Style(s.Grow(1), s.Width(s.Fill), s.Padding(16, 18)).Children(func() {
						m.workspace(msg, true)
					})
					m.backgroundLoginStatus(msg)
				})
				m.accountReturnOverlay(msg, true)
			}, func() {
				sideW := ui.AnimateTo(func() float32 {
					if m.sidebarCollapsed.Get() {
						return sidebarIconW
					}
					return sidebarFullW
				}, ui.Snappy)
				ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					sbCol := ui.Column().Key("sidebar-col").Style(
						s.NoShrink(true),
						s.Height(s.Fill),
						s.Overflow(s.Clip),
						s.Width(func() s.Length { return s.Px(sideW.Get()) }),
					)
					sbCol.Children(func() {
						m.sidebarView(msg)
					})
					right := ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Background(s.Palette.Background))
					attachWorkspaceDrop(right)
					right.Children(func() {
						ui.Show(func() bool {
							sec := m.section.Get()
							return sec == "准备" || sec == ""
						}, func() {
							ambientGlow()
						})
						ui.ScrollView().Key("workspace-scroll").Style(
							s.Grow(1),
							s.Width(s.Fill),
							s.Dynamic(func() s.Attr {
								winW := winSize.Get().Width
								if winW > 0 && winW < mediumWidth {
									return s.Padding(20, 22)
								}
								return s.Padding(24, 30)
							}),
						).Children(func() {
							m.workspace(msg, false)
						})
						m.backgroundLoginStatus(msg)
					})
				})
				m.accountReturnOverlay(msg, false)
			})
			m.openPathDialog(msg)
			m.helpGuideModal(msg)
			m.toolInstallConfirmModal(msg)
			m.revokeCertConfirmModal(msg)
			m.accountModals(msg)
		})
	})
}

func (m *Model) navigateToAccountForLogin(sourceKey, backSection string, backStage int) {
	m.returnTarget.Set(&accountReturnContext{
		section:   backSection,
		taskStage: backStage,
		sourceKey: sourceKey,
	})
	m.accountTab.Set(accountTabDeveloper)
	m.section.Set("账号")
}

func (m *Model) shortcuts() {
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyO, func() {
		m.openPathErr.Set("")
		m.openPathModal.Set(true)
	})
	ui.Shortcut(ui.Cmd, ui.KeyO, func() {
		m.pickIPA()
	})
}

// OpenPaths inspects one or more IPA files directly from disk without opening a file dialog.
func (m *Model) OpenPaths(paths []string) {
	var valid []string
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p != "" {
			valid = append(valid, p)
		}
	}
	if len(valid) == 0 {
		return
	}
	if m.win == nil {
		for _, p := range valid {
			m.inspect(p)
		}
		m.goTaskSection("文件", 1)
		return
	}
	m.inspectPathsAsync(valid)
}

func (m *Model) openPathDialog(msg locales.Messages) {
	ui.Dialog(m.openPathModal, func(panel ui.Element) {
		panel.Key("open-path-modal").Style(s.Width(420), s.Gap(12))
		trySubmit := func() {
			p := strings.TrimSpace(m.openPathInput.Peek())
			if p == "" {
				return
			}
			info, err := os.Stat(p)
			if err != nil || info.IsDir() {
				m.openPathErr.Set(msg.OpenPathNotFound())
				m.openPathShake.Update(func(n uint64) uint64 { return n + 1 })
			} else {
				m.openPathModal.Set(false)
				m.openPathErr.Set("")
				m.openPathInput.Set("")
				m.OpenPaths([]string{p})
			}
		}

		ui.Text(msg.OpenPathTitle()).Style(s.FontWeight(s.Bold), s.FontSize(16))
		ui.Text(msg.OpenPathDesc()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.Show(func() bool { return m.openPathErr.Get() != "" }, func() {
			ui.Text(m.openPathErr).Key("open-path-err").Role(ui.RoleStatus).Style(s.FontSize(11), s.TextColor(s.Hex("#EF4444")), feedbackBannerAttr)
		})
		input := ui.TextInput(m.openPathInput).
			Placeholder(msg.OpenPathPlaceholder()).
			OnSubmit(trySubmit).
			Key("open-path-input").
			Style(s.Width(s.Fill)).
			AutoFocus().
			Label(msg.OpenPathTitle())
		applyErrorShakeTrigger(input, m.openPathShake)
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End)).Children(func() {
			uiBtn("open-path-cancel", msg.LibraryCancel()).OnClick(func() {
				m.openPathModal.Set(false)
				m.openPathErr.Set("")
			})
			uiPrimaryBtn("open-path-confirm", msg.OpenPathConfirm()).
				Disabled(func() bool { return strings.TrimSpace(m.openPathInput.Get()) == "" }).
				OnClick(trySubmit)
		})
	})
}

func (m *Model) compactTopBar(msg locales.Messages) {
	c := ui.Current()
	bar := c.TitleBar()
	ui.Column().Style(
		s.Width(s.Fill),
		s.Background(s.Palette.Surface),
		s.BorderColor(s.Palette.Border),
		s.Dynamic(func() s.Attr {
			topPad := float32(10)
			if b := bar.Get().Bottom; b > 0 {
				topPad = b + 6
			}
			return s.Padding(topPad, 14, 10, 14)
		}),
		s.Gap(8),
		s.BorderWidth(0, 0, 1, 0),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).DragWindow().Children(func() {
			brandLogoBadge(28)
			ui.Text(msg.AppTitle()).Style(s.FontWeight(s.Bold), s.FontSize(15), s.Grow(1))
			ui.Show(func() bool {
				sec := m.section.Get()
				return (m.isTaskSection(sec) && m.narrowDetail.Get()) || (sec == "商店" && m.storeNarrowDetail.Get())
			}, func() {
				uiBtn("compact-back", "‹ "+msg.NavBack()).OnClick(func() {
					m.narrowDetail.Set(false)
					m.storeNarrowDetail.Set(false)
				})
			})
		})
		ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Width(s.Fill)).Key("compact-nav-scroll").Children(func() {
			ui.Row().Style(s.Gap(6)).Children(func() {
				navItems := []struct {
					id    string
					label string
				}{
					{"准备", msg.NavHome()},
					{"文件", msg.NavTask()},
					{"商店", msg.NavStore()},
					{"设备", msg.NavDevice()},
					{"账号", msg.NavAccount()},
					{"工具", msg.NavHelpTools()},
					{"设置", msg.NavSettings()},
				}
				for _, item := range navItems {
					item := item
					active := func() bool {
						sec := m.section.Get()
						return sec == item.id ||
							(item.id == "文件" && m.isTaskSection(sec)) ||
							(item.id == "工具" && sec == "引导")
					}
					btn := ui.ButtonBase().Key("compact-nav-"+item.id).Style(
						s.Padding(6, 12),
						s.Radius(8),
						s.Cursor(s.CursorPointer),
						s.BorderWidth(1),
						s.Dynamic(func() s.Attr {
							if active() {
								return s.Of(s.Background(s.Transparent), s.BorderColor(s.Transparent))
							}
							return s.Of(
								s.Background(s.Palette.Background),
								s.BorderColor(s.Palette.Border),
								s.Hover(s.Background(s.Palette.SurfaceHover)),
							)
						}),
						pressPoseAttr(0.975),
					).Label(item.label)
					btn.Children(func() {
						ui.Show(active, func() {
							ui.Box().Key("compact-nav-pill").Style(
								s.Position(s.Absolute),
								s.Width(s.Fill),
								s.Height(s.Fill),
								s.Radius(8),
								s.Background(s.Palette.Selection),
								s.BorderWidth(1),
								s.BorderColor(accentInkColor),
								s.ZIndex(-1),
								ui.Animate(navIndicatorTransition("compact-nav")),
							).PassThrough(true)
						})
						ui.Text(item.label).Style(
							s.FontSize(12),
							s.FontWeight(s.Bold),
							s.SingleLine(true),
							s.ZIndex(1),
							s.TextColor(func() s.Color {
								if active() {
									return accentInkColor
								}
								return s.Palette.Text
							}),
						)
					})
					btn.OnClick(func() {
						if item.id == "文件" && m.lastTaskSection.Peek() != "" {
							m.section.Set(m.lastTaskSection.Peek())
						} else {
							m.section.Set(item.id)
						}
						m.narrowDetail.Set(false)
						m.storeNarrowDetail.Set(false)
					})
				}
			})
		})
	})
}

func (m *Model) navSection() string {
	sec := m.section.Get()
	if m.isTaskSection(sec) {
		return "文件"
	}
	if sec == "引导" {
		return "工具"
	}
	if sec == "" {
		return "准备"
	}
	return sec
}

func (m *Model) navSectionPeek() string {
	sec := m.section.Peek()
	if m.isTaskSection(sec) {
		return "文件"
	}
	if sec == "引导" {
		return "工具"
	}
	if sec == "" {
		return "准备"
	}
	return sec
}

func (m *Model) sidebarView(msg locales.Messages) {
	c := ui.Current()
	vibrancy := c.Vibrancy()
	bar := c.TitleBar()
	col := ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.BorderColor(s.Palette.Border),
		s.BorderWidth(s.Pad(0, 1, 0, 0).Logical()),
		s.Dynamic(func() s.Attr {
			dark := c.Theme().Dark
			if vibrancy.Get() {
				if dark {
					return s.Background(s.Hex("#111419").Alpha(0.65))
				}
				return s.Background(s.RGBA(255, 255, 255, 0.70))
			}
			if dark {
				return s.Background(s.Palette.Surface)
			}
			return s.Background(s.Hex("#F8FAFC"))
		}),
	)
	col.Children(func() {
		sidebarLogoGlow()
		topPadAttr := s.Dynamic(func() s.Attr {
			topPad := float32(16)
			if b := bar.Get().Bottom; b > 0 {
				topPad = b + 10
			}
			if m.sidebarCollapsed.Get() {
				return s.Padding(topPad, 10, 10, 10)
			}
			return s.Padding(topPad, 12, 12, 14)
		})
		ui.Show(m.sidebarCollapsed, func() {
			ui.Column().Key("sidebar-header-col").Style(topPadAttr, s.Gap(8), s.Align(s.Center)).DragWindow().Children(func() {
				brandLogoBadge(32)
				tog := ui.ButtonBase().Key("sidebar-collapse-btn").Style(
					s.Padding(4, 8),
					s.Radius(6),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(s.Palette.SurfaceHover)),
					pressPoseAttr(0.95),
				).Label(msg.SidebarExpand())
				tog.Children(func() {
					ui.Icon(phCaretRight).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
				})
				tog.OnClick(func() {
					m.sidebarCollapsed.Set(false)
				})
			})
		}, func() {
			ui.Row().Key("sidebar-header-row").Style(topPadAttr, s.Gap(10), s.Align(s.Center)).DragWindow().Children(func() {
				brandLogoBadge(32)
				ui.Text(msg.AppTitle()).Style(s.FontWeight(s.Bold), s.FontSize(15), s.Grow(1))
				tog := ui.ButtonBase().Key("sidebar-collapse-btn").Style(
					s.Padding(4, 6),
					s.Radius(6),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(s.Palette.SurfaceHover)),
					pressPoseAttr(0.95),
				).Label(msg.SidebarCollapse())
				tog.Children(func() {
					ui.Icon(phCaretLeft).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
				})
				tog.OnClick(func() {
					m.sidebarCollapsed.Set(true)
				})
			})
		})

		sbItems := []struct {
			id      string
			regular *ui.SVG
			filled  *ui.SVG
			label   string
		}{
			{"准备", phHouse, phHouseFill, msg.NavHome()},
			{"文件", phStack, phStackFill, msg.NavTask()},
			{"商店", phImport, phImport, msg.NavStore()},
			{"设备", phDevice, phDeviceFill, msg.NavDevice()},
			{"账号", phAccount, phAccountFill, msg.NavAccount()},
			{"工具", phCompass, phCompassFill, msg.NavHelpTools()},
			{"设置", phGear, phGearFill, msg.NavSettings()},
		}

		ui.Show(m.sidebarCollapsed, func() {
			ui.Column().Style(s.Padding(6, 10), s.Gap(4), s.Grow(1), s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				for _, it := range sbItems {
					it := it
					active := func() bool {
						nav := m.navSection()
						return nav == it.id || (it.id == "准备" && nav == "")
					}
					btn := ui.ButtonBase().Key("sb-icon-"+it.id).Style(
						s.Width(42),
						s.Height(36),
						s.Radius(8),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Cursor(s.CursorPointer),
						s.When(func() bool { return !active() }, s.Hover(s.Background(s.Palette.SurfaceHover))),
						pressPoseAttr(0.96),
					).Label(it.label)
					btn.Children(func() {
						ui.Show(active, func() {
							ui.Box().Key("sb-collapsed-pill").Style(
								s.Position(s.Absolute),
								s.Width(s.Fill),
								s.Height(s.Fill),
								s.Radius(8),
								s.Background(s.Palette.Selection),
								s.ZIndex(-1),
								ui.Animate(navIndicatorTransition("sidebar-collapsed")),
							).PassThrough(true)
						})
						ui.Icon(func() *ui.SVG {
							if active() {
								return it.filled
							}
							return it.regular
						}).Style(
							s.Width(18),
							s.Height(18),
							s.ZIndex(1),
							s.TextColor(func() s.Color {
								if active() {
									return accentInkColor
								}
								return s.Palette.TextMuted
							}),
						)
					})
					btn.OnClick(func() {
						if it.id == "文件" && m.isTaskSection(m.lastTaskSection.Peek()) {
							m.section.Set(m.lastTaskSection.Peek())
						} else {
							m.section.Set(it.id)
						}
					})
				}
			})
		}, func() {
			chosenNav := ui.NewSignal(m.navSectionPeek())
			ui.Watch(m.navSection, func(sec, _ string) {
				chosenNav.Set(sec)
			})
			sb := ui.Sidebar(chosenNav, func() {
				for _, it := range sbItems {
					it := it
					active := func() bool {
						nav := m.navSection()
						return nav == it.id || (it.id == "准备" && nav == "")
					}
					row := ui.SidebarItem(it.id, it.regular, it.label).
						Style(s.Padding(8, 12), s.Gap(10), s.FontSize(14), s.Cursor(s.CursorPointer), pressPoseAttr(0.988))
					row.Children(func() {
						ui.Show(active, func() {
							ui.Box().Key("sb-active-bar").Style(
								s.Position(s.Absolute),
								s.Left(2),
								s.Top(7),
								s.Bottom(7),
								s.Width(3),
								s.Radius(1.5),
								s.Background(accentInkColor),
								ui.Animate(navIndicatorTransition("sidebar")),
							).PassThrough(true)
						})
					})
				}
			}).Style(s.Padding(6, 12), s.Gap(4), s.Grow(1), s.Width(s.Fill), s.Background(s.Transparent))
			sb.OnChange(func() {
				chosen := chosenNav.Peek()
				if chosen == "文件" && m.isTaskSection(m.lastTaskSection.Peek()) {
					m.section.Set(m.lastTaskSection.Peek())
				} else {
					m.section.Set(chosen)
				}
			})
		})

		ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12, 12, 12), s.BorderColor(s.Palette.Border), s.BorderWidth(1, 0, 0, 0)).Children(func() {
			pinInfo := func() (string, s.Color, bool, bool) {
				connected := m.hasConnectedDevice()
				hasErr := m.deviceErr.Get() != ""
				probing := m.deviceProbing.Get()
				pinText := msg.SidebarDeviceSingle()
				dotColor := s.Palette.TextMuted
				if connected {
					devName := msg.DeviceCardTitle()
					if infoName := m.deviceInfo.Get().Name; infoName != "" {
						devName = infoName
					}
					conn := "USB"
					if devs := m.devices.Get(); len(devs) > 0 && devs[0].ConnectionType != "" {
						conn = devs[0].ConnectionType
					}
					pinText = msg.SidebarDeviceConnected(devName, conn)
					dotColor = s.Hex("#10B981")
				} else if hasErr {
					dotColor = s.Hex("#EF4444")
				}
				if probing {
					pinText = msg.HelpGuideScanning()
					dotColor = accentInkColor
				}
				return pinText, dotColor, connected, probing
			}
			pinLabel := func() string {
				txt, _, _, _ := pinInfo()
				return txt
			}
			dotColorFn := func() s.Color {
				_, col, _, _ := pinInfo()
				return col
			}
			probingFn := func() bool { return m.deviceProbing.Get() }
			connectedFn := m.hasConnectedDevice

			ui.Show(m.sidebarCollapsed, func() {
				pinBtn := ui.ButtonBase().Key("sidebar-device-pin").Style(
					s.Width(42),
					s.Height(34),
					s.Radius(8),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Background(s.Palette.Selection),
					s.Cursor(s.CursorPointer),
					pressPoseAttr(0.96),
				).Label(pinLabel)
				pinBtn.Children(func() {
					statusDot("sidebar-dev-dot-collapsed", 8, dotColorFn, connectedFn, probingFn)
				})
				pinBtn.OnClick(func() {
					m.section.Set("设备")
				})
			}, func() {
				pinBtn := ui.ButtonBase().Key("sidebar-device-pin").Style(
					s.Width(s.Fill),
					s.Padding(9, 12),
					s.Radius(9),
					s.Background(s.Palette.Selection),
					s.Cursor(s.CursorPointer),
					pressPoseAttr(0.985),
				).Label(pinLabel)
				pinBtn.Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						statusDot("sidebar-dev-dot", 7, dotColorFn, connectedFn, probingFn)
						ui.Text(pinLabel).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Grow(1))
					})
				})
				pinBtn.OnClick(func() {
					m.section.Set("设备")
				})
			})
		})
	})
}

func (m *Model) workspace(msg locales.Messages, compact bool) {
	gap := float32(16)
	if compact {
		gap = 14
	}
	ui.DynamicOn(func() string {
		sec := m.section.Get()
		if sec == "" {
			return "准备"
		}
		return sec
	}, func(sec string) {
		ui.Column().Key("workspace-"+sec).Style(s.Width(s.Fill), s.Gap(gap), workspaceEnterAttr).Children(func() {
			switch sec {
			case "工具":
				m.tools(msg)
			case "引导":
				m.guide(msg)
			case "差异":
				m.diffView(msg, compact)
			case "交接":
				m.transferView(msg, compact)
			case "维护":
				m.maintainView(msg, compact)
			case "文件":
				m.filesView(msg, compact)
			case "商店":
				m.storeView(msg, compact)
			case "设备":
				m.deviceView(msg)
			case "账号":
				m.accountView(msg)
			case "设置":
				m.settingsView(msg)
			default:
				m.home(msg)
			}
		})
	})
}

func (m *Model) home(msg locales.Messages) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		ui.Text(msg.HomeHeroTitle()).Style(s.FontSize(28), s.FontWeight(s.Bold), s.Balance(true))
		ui.Text(msg.HomeHeroSubtitle()).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
	})

	m.deviceCard(msg)

	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
		primaryActionButton("import", msg.HomeStartNew(), phImport).OnClick(func() {
			m.pickIPA()
		})
		ui.Text(msg.HomeImportDragHint()).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	})

	// Continue active task card if any IPA is loaded
	ui.Dynamic(func() {
		file, ok := m.selectedArchive()
		if !ok {
			return
		}
		baseName := filepath.Base(file.path)
		name := file.report.DisplayName
		if name == "" {
			name = baseName
		}
		stageLabel := func() string { return m.currentStageSummary(msg) }
		ui.Row().Style(s.Width(s.Fill), s.Margin(2, 0, 0, 0), s.Align(s.Center)).Children(func() {
			ui.Text(msg.HomeContinueTask()).Style(s.FontWeight(s.Bold), s.FontSize(14), s.TextColor(s.Palette.TextMuted), s.Grow(1))
			ui.Show(func() bool { return len(m.archives()) == 1 }, func() {
				uiBtn("files", msg.SeeAll()).OnClick(func() {
					m.goTaskSection("文件", 1)
				})
			})
		})
		insetGroup("home-continue-group", func() {
			row := groupRow("home-continue-row", name+" · "+m.currentStageSummary(msg), func() {
				appIconBadgeHero(file, 36)
				ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
					ui.Text(name).Style(s.FontWeight(s.Bold), s.FontSize(14))
					ui.Text(stageLabel).Style(s.FontSize(12), s.TextColor(accentInkColor))
				})
			}, func() {
				ui.Text(msg.GuideContinue()).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(accentInkColor))
				ui.Icon(phCaretRight).Style(s.Width(14), s.Height(14), s.TextColor(accentInkColor))
			})
			if file.path != "" {
				row.Style(s.Radius(12), ui.Animate(sharedCardTransition("archive", file.path)))
			}
			row.OnClick(func() {
				last := m.lastTaskSection.Peek()
				if m.isTaskSection(last) {
					m.section.Set(last)
				} else {
					m.section.Set("文件")
				}
				m.narrowDetail.Set(true)
			})
		})
	})

	m.recentFiles(msg)

	// Sideloaded apps maintenance entry when device apps are queried
	ui.Dynamic(func() {
		sideloaded := m.sideloadedApps()
		if len(sideloaded) == 0 {
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.Margin(4, 0, 0, 0), s.Align(s.Center)).Children(func() {
			ui.Text(msg.HomeSideloadedMaintain()).Style(s.FontWeight(s.Bold), s.FontSize(14), s.TextColor(s.Palette.TextMuted), s.Grow(1))
		})
		insetGroup("home-maintain-group", func() {
			limit := len(sideloaded)
			if limit > 3 {
				limit = 3
			}
			for idx, a := range sideloaded[:limit] {
				idx, a := idx, a
				row := groupRow(fmt.Sprintf("home-maint-%d", idx), valueOrUnknown(msg, a.Name)+" ("+a.BundleID+")", func() {
					ui.Row().Style(s.Width(32), s.Height(32), s.Radius(8), s.Background(s.Palette.Selection), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Icon(phRefresh).Style(s.Width(16), s.Height(16), s.TextColor(accentInkColor))
					})
					ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
						ui.Text(valueOrUnknown(msg, a.Name)).Style(s.FontWeight(s.Bold), s.FontSize(13))
						monoText(a.BundleID+" · v"+valueOrUnknown(msg, a.Version)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					})
				}, nil)
				row.OnClick(func() {
					m.maintainApp.Set(valueOrUnknown(msg, a.Name))
					m.recoveryMode.Set(false)
					m.goTaskSection("维护", 5)
				})
				if idx < limit-1 {
					ui.Divider()
				}
			}
		})
	})

	// Contextual help shortcut card
	insetGroup("home-help-group", func() {
		row := groupRow("home-open-help", msg.HomeHelpSummaryTitle(), func() {
			ui.Icon(phQuestion).Style(s.Width(20), s.Height(20), s.TextColor(accentInkColor))
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				ui.Text(msg.HomeHelpSummaryTitle()).Style(s.FontWeight(s.Bold), s.FontSize(14))
				ui.Text(msg.HomeHelpSummaryDesc()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
		}, func() {
			ui.Text(msg.HomeOpenHelp()).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(accentInkColor))
			ui.Icon(phCaretRight).Style(s.Width(14), s.Height(14), s.TextColor(accentInkColor))
		})
		row.OnClick(func() {
			m.openHelp("")
		})
	})
}

func (m *Model) currentStageSummary(msg locales.Messages) string {
	switch m.taskStage.Get() {
	case 2:
		return msg.TaskStage2()
	case 3:
		return msg.TaskStage3()
	case 4:
		if m.transferState.Get() == "done" {
			return msg.HandoffStageBadgeTransferred()
		}
		if m.exportedPath.Get() != "" {
			return msg.HandoffStageBadgeExported()
		}
		return msg.TaskStage4()
	case 5:
		return msg.TaskStage5()
	default:
		return msg.TaskStage1()
	}
}

func (m *Model) deviceCard(msg locales.Messages) {
	c := ui.Current()
	targetDot := func() s.Color {
		if m.hasConnectedDevice() {
			return s.Hex("#10B981")
		}
		if m.deviceErr.Get() != "" {
			return s.Hex("#EF4444")
		}
		return s.Palette.TextMuted
	}
	cardTitle := func() string {
		if m.hasConnectedDevice() {
			if name := m.deviceInfo.Get().Name; name != "" {
				return name
			}
		}
		return msg.DeviceCardTitle()
	}
	card := ui.ButtonBase().Key("device-card").Group().Style(
		s.Width(s.Fill),
		s.Padding(16, 20),
		s.Radius(14),
		s.Background(s.Palette.Surface),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Cursor(s.CursorPointer),
		s.Dynamic(func() s.Attr {
			if c.Theme().Dark {
				return s.Of(
					s.BorderWidth(1),
					s.BorderColor(s.Palette.Border),
					s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: s.RGBA(255, 255, 255, 0.06), Inset: true}),
				)
			}
			return s.Of(
				s.BorderWidth(1),
				s.BorderColor(s.Palette.Border.Alpha(0.85)),
				s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 4, Spread: 0, Color: s.RGBA(15, 23, 42, 0.05)}),
			)
		}),
		pressPoseAttr(0.992),
		ui.Animate(sharedCardTransition("device", "primary")),
	).Label(func() string {
		return cardTitle() + " · " + m.deviceStatusText(msg) + " · " + m.sideStoreSummaryText(msg)
	})

	card.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Center)).Children(func() {
			ui.Image(phoneBadgeSVG).Style(s.Width(32), s.Height(54))
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(cardTitle).Style(s.FontWeight(s.Bold), s.FontSize(16))
					statusDot("home-dev-dot", 8, targetDot, m.hasConnectedDevice, func() bool { return m.deviceProbing.Get() })
				})
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Text(func() string { return m.deviceStatusText(msg) }).Key("device").Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
					ui.Text("·").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					ui.Text(func() string { return m.sideStoreSummaryText(msg) }).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				})
			})
			rowCaret(16)
		})
	})
	card.OnClick(func() {
		m.section.Set("设备")
	})
}

func (m *Model) recentFiles(msg locales.Messages) {
	ui.Dynamic(func() {
		files := m.archives()
		if len(files) == 1 {
			// Already shown in "Continue Current Task" right above; avoid repeating the exact same item.
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.Margin(4, 0, 0, 0), s.Align(s.Center)).Children(func() {
			ui.Text(msg.RecentFiles()).Style(s.FontWeight(s.Bold), s.FontSize(14), s.TextColor(s.Palette.TextMuted), s.Grow(1))
			uiBtn("files", msg.SeeAll()).OnClick(func() {
				m.goTaskSection("文件", 1)
			})
		})
		if len(files) == 0 {
			insetGroup("recent-empty-group", func() {
				ui.Row().Style(s.Width(s.Fill), s.Padding(14, 16), s.Gap(10), s.Align(s.Center)).Children(func() {
					ui.Image(phPackageDuotone).Style(s.Width(22), s.Height(22), s.TextColor(s.Palette.TextMuted))
					ui.Text(msg.NoRecentFiles()).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(13))
				})
			})
			return
		}
		limit := len(files)
		if limit > 3 {
			limit = 3
		}
		selFile, hasSel := m.selectedArchive()
		seenPaths := map[string]bool{}
		if hasSel {
			seenPaths[selFile.path] = true
		}
		insetGroup("recent-files-group", func() {
			for i := 0; i < limit; i++ {
				i, file := i, files[i]
				baseName := filepath.Base(file.path)
				name := file.report.DisplayName
				if name == "" {
					name = baseName
				}
				sub := msg.LibraryFileInfo(baseName, valueOrUnknown(msg, file.report.Version))
				if file.sizeBytes > 0 {
					sub = sub + " · " + formatBytes(file.sizeBytes)
				}
				canMatch := file.path != "" && !seenPaths[file.path]
				if canMatch {
					seenPaths[file.path] = true
				}
				row := groupRow(fmt.Sprintf("recent-%d", i), name, func() {
					if canMatch {
						appIconBadgeHero(file, 36)
					} else {
						appIconBadge(file, 36)
					}
					ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
						ui.Text(name).Style(s.FontWeight(s.Bold), s.FontSize(14))
						monoText(sub).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					})
				}, nil).Description(sub)
				if canMatch {
					row.Style(s.Radius(12), ui.Animate(sharedCardTransition("archive", file.path)))
				}
				row.OnClick(func() {
					m.selectArchiveIndex(i)
					m.goTaskSection("文件", 1)
					m.narrowDetail.Set(true)
				})
				if i < limit-1 {
					ui.Divider()
				}
			}
		})
	})
}

func (m *Model) choiceNote(msg locales.Messages) {
	ui.Dynamic(func() {
		if m.exporting.Get() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Spinner().Label(msg.DiffExporting())
				ui.Text(msg.DiffExporting()).Style(s.FontSize(12), s.TextColor(accentInkColor))
			})
			return
		}
		if expErr := m.exportErr.Get(); expErr != "" {
			ui.Text(msg.DiffExportFailed(friendlyError(msg, expErr))).Key("export-err").Style(s.FontSize(12), s.TextColor(s.Hex("#EF4444")))
			return
		}
		if expMsg := m.exportMsg.Get(); expMsg != "" {
			ui.Column().Key("export-ok-box").Style(
				s.Width(s.Fill),
				s.Padding(10, 12),
				s.Gap(8),
				s.Radius(10),
				s.Background(s.Palette.Selection),
				s.BorderWidth(1),
				s.BorderColor(s.Hex("#10B981")),
			).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Icon(phCheckCircleFill).Style(s.Width(16), s.Height(16), s.TextColor(s.Hex("#10B981")))
					ui.Text(expMsg).Key("export-ok").Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.Grow(1))
				})
				ui.Show(func() bool { return m.exportedPath.Get() != "" }, func() {
					uiBtn("export-handoff-now", msg.TransferAfterExportAction()).OnClick(func() {
						m.goTaskSection("交接", 4)
					})
				})
			})
			return
		}
		note := m.dialogNote.Get()
		saved := m.saved.Get()
		chosen := m.chosen.Get()
		if note == "" && saved == "" && len(chosen) == 0 {
			return
		}
		text := note
		switch {
		case saved != "":
			text = msg.DialogWillSaveTo(saved)
		case len(chosen) > 0:
			text = msg.DialogSelectedFiles(len(chosen))
		}
		ui.Text(text).Key("choice").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	})
}

func (m *Model) ime(msg locales.Messages) {
	ui.Text(msg.DiffDisplayName()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	field := ui.TextInput(m.query).Placeholder(msg.DiffDisplayNamePlaceholder())
	composing := field.Composing
	field.Key("display-name").Style(s.Width(s.Fill)).Label(msg.DiffDisplayName())
	ui.Show(composing, func() {
		ui.Text("…").Key("composition")
	})
}

func (m *Model) risk(msg locales.Messages) {
	open := ui.NewSignal(true)
	ui.Watch(open.Get, func(on, prev bool) {
		if !on && prev {
			m.section.Set("准备")
		}
	})
	ui.Dialog(open, func(panel ui.Element) {
		panel.Key("risk-dialog")
		ui.Text(msg.RiskTitle()).Style(s.FontWeight(s.Bold))
		ui.Text(msg.RiskBody())
		uiPrimaryBtn("risk-ok", msg.RiskAck()).OnClick(func() {
			open.Set(false)
			m.section.Set("准备")
		})
	})
}

func (m *Model) pickIPA() {
	if m.win == nil {
		m.dialogNote.Set(m.msgPeek().DialogNoWindowOpen())
		return
	}
	win := m.win
	title := m.msgPeek().ImportIPA()
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:   win,
			Title:    title,
			Filters:  []mygo.FileFilter{{Name: "iOS App", Extensions: []string{"ipa"}}},
			Multiple: true,
		})
		win.Update(func() {
			msg := m.msgPeek()
			switch {
			case err != nil:
				m.dialogNote.Set(msg.DialogOpenFailed(friendlyError(msg, err.Error())))
				m.chosen.Set(nil)
			case len(paths) == 0:
				m.dialogNote.Set(msg.DialogOpenCanceled())
				m.chosen.Set(nil)
			default:
				m.dialogNote.Set("")
				m.chosen.Set(append([]string(nil), paths...))
				m.inspectPathsAsync(paths)
			}
		})
	}()
}

// SaveCopy asks where to write a new IPA. Cancel leaves the path empty.
func (m *Model) SaveCopy() {
	if m.win == nil {
		m.dialogNote.Set(m.msgPeek().DialogNoWindowSave())
		return
	}
	win := m.win
	msg := m.msgPeek()
	defaultName := msg.DialogExportDefaultFilename()
	if file, ok := m.selectedArchivePeek(); ok {
		base := filepath.Base(file.path)
		ext := filepath.Ext(base)
		stem := base[:len(base)-len(ext)]
		if stem != "" {
			defaultName = stem + "-koiside.ipa"
		}
	}
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      win,
			Title:       msg.DiffExportBtn(),
			DefaultPath: defaultName,
			Filters:     []mygo.FileFilter{{Name: "iOS App", Extensions: []string{"ipa"}}},
		})
		win.Update(func() {
			curMsg := m.msgPeek()
			switch {
			case err != nil:
				m.dialogNote.Set(curMsg.DialogSaveFailed(friendlyError(curMsg, err.Error())))
				m.saved.Set("")
			case path == "":
				m.dialogNote.Set(curMsg.DialogSaveCanceled())
				m.saved.Set("")
			default:
				m.dialogNote.Set("")
				m.saved.Set(path)
				m.exportSelectedAsync(path)
			}
		})
	}()
}

func accent(dark bool) string {
	if dark {
		return accentDark
	}
	return accentLight
}
