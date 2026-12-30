package shell

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	app "koiside/internal/desktop/app"
	"koiside/locales"
	"koiside/pkg/account"
	"koiside/pkg/appleauth"
	"koiside/pkg/appstore"
	"koiside/pkg/device"
	"koiside/pkg/devportal"
	"koiside/pkg/installer"
	"koiside/pkg/ipa"
)

func newTest(t *testing.T, dark bool) (*Model, *ui.Tester) {
	t.Helper()
	m := Open(nil, app.New())
	tt := ui.NewTester(m.view, 1180, 860)
	if dark {
		tt.SetDark(true)
	}
	t.Cleanup(func() {
		if u := tt.Untracked(); len(u) > 0 {
			t.Errorf("untracked reads: %v", u)
		}
		if o := tt.OwnedWrites(); len(o) > 0 {
			t.Errorf("owned writes: %v", o)
		}
		if s := tt.StaticEffects(); len(s) > 0 {
			t.Errorf("static effects: %v", s)
		}
	})
	return m, tt
}

func TestFriendlyErrorDistinguishesDeviceAndAppleDisconnects(t *testing.T) {
	msg := locales.In("en")
	if got := friendlyError(msg, "device: upload to PublicStaging/LiveContainer.app: EOF"); got != msg.ErrFriendlyDeviceDisconnected() {
		t.Fatalf("unexpected device upload error: %q", got)
	}
	if got := friendlyError(msg, "appleauth: GrandSlam request failed: EOF"); got != msg.ErrFriendlyNetwork() {
		t.Fatalf("unexpected Apple connection error: %q", got)
	}
}

func TestHomeShowsNextStep(t *testing.T) {
	m, tt := newTest(t, false)
	if err := tt.Click("侧载新的 App"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("还没有导入 IPA") || !tt.HasText("设备：未连接") || !tt.HasText("打开侧载帮助") {
		t.Fatalf("texts %q", tt.Texts())
	}
	if m.services.Accounts.Store().SignedIn() {
		t.Fatal("store session is signed in")
	}
}

func TestRecentFileOpensDetail(t *testing.T) {
	file := filepath.Join(t.TempDir(), "sample.ipa")
	if err := os.WriteFile(file, []byte("not an ipa"), 0o644); err != nil {
		t.Fatal(err)
	}
	m, tt := newTest(t, false)
	if tt.HasText("把 IPA 拖到这里") {
		t.Fatal("home should not render duplicate drop zone")
	}
	box, ok := tt.Find("侧载新的 App")
	if !ok {
		t.Fatal("primary import button missing")
	}
	if !tt.DropFiles(ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2}, file) {
		t.Fatal("drop was not accepted")
	}
	if err := tt.Click("sample.ipa"); err != nil {
		t.Fatal(err)
	}
	if m.section.Peek() != "文件" || !tt.HasText("无法读取此 IPA") {
		t.Fatalf("section %s texts %q", m.section.Peek(), tt.Texts())
	}
}

func TestHelpGuideCanBeClosedAndStepped(t *testing.T) {
	m, tt := newTest(t, false)
	for _, action := range []struct{ button, text string }{
		{"侧载帮助", "侧载帮助与配套工具"},
		{"SideStore 设置与恢复", "第 1 步，共 3 步"},
		{"下一步 →", "第 2 步，共 3 步"},
		{"上一步", "第 1 步，共 3 步"},
		{"下一步 →", "第 2 步，共 3 步"},
		{"下一步 →", "第 3 步，共 3 步"},
		{"完成", "侧载帮助与配套工具"},
		{"SideStore 设置与恢复", "第 1 步，共 3 步"},
		{"关闭", "侧载帮助与配套工具"},
	} {
		if err := tt.Click(action.button); err != nil {
			t.Fatal(err)
		}
		if !tt.HasText(action.text) {
			t.Fatalf("after %q, expected %q, got %q", action.button, action.text, tt.Texts())
		}
	}
	if m.section.Peek() != "工具" || tt.HasText("第 1 步，共 3 步") {
		t.Fatalf("closing the guide should leave the help page, got %q", tt.Texts())
	}
}

func TestRiskDialogHidesTheWindow(t *testing.T) {
	m, tt := newTest(t, true)
	m.section.Set("检查")
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "知道了"); !ok {
		t.Fatal("dialog button missing")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "侧载新的 App"); ok {
		t.Fatal("import stays exposed behind the dialog")
	}
	if err := tt.Click("知道了"); err != nil {
		t.Fatal(err)
	}
	if m.section.Peek() != "准备" {
		t.Fatalf("section %s", m.section.Peek())
	}
}

func TestDeviceAndTransferStayDistinct(t *testing.T) {
	m, tt := newTest(t, false)
	m.SetDevices([]device.Device{{ID: 1, ConnectionType: "USB"}}, nil)
	m.SetTransfer("sample.ipa", device.Transfer{Path: "Documents/sample.ipa"}, nil)
	m.section.Set("交接")
	m.taskStage.Set(4)
	tt.Frame()
	if !tt.HasText("交接：文件已传送，尚未安装") || tt.HasText("已检测到匹配应用") {
		t.Fatalf("texts %q", tt.Texts())
	}
	m.section.Set("设备")
	tt.Frame()
	if !tt.HasText("设备：USB 已连接") {
		t.Fatalf("device texts %q", tt.Texts())
	}
}

type fakeTransfer struct{ err error }

func (f fakeTransfer) PutIPA(string) (device.Transfer, error) {
	if f.err != nil {
		return device.Transfer{}, f.err
	}
	return device.Transfer{Path: "Documents/sample.ipa", SHA256: "abc"}, nil
}

type recordingTransfer struct {
	err        error
	lastSource string
}

func (f *recordingTransfer) PutIPA(source string) (device.Transfer, error) {
	f.lastSource = source
	if f.err != nil {
		return device.Transfer{}, f.err
	}
	return device.Transfer{Path: "/Documents/" + filepath.Base(source), SHA256: "abc"}, nil
}

func TestHandoffUsesExportedPathWhenPresent(t *testing.T) {
	m, tt := newTest(t, false)
	tr := &recordingTransfer{}
	m.mu.Lock()
	m.transferrer = tr
	m.mu.Unlock()
	m.devices.Set([]device.Device{{ID: 1, ConnectionType: "USB"}})
	m.files.Set([]archiveState{{path: "/tmp/orig.ipa", ready: true}})
	m.exportedPath.Set("/tmp/edited-koiside.ipa")
	m.section.Set("交接")
	m.taskStage.Set(4)
	tt.Frame()
	if err := tt.Click("传送到 SideStore"); err != nil {
		t.Fatal(err)
	}
	if tr.lastSource != "/tmp/edited-koiside.ipa" {
		t.Fatalf("expected exportedPath to be transferred, got %q", tr.lastSource)
	}
	if !tt.HasText("交接：文件已传送，尚未安装") || !tt.HasText("edited-koiside.ipa") {
		t.Fatalf("texts %q", tt.Texts())
	}
}
func TestDeviceViewRendersDisconnectedAndConnected(t *testing.T) {
	m, tt := newTest(t, false)
	m.section.Set("设备")
	tt.Frame()
	if !tt.HasText("设备未连接") || !tt.HasText("离线使用") {
		t.Fatalf("disconnected texts %q", tt.Texts())
	}

	m.SetDevices([]device.Device{{ID: 1, ConnectionType: "USB"}}, nil)
	tt.Frame()
	if !tt.HasText("设备：USB 已连接") || !tt.HasText("SideStore") || !tt.HasText("运行状态未知") {
		t.Fatalf("connected texts %q", tt.Texts())
	}
	if err := tt.Click("查看工具指引"); err != nil {
		t.Fatal(err)
	}
	if m.section.Peek() != "设备" || !tt.HasText("第 1 步，共 3 步") {
		t.Fatalf("expected the setup guide over Device, got %q", tt.Texts())
	}
}

func TestHelpAndToolsHubRendersTroubleshootingAndOfficialSources(t *testing.T) {
	m, tt := newTest(t, false)
	m.section.Set("工具")
	tt.Frame()
	if !tt.HasText("SideStore") || !tt.HasText("LocalDevVPN") || !tt.HasText("LiveContainer") {
		t.Fatalf("tools view missing guides: %q", tt.Texts())
	}
	if !tt.HasText("设备连不上，或未弹出“信任”") || !tt.HasText("App 快到期或刷新失败") {
		t.Fatalf("help hub missing troubleshooting topics: %q", tt.Texts())
	}
}

func TestSettingsViewAllowsThemeAndLanguageToggle(t *testing.T) {
	m, tt := newTest(t, false)
	m.section.Set("设置")
	tt.Frame()
	if !tt.HasText("外观") || !tt.HasText("跟随系统") || !tt.HasText("隐私与本地数据") {
		t.Fatalf("settings missing items: %q", tt.Texts())
	}
	if err := tt.Click("深色"); err != nil {
		t.Fatal(err)
	}
	if m.appearanceMode() != "dark" {
		t.Fatalf("expected dark theme, got %s", m.appearanceMode())
	}
	if err := tt.Click("浅色"); err != nil {
		t.Fatal(err)
	}
	if m.appearanceMode() != "light" {
		t.Fatalf("expected light theme, got %s", m.appearanceMode())
	}

	// Switch language to English live
	if err := tt.Click("English"); err != nil {
		t.Fatal(err)
	}
	if m.currentLanguage() != "en" {
		t.Fatalf("expected en language, got %s", m.currentLanguage())
	}
	if !tt.HasText("Settings") || !tt.HasText("Appearance") || !tt.HasText("Logs stay on this Mac") {
		t.Fatalf("english settings missing: %q", tt.Texts())
	}
	if err := tt.Click("Home"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Install your own app on iPhone") || !tt.HasText("Sideload New App") {
		t.Fatalf("english home missing: %q", tt.Texts())
	}

	// Switch language to Spanish live
	if err := tt.Click("Ajustes"); err != nil {
		// From Home (English), open Settings first
		if err := tt.Click("Settings"); err != nil {
			t.Fatal(err)
		}
	}
	if err := tt.Click("Español"); err != nil {
		t.Fatal(err)
	}
	if m.currentLanguage() != "es" {
		t.Fatalf("expected es language, got %s", m.currentLanguage())
	}
	if !tt.HasText("Ajustes") || !tt.HasText("Apariencia") || !tt.HasText("Los registros permanecen en este Mac") {
		t.Fatalf("spanish settings missing: %q", tt.Texts())
	}

	// Switch back to Chinese
	if err := tt.Click("简体中文"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("设置") || !tt.HasText("外观") {
		t.Fatalf("zh-Hans settings missing: %q", tt.Texts())
	}
}

func TestTesterLocaleFollowsSystemWhenUnset(t *testing.T) {
	_, tt := newTest(t, false)
	tt.SetLocale("en")
	if !tt.HasText("Install your own app on iPhone") || !tt.HasText("Sideload Task") {
		t.Fatalf("expected English via Tester.SetLocale, got %q", tt.Texts())
	}
	tt.SetLocale("es")
	if !tt.HasText("Instala tu propia app en iPhone") || !tt.HasText("Tarea de sideload") {
		t.Fatalf("expected Spanish via Tester.SetLocale, got %q", tt.Texts())
	}
	tt.SetLocale("zh-Hans")
	if !tt.HasText("把想用的 App 装到 iPhone") || !tt.HasText("侧载任务") {
		t.Fatalf("expected Chinese via Tester.SetLocale, got %q", tt.Texts())
	}
}

func TestEndToEndTaskFlowRoutePrepareConflictHandoffVerifyAndMaintain(t *testing.T) {
	m, tt := newTest(t, false)
	m.SetSnapshot(device.Snapshot{
		Device: device.Device{ID: 1, UDID: "UDID-1", ConnectionType: "USB"},
		Info:   device.Info{Name: "Lumia1530", Version: "27.0.1", Type: "iPhone13,3"},
		Apps: []device.InstalledApp{
			{BundleID: "com.SideStore.SideStore.8K49", Name: "SideStore", Version: "0.7.0", TeamID: "8K49", Signer: "iPhone Developer: test"},
			{BundleID: "com.example.orbit.8K49", Name: "Orbit", Version: "1.1.0", TeamID: "8K49", Signer: "iPhone Developer: test"},
		},
		SideStore:     &device.InstalledApp{BundleID: "com.SideStore.SideStore.8K49", Name: "SideStore", Version: "0.7.0", TeamID: "8K49"},
		SideStoreDocs: []string{"Orbit.ipa"},
		USBVerified:   true,
	}, nil)
	m.mu.Lock()
	m.transferrer = fakeTransfer{}
	m.mu.Unlock()
	m.files.Set([]archiveState{
		{
			path:  "Orbit.ipa",
			ready: true,
			report: ipa.Report{
				DisplayName: "Orbit",
				BundleID:    "com.example.orbit",
				Version:     "1.2.0",
			},
		},
	})
	m.section.Set("文件")
	m.taskStage.Set(1)
	tt.Frame()

	// Stage 1 -> Stage 2 (Route selection)
	if !tt.HasText("可以继续准备") {
		t.Fatalf("stage 1 ready banner missing: %q", tt.Texts())
	}
	if err := tt.Click("选择安装方式"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("选择适合你的安装方式") {
		t.Fatalf("stage 2 missing: %q", tt.Texts())
	}
	// Evaluate LiveContainer
	if err := tt.Click("在 LiveContainer 里运行"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("选择安装在 LiveContainer 里面还是外面") {
		t.Fatalf("LiveContainer placement missing: %q", tt.Texts())
	}
	// Choose SideStore route and continue to Stage 3
	if err := tt.Click("独立安装 · 免费个人签名（推荐）"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("按此路线继续"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("要修改这个 IPA 吗？") || !tt.HasText("设备上已存在匹配标识：Orbit (com.example.orbit.8K49 · v1.1.0)") {
		t.Fatalf("stage 3 prepare or conflict missing: %q", tt.Texts())
	}

	// Continue as-is -> Stage 4 (Handoff & Verify)
	if err := tt.Click("按原样交接"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("交接与安装确认") || !tt.HasText("设备已检测到安装") {
		t.Fatalf("stage 4 verify missing: %q", tt.Texts())
	}

	// User confirms -> Stage 5 (Maintain & Recovery)
	if err := tt.Click("我已确认安装，查看续签维护"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("维护与 7 天续签") {
		t.Fatalf("stage 5 maintain missing: %q", tt.Texts())
	}
	if err := tt.Click("刷新失败或已到期？"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(m.msgPeek().MaintainRecoveryTitle()) || !tt.HasText(m.msgPeek().MaintainRecoveryLCBtn()) {
		t.Fatalf("recovery view missing: %q", tt.Texts())
	}
}

func TestDiffViewShowsBeforeAfterComparisonAndAdvancedRemoval(t *testing.T) {
	m, tt := newTest(t, false)
	m.files.Set([]archiveState{
		{
			path:  "Orbit.ipa",
			ready: true,
			report: ipa.Report{
				DisplayName: "Orbit",
				BundleID:    "com.example.orbit",
				Version:     "1.2.0",
				Components: []ipa.Component{
					{Path: "Payload/Orbit.app", Kind: "app", BundleID: "com.example.orbit"},
					{Path: "Payload/Orbit.app/PlugIns/Widget.appex", Kind: "extension", BundleID: "com.example.orbit.widget"},
				},
			},
		},
	})
	m.editName.Set("Orbit Lab")
	m.editBundleID.Set("com.example.orbitlab")
	m.section.Set("文件")
	m.taskStage.Set(1)
	tt.Frame()

	// Toggle advanced details collapsible and mark extension for removal via Switch
	if err := tt.Click("高级详情"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(250 * time.Millisecond)
	sw, ok := tt.AccessByRole(ui.RoleSwitch, "移除：Payload/Orbit.app/PlugIns/Widget.appex (扩展)")
	if !ok {
		t.Fatalf("removal switch missing, texts: %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: sw.Bounds.X + sw.Bounds.W/2, Y: sw.Bounds.Y + sw.Bounds.H/2})
	if err := tt.Click("准备修改与导出"); err != nil {
		t.Fatal(err)
	}

	if !tt.HasText("修改差异") || !tt.HasText("预览变更") || !tt.HasText("修改前") || !tt.HasText("修改后") {
		t.Fatalf("diff view missing before/after: %q", tt.Texts())
	}
	if !tt.HasText("修改后需要重新签名") || !tt.HasText("移除") {
		t.Fatalf("diff view missing warning or removal item: %q", tt.Texts())
	}
	tt.Scroll(ui.Point{X: 400, Y: 400}, 0, 200)
	tt.Frame()
	if err := tt.Click("返回"); err != nil {
		t.Fatal(err)
	}
	if m.section.Peek() != "文件" || m.taskStage.Peek() != 3 {
		t.Fatalf("expected back to stage 3 prepare choice, got section=%s stage=%d", m.section.Peek(), m.taskStage.Peek())
	}
}

func TestEncryptedAndCheckingStates(t *testing.T) {
	m, tt := newTest(t, true)
	m.files.Set([]archiveState{
		{
			path:  "StoreApp.ipa",
			ready: true,
			report: ipa.Report{
				DisplayName: "StoreApp",
				BundleID:    "com.example.store",
				Findings: []ipa.Finding{
					{Code: "fairplay", Severity: ipa.Block, Detail: "encrypted"},
				},
			},
		},
	})
	m.section.Set("文件")
	m.taskStage.Set(1)
	tt.Frame()
	if !tt.HasText("IPA 已加密（FairPlay）") || !tt.HasText("选择其他 IPA") {
		t.Fatalf("encrypted state missing: %q", tt.Texts())
	}
	if err := tt.Click("查看详情"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("检查记录：") {
		t.Fatalf("encrypted details did not expand: %q", tt.Texts())
	}

	// Checking state with cancel
	m.inspecting.Set(true)
	m.inspectName.Set("Checking.ipa")
	tt.Frame()
	if !tt.HasText("正在检查 IPA…") || !tt.HasText("Checking.ipa") {
		t.Fatalf("checking state missing: %q", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if m.inspecting.Peek() {
		t.Fatal("inspecting should be false after cancel")
	}
}

func TestNarrowWindowSwitchesToCompactNavigationAndDetailBack(t *testing.T) {
	m, tt := newTest(t, false)
	m.files.Set([]archiveState{
		{
			path:  "Orbit.ipa",
			ready: true,
			report: ipa.Report{
				DisplayName: "Orbit",
				BundleID:    "com.example.orbit",
				Version:     "1.2.0",
			},
		},
	})
	m.section.Set("文件")
	m.taskStage.Set(1)

	tt.Resize(640, 560)
	if err := tt.Click("Orbit"); err != nil {
		t.Fatal(err)
	}
	if !m.narrowDetail.Peek() || !tt.HasText("‹ 返回") {
		t.Fatalf("expected narrow detail mode with back button, texts %q", tt.Texts())
	}
	if err := tt.Click("‹ 返回"); err != nil {
		t.Fatal(err)
	}
	if m.narrowDetail.Peek() {
		t.Fatal("expected narrowDetail=false after back")
	}
}

func TestSetSnapshotDisplaysDetectedToolsAndApps(t *testing.T) {
	m, tt := newTest(t, false)
	m.SetSnapshot(device.Snapshot{
		Device: device.Device{ID: 1, UDID: "UDID-1", ConnectionType: "USB"},
		Info:   device.Info{Name: "Lumia1530", Version: "27.0.1", Build: "24A446", Type: "iPhone13,3"},
		Apps: []device.InstalledApp{
			{BundleID: "com.SideStore.SideStore.8K49", Name: "SideStore", Version: "0.7.0", TeamID: "8K49", Signer: "iPhone Developer: test"},
			{BundleID: "com.jkcoxson.LocalDevVPN", Name: "LocalDevVPN", Version: "1.3.0"},
		},
		SideStore:     &device.InstalledApp{BundleID: "com.SideStore.SideStore.8K49", Name: "SideStore", Version: "0.7.0", TeamID: "8K49"},
		LocalDevVPN:   &device.InstalledApp{BundleID: "com.jkcoxson.LocalDevVPN", Name: "LocalDevVPN", Version: "1.3.0"},
		SideStoreDocs: []string{"Aidoku-v0.9.ipa"},
		USBVerified:   true,
	}, nil)
	tt.Frame()

	if !tt.HasText("Lumia1530") || !tt.HasText("SideStore: 已检测到") {
		t.Fatalf("home snapshot missing: %q", tt.Texts())
	}
	if err := tt.Click("设备"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("型号：iPhone13,3 · 系统：27.0.1 (24A446)") || !tt.HasText("已检测到 (0.7.0) · 运行状态未知") {
		t.Fatalf("device snapshot missing: %q", tt.Texts())
	}
	if !tt.HasText("USB 文件共享就绪 · 文稿容器可访问") {
		t.Fatalf("sidestore status missing: %q", tt.Texts())
	}
	if err := tt.Click("文稿与传输"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("SideStore 文稿目录 (/Documents)") || !tt.HasText("Aidoku-v0.9.ipa") {
		t.Fatalf("docs tree missing: %q", tt.Texts())
	}
	if tt.HasText("文稿容器可读") {
		t.Fatalf("sidestore status should not dump filenames inline: %q", tt.Texts())
	}
}

func TestDarkToLightSwitchResetsAllThemeTokens(t *testing.T) {
	m, tt := newTest(t, true)
	m.section.Set("设置")
	m.appearance.Set("dark")
	tt.Frame()

	if err := tt.Click("浅色"); err != nil {
		t.Fatal(err)
	}
	if m.appearanceMode() != "light" {
		t.Fatalf("expected light mode, got %s", m.appearanceMode())
	}
	// Check rendered pixel background on top-right workspace is light (#F3F5F8) and not dark (#111419)
	img := ui.Render(m.view, 960, 640, 1)
	c := img.RGBAAt(600, 30)
	if c.R < 220 || c.G < 220 || c.B < 220 {
		t.Fatalf("expected light background pixel after dark->light switch, got %+v", c)
	}

	// Verify dark mode switches back to dark background
	if err := tt.Click("深色"); err != nil {
		t.Fatal(err)
	}
	imgDark := ui.Render(m.view, 960, 640, 1)
	cd := imgDark.RGBAAt(600, 30)
	if cd.R > 40 || cd.G > 45 || cd.B > 55 {
		t.Fatalf("expected dark background pixel after light->dark switch, got %+v", cd)
	}
}

func TestDeviceDocTreeAndAppSearchFilter(t *testing.T) {
	m, tt := newTest(t, false)
	m.SetSnapshot(device.Snapshot{
		Device: device.Device{ID: 1, UDID: "UDID-1", ConnectionType: "USB"},
		Info:   device.Info{Name: "Lumia1530", Version: "27.0.1", Type: "iPhone13,3"},
		Apps: []device.InstalledApp{
			{BundleID: "com.SideStore.SideStore.8K49", Name: "SideStore", Version: "0.7.0", TeamID: "8K49", Signer: "iPhone Developer: test"},
			{BundleID: "com.tencent.xin", Name: "微信", Version: "8.0.80", TeamID: "HKB8"},
			{BundleID: "com.jkcoxson.LocalDevVPN", Name: "LocalDevVPN", Version: "1.3.0"},
		},
		SideStore:     &device.InstalledApp{BundleID: "com.SideStore.SideStore.8K49", Name: "SideStore", Version: "0.7.0", TeamID: "8K49"},
		LocalDevVPN:   &device.InstalledApp{BundleID: "com.jkcoxson.LocalDevVPN", Name: "LocalDevVPN", Version: "1.3.0"},
		SideStoreDocs: []string{"Apps", "Aidoku-v0.9.ipa"},
		SideStoreTree: []device.DocEntry{
			{
				Name:  "Apps",
				Path:  "/Documents/Apps",
				IsDir: true,
				Children: []device.DocEntry{
					{Name: "NestedApp.ipa", Path: "/Documents/Apps/NestedApp.ipa", Size: 2048},
				},
			},
			{Name: "Aidoku-v0.9.ipa", Path: "/Documents/Aidoku-v0.9.ipa", Size: 4096},
		},
		USBVerified: true,
	}, nil)
	m.section.Set("设备")
	tt.Frame()
	if err := tt.Click("文稿与传输"); err != nil {
		t.Fatal(err)
	}

	if !tt.HasText("Apps") || tt.HasText("NestedApp.ipa") {
		t.Fatalf("expected collapsed nested dir initially, texts: %q", tt.Texts())
	}
	if err := tt.Click("Apps"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("NestedApp.ipa") {
		t.Fatalf("expected expanded folder contents, texts: %q", tt.Texts())
	}

	// All apps visible initially, filter by search query
	if err := tt.Click("已安装应用"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("微信") || !tt.HasText("LocalDevVPN") {
		t.Fatalf("expected all apps shown in default All filter, texts: %q", tt.Texts())
	}
	m.appQuery.Set("com.tencent")
	tt.Frame()
	if !tt.HasText("微信") || tt.HasText("com.jkcoxson.LocalDevVPN") {
		t.Fatalf("expected search filter to keep WeChat only, texts: %q", tt.Texts())
	}

	// Switch to sideloaded filter where WeChat (App Store) is excluded
	m.appQuery.Set("")
	m.appFilter.Set(1)
	tt.Frame()
	if tt.HasText("微信") || !tt.HasText("SideStore") {
		t.Fatalf("expected sideloaded filter to exclude App Store WeChat, texts: %q", tt.Texts())
	}
}

func TestExportLogsToFile(t *testing.T) {
	m, tt := newTest(t, false)
	m.addLog("sample diagnostic line")
	out := filepath.Join(t.TempDir(), "koiside-logs.txt")
	if err := m.ExportLogsTo(out); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "sample diagnostic line") {
		t.Fatalf("exported log missing content: %q", string(data))
	}
	m.section.Set("设置")
	tt.Frame()
	if !tt.HasText("日志已导出：" + out) {
		t.Fatalf("settings missing export status: %q", tt.Texts())
	}
}

type fakeAccountManager struct {
	signedIn    bool
	email       string
	fullName    string
	anisetteURL string
	saved       []string
}

func (f *fakeAccountManager) Store() account.StoreSession { return account.Unavailable{}.Store() }
func (f *fakeAccountManager) SignInStore(context.Context, string, string, account.StoreCodeFunc) error {
	return nil
}
func (f *fakeAccountManager) RestoreStoreSession(context.Context) error { return nil }
func (f *fakeAccountManager) SignOutStore()                             {}
func (f *fakeAccountManager) SwitchStoreAccount(string) error           { return nil }
func (f *fakeAccountManager) ForgetStoreAccount(string) error           { return nil }
func (f *fakeAccountManager) SavedStoreAccounts() []account.StoreAccountSummary {
	return nil
}
func (f *fakeAccountManager) StoreClient() *appstore.Client { return appstore.NewClient() }
func (f *fakeAccountManager) UpdateStoreCookies(string, []appstore.Cookie) {
}
func (f *fakeAccountManager) Developer() account.DeveloperSession {
	return fakeDevSess{f: f}
}
func (f *fakeAccountManager) SignInDeveloper(_ context.Context, email, _ string, remember bool, on2FA appleauth.TwoFactorFunc) error {
	if on2FA != nil {
		resp, err := on2FA(context.Background(), appleauth.TwoFactorPrompt{})
		if err != nil {
			return err
		}
		if resp.Action == appleauth.ActionAbort {
			return context.Canceled
		}
	}
	f.signedIn = true
	f.email = email
	if remember {
		f.saved = append(f.saved, email)
	}
	return nil
}
func (f *fakeAccountManager) SignInSavedDeveloper(ctx context.Context, email string, on2FA appleauth.TwoFactorFunc) error {
	return f.SignInDeveloper(ctx, email, "pw", false, on2FA)
}
func (f *fakeAccountManager) RestoreDeveloperSession(context.Context) error { return nil }
func (f *fakeAccountManager) SignOutDeveloper()                             { f.signedIn = false }
func (f *fakeAccountManager) ForgetSavedAccount(string) error               { return nil }
func (f *fakeAccountManager) SavedAccounts() []string                       { return f.saved }
func (f *fakeAccountManager) AnisetteURL() string {
	if f.anisetteURL == "" {
		return appleauth.DefaultAnisetteV3URL
	}
	return f.anisetteURL
}
func (f *fakeAccountManager) SetAnisetteURL(u string)                  { f.anisetteURL = u }
func (f *fakeAccountManager) ResetAnisetteState(context.Context) error { return nil }
func (f *fakeAccountManager) Storage() appleauth.Storage               { return appleauth.NewMemoryStorage() }
func (f *fakeAccountManager) DeveloperPortal() (*devportal.Session, error) {
	return nil, context.Canceled
}

type fakeDevSess struct{ f *fakeAccountManager }

func (s fakeDevSess) SignedIn() bool   { return s.f.signedIn }
func (s fakeDevSess) Email() string    { return s.f.email }
func (s fakeDevSess) FullName() string { return s.f.fullName }
func (s fakeDevSess) Teams() []devportal.Team {
	return []devportal.Team{{TeamID: "T1", Name: "Ada", Type: "Individual"}}
}
func (s fakeDevSess) ActiveTeam() (devportal.Team, bool) {
	return devportal.Team{TeamID: "T1", Name: "Ada", Type: "Individual"}, true
}
func (s fakeDevSess) SelectTeam(string) bool { return true }

func TestAccountViewAnisette2FAAndToolsActions(t *testing.T) {
	mgr := &fakeAccountManager{fullName: "Ada Lovelace"}
	m := Open(nil, app.Services{Accounts: mgr})
	tt := ui.NewTester(m.view, 1180, 860)

	if err := tt.Click("Apple 账号"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("未登录 Apple 账号") && !tt.HasText("登录 Apple 账号") {
		t.Fatalf("account sign-in form missing: %q", tt.Texts())
	}
	if !tt.HasText("Anisette v3 服务") || !tt.HasText("App Store 下载与开发者签名保持独立会话") {
		t.Fatalf("anisette/store boundary missing: %q", tt.Texts())
	}
	if !tt.HasText(m.msgPeek().AccountRoleDevDesc()) || !tt.HasText(m.msgPeek().AccountRoleStoreDesc()) {
		t.Fatal("account role guidance copy missing")
	}
	devTab, ok := tt.AccessByRole(ui.RoleRadio, m.msgPeek().AccountTabDeveloper())
	if !ok || !devTab.Checked || devTab.Description != m.msgPeek().AccountTabStatusSignedOut() {
		t.Fatalf("unexpected developer tab state: %+v ok=%v", devTab, ok)
	}
	storeTab, ok := tt.AccessByRole(ui.RoleRadio, m.msgPeek().AccountTabStore())
	if !ok || storeTab.Checked || storeTab.Description != m.msgPeek().AccountTabStatusSignedOut() {
		t.Fatalf("unexpected store tab state: %+v ok=%v", storeTab, ok)
	}
	if err := tt.Click("重置设备证明状态"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Anisette 设备证明状态已清除") {
		t.Fatalf("expected anisette reset notice: %q", tt.Texts())
	}

	msg := m.msgPeek()
	m.loginEmail.Set("ada@example.com")
	m.loginPassword.Set("test-password")
	m.storeLoginEmail.Set("shop@example.com")
	m.storeLoginPass.Set("test-password")
	m.storeLoginBusy.Set(true)
	m.loginBusy.Set(true)
	tt.Frame()
	if !tt.HasText(m.msgPeek().AccountSigningIn()) {
		t.Fatal("developer sign-in has no loading status on the account page")
	}
	if !tt.HasText(msg.StoreAccountSigningIn()) {
		t.Fatal("App Store sign-in has no loading status on the account page")
	}
	for _, label := range []string{msg.AccountEmailLabel(), msg.AccountPasswordLabel()} {
		if _, ok := tt.AccessByRole(ui.RoleTextField, label); ok {
			t.Fatalf("editable credentials exposed during sign-in: %q", label)
		}
	}
	if tt.HasText(msg.AccountSignInBtn()) || tt.HasText(msg.StoreAccountSignInBtn()) || tt.HasText(msg.AccountRememberPassword()) {
		t.Fatal("credential actions should be replaced by sign-in status")
	}
	if err := tt.Click(msg.AccountTabStore()); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(msg.StoreAccountSigningIn()) || tt.HasText(msg.StoreAccountSignInBtn()) {
		t.Fatal("store tab should show loading status while store sign-in is running")
	}
	m.storeLoginBusy.Set(false)
	m.storeLoginErr.Set("store sign-in failed")
	tt.Frame()
	if !tt.HasText(msg.StoreAccountSignInBtn()) || !tt.HasText(m.storeLoginErr.Peek()) || tt.HasText(msg.StoreAccountSigningIn()) {
		t.Fatal("App Store form should be available for retry after sign-in fails")
	}
	if err := tt.Click(msg.AccountTabDeveloper()); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("首页"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(m.msgPeek().AccountSigningIn()) {
		t.Fatal("sign-in status disappeared after switching pages")
	}

	done := make(chan appleauth.TwoFactorResponse, 1)
	m.mu.Lock()
	m.twoFactorRespCh = done
	m.mu.Unlock()
	m.twoFactorPrompt.Set(&appleauth.TwoFactorPrompt{})
	m.twoFactorAwaiting.Set(true)
	tt.Frame()
	if tt.HasText("验证并继续") || tt.HasText(m.msgPeek().AccountSigningIn()) {
		t.Fatal("verification should wait for user input without blocking navigation")
	}
	if err := tt.Click("Apple 账号"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(msg.Account2FAOpen()) || tt.HasText(msg.AccountSignInBtn()) {
		t.Fatal("the pending sign-in card should offer verification without restoring the credentials form")
	}
	if err := tt.Click("设备"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("输入验证码"); err != nil {
		t.Fatal(err)
	}
	m.twoFactorCode.Set("654321")
	tt.Frame()
	if err := tt.Click("验证并继续"); err != nil {
		t.Fatal(err)
	}
	select {
	case resp := <-done:
		if resp.Action != appleauth.ActionSubmitCode || resp.Code != "654321" {
			t.Fatalf("unexpected 2FA response: %+v", resp)
		}
	default:
		t.Fatal("verification did not submit a response")
	}
	if m.section.Peek() != "设备" || !tt.HasText(m.msgPeek().AccountSigningIn()) {
		t.Fatal("submitting the code should resume background sign-in on the current page")
	}
	m.loginBusy.Set(false)
	m.loginErr.Set("developer sign-in failed")
	if err := tt.Click("Apple 账号"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(msg.AccountSignInBtn()) || !tt.HasText(m.loginErr.Peek()) || tt.HasText(msg.AccountSigningIn()) {
		t.Fatal("developer form should be available for retry after sign-in fails")
	}
	if m.loginEmail.Peek() != "ada@example.com" || m.storeLoginEmail.Peek() != "shop@example.com" {
		t.Fatal("retry should preserve the entered account address")
	}

	// Signed-in state shows team & certs section
	mgr.signedIn = true
	mgr.email = "ada@example.com"
	m.bumpAccounts()
	tt.Frame()
	if !tt.HasText("已登录：ada@example.com") || !tt.HasText("开发证书与 App ID 名额") {
		t.Fatalf("signed-in account view missing details: %q", tt.Texts())
	}
	if devTab, ok := tt.AccessByRole(ui.RoleRadio, msg.AccountTabDeveloper()); !ok || devTab.Description != msg.AccountTabStatusSignedIn() {
		t.Fatalf("developer tab should indicate signed-in state: %+v ok=%v", devTab, ok)
	}

	// Device view exposes SideStore/LiveContainer install, LocalDevVPN App Store, Pairing, and Developer Mode controls
	m.SetSnapshot(device.Snapshot{
		Device:               device.Device{ID: 1, UDID: "UDID-1", ConnectionType: "USB"},
		Info:                 device.Info{Name: "iPhone", Version: "27.0", Type: "iPhone17,1"},
		DeveloperModeKnown:   true,
		DeveloperModeEnabled: false,
	}, nil)
	if err := tt.Click("设备"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("安装 SideStore") || !tt.HasText("安装 LiveContainer + SideStore") || !tt.HasText("打开 App Store 安装 LocalDevVPN") || !tt.HasText("生成并写入配对文件") || !tt.HasText("开启开发者模式") || !tt.HasText("开发者模式：未开启（无法启动侧载应用）") {
		t.Fatalf("device view missing phase 2 install/pairing/devmode actions: %q", tt.Texts())
	}
	// Post-install checklist renders after tool installation completes
	m.toolInstallDone.Set(true)
	m.toolInstallMsg.Set("安装完成：com.SideStore.SideStore.T1")
	tt.Frame()
	if !tt.HasText("安装后在 iPhone 上的必做步骤") || !tt.HasText("VPN 与设备管理") {
		t.Fatalf("expected post-install Developer Mode & Trust checklist: %q", tt.Texts())
	}
}

type startupAccountManager struct {
	account.Unavailable
	developerReady, storeReady <-chan struct{}
	storeSession               account.StoreSession
}

func (m *startupAccountManager) RestoreDeveloperSession(ctx context.Context) error {
	select {
	case <-m.developerReady:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *startupAccountManager) RestoreStoreSession(ctx context.Context) error {
	select {
	case <-m.storeReady:
		m.storeSession = recoveredStoreSession{m.Unavailable.Store()}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *startupAccountManager) Store() account.StoreSession { return m.storeSession }

type recoveredStoreSession struct{ account.StoreSession }

func (recoveredStoreSession) SignedIn() bool      { return true }
func (recoveredStoreSession) Email() string       { return "shop@example.com" }
func (recoveredStoreSession) CountryCode() string { return "JP" }

func TestStartupSessionRecoveryKeepsStoreUsable(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	developerReady, storeReady := make(chan struct{}), make(chan struct{})
	mgr := &startupAccountManager{
		developerReady: developerReady,
		storeReady:     storeReady,
		storeSession:   account.Unavailable{}.Store(),
	}
	m := New(app.Services{Accounts: mgr})
	m.language.Set("zh-Hans")
	m.storeQuery.Set("example")
	m.RestoreAccountSessions(ctx)
	tt := ui.NewTester(m.view, 960, 640)
	waitForRecovery := func(sig *ui.Signal[bool]) {
		t.Helper()
		timer := time.NewTimer(2 * time.Second)
		defer timer.Stop()
		ticker := time.NewTicker(time.Millisecond)
		defer ticker.Stop()
		for {
			m.uiMu.Lock()
			restoring := sig.Peek()
			m.uiMu.Unlock()
			if !restoring {
				return
			}
			select {
			case <-ticker.C:
			case <-timer.C:
				t.Fatal("session recovery did not finish")
			}
		}
	}
	msg := m.msgPeek()
	storeStatus, devStatus := msg.StoreAccountRestoringSession(), msg.AccountRestoringSession()
	if !tt.HasText(storeStatus) || !tt.HasText(devStatus) {
		t.Fatal("startup recovery status is missing on the home page")
	}
	if err := tt.Click(msg.NavStore()); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(storeStatus) || tt.HasText(msg.StoreAccountNeedTitle()) {
		t.Fatal("store should show recovery while its account is loading")
	}
	if search, ok := tt.AccessByRole(ui.RoleButton, msg.StoreSearchBtn()); !ok || search.Disabled {
		t.Fatal("store search should remain available during recovery")
	}
	if err := tt.Click(msg.NavAccount()); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(msg.AccountTabStore()); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(storeStatus) || tt.HasText(msg.StoreAccountSignInBtn()) {
		t.Fatal("store recovery should replace the store sign-in form")
	}
	if storeTab, ok := tt.AccessByRole(ui.RoleRadio, msg.AccountTabStore()); !ok || !storeTab.Checked || storeTab.Description != msg.AccountTabStatusRestoring() {
		t.Fatalf("store tab should indicate restoring state: %+v ok=%v", storeTab, ok)
	}
	close(storeReady)
	waitForRecovery(m.storeRestoring)
	tt.Frame()
	if tt.HasText(storeStatus) || !tt.HasText(msg.StoreAccountSignedIn("shop@example.com")) || !tt.HasText(devStatus) {
		t.Fatal("restored store account should appear while developer recovery is still pending")
	}
	if storeTab, ok := tt.AccessByRole(ui.RoleRadio, msg.AccountTabStore()); !ok || storeTab.Description != msg.AccountTabStatusSignedIn() {
		t.Fatalf("store tab should indicate signed-in state after recovery: %+v ok=%v", storeTab, ok)
	}
	if err := tt.Click(msg.NavStore()); err != nil {
		t.Fatal(err)
	}
	if m.storeCountry.Peek() != "JP" {
		t.Fatalf("default storefront after recovery = %q, want JP", m.storeCountry.Peek())
	}
	close(developerReady)
	waitForRecovery(m.developerRestoring)
	tt.Frame()
	if tt.HasText(devStatus) {
		t.Fatal("developer recovery status remained after recovery finished")
	}
}

func TestStoreVerificationKeepsCompactWorkspaceUsable(t *testing.T) {
	m, tt := newTest(t, false)
	tt.Resize(540, 460)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true, TextScale: 1})
	m.storeLoginBusy.Set(true)
	tt.Frame()
	status := m.msgPeek().StoreAccountSigningIn()
	if _, ok := tt.AccessByRole(ui.RoleStatus, status); !ok {
		t.Fatal("background store sign-in status missing under Reduce Motion")
	}

	code := make(chan string, 1)
	m.mu.Lock()
	m.store2FARespCh = code
	m.mu.Unlock()
	m.store2FAEmail.Set("shop@example.com")
	m.store2FAAwaiting.Set(true)
	tt.Frame()
	if err := tt.Click("设备"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("输入验证码"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(m.msgPeek().Store2FADesc("shop@example.com")) {
		t.Fatal("store verification dialog did not open")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-code:
		if got != "" {
			t.Fatalf("expected empty code on cancel, got %q", got)
		}
	default:
		t.Fatal("cancel did not release the pending verification")
	}
	m.storeLoginBusy.Set(false)
	tt.Frame()
	if m.section.Peek() != "设备" || tt.HasText(status) || tt.HasText("输入验证码") {
		t.Fatal("completed store sign-in should clear the footer without changing pages")
	}
}

func TestRoutePrecheckLoginFloatingOverlayReturnAndLCPlacement(t *testing.T) {
	mgr := &fakeAccountManager{fullName: "Ada Lovelace"}
	m := Open(nil, app.Services{Accounts: mgr})
	tt := ui.NewTester(m.view, 1180, 860)

	m.SetSnapshot(device.Snapshot{
		Device: device.Device{ID: 1, UDID: "UDID-1", ConnectionType: "USB"},
		Info:   device.Info{Name: "Lumia1530", Version: "27.0.1", Type: "iPhone13,3"},
		Apps: []device.InstalledApp{
			{BundleID: "com.kdt.livecontainer.8K49", Name: "LiveContainer", Version: "3.8.14", TeamID: "8K49", Signer: "Apple Development: ada@example.com"},
			{BundleID: "com.example.other.8K49", Name: "OtherApp", Version: "1.0.0", TeamID: "8K49"},
		},
		LiveContainer: &device.InstalledApp{BundleID: "com.kdt.livecontainer.8K49", Name: "LiveContainer", Version: "3.8.14", TeamID: "8K49"},
		USBVerified:   true,
	}, nil)
	if len(m.sideloadedApps()) != 2 {
		t.Fatalf("expected LiveContainer team apps in sideloadedApps, got %+v", m.sideloadedApps())
	}

	m.files.Set([]archiveState{{
		path:  "PiliPlus.ipa",
		ready: true,
		report: ipa.Report{
			DisplayName: "PiliPlus",
			BundleID:    "com.example.piliplus",
			Version:     "2.2.1",
		},
	}})
	m.section.Set("文件")
	m.taskStage.Set(2)
	tt.Frame()

	// Pick LiveContainer route and verify inside/outside choice + login jump button
	if err := tt.Click("在 LiveContainer 里运行"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("选择安装在 LiveContainer 里面还是外面") || !tt.HasText("去登录 Apple 账号") {
		t.Fatalf("route precheck or LC placement missing: %q", tt.Texts())
	}
	if err := tt.Click("装在 LiveContainer 外面（主屏幕独立 App）"); err != nil {
		t.Fatal(err)
	}
	if m.lcPlacement.Peek() != "outside" {
		t.Fatalf("expected lcPlacement=outside, got %q", m.lcPlacement.Peek())
	}
	if err := tt.Click("装在 LiveContainer 里面（推荐节省名额）"); err != nil {
		t.Fatal(err)
	}

	// Jump to Apple Account from Task Route -> floating return overlay appears
	if err := tt.Click("去登录 Apple 账号"); err != nil {
		t.Fatal(err)
	}
	if m.section.Peek() != "账号" || !tt.HasText("返回继续") || !tt.HasText("关闭") {
		t.Fatalf("floating return overlay missing on account page: section=%s texts=%q", m.section.Peek(), tt.Texts())
	}

	// Simulate login completed -> overlay updates and Return jumps back to Task Route
	mgr.signedIn = true
	mgr.email = "ada@example.com"
	m.bumpAccounts()
	tt.Frame()
	if !tt.HasText("已登录 ada@example.com。点击「返回继续」即可回到刚才的侧载流程。") {
		t.Fatalf("expected ready return message: %q", tt.Texts())
	}
	if err := tt.Click("返回继续"); err != nil {
		t.Fatal(err)
	}
	if m.section.Peek() != "文件" || m.taskStage.Peek() != 2 {
		t.Fatalf("expected return to task stage 2, got section=%s stage=%d", m.section.Peek(), m.taskStage.Peek())
	}

	// Advance to Stage 4 (Handoff): LC inside shows Send to LiveContainer Documents + switch to outside option
	m.goTaskSection("交接", 4)
	tt.Frame()
	if !tt.HasText("写入 LiveContainer 文稿") || !tt.HasText("改到容器外面独立安装") {
		t.Fatalf("expected LC inside handoff controls: %q", tt.Texts())
	}
	if err := tt.Click("改到容器外面独立安装"); err != nil {
		t.Fatal(err)
	}
	if m.lcPlacement.Peek() != "outside" || !tt.HasText("改到容器里面安装") {
		t.Fatalf("expected switch to outside in stage 4: placement=%s texts=%q", m.lcPlacement.Peek(), tt.Texts())
	}
}

func TestOpenByPathModalAndOpenPaths(t *testing.T) {
	ipaPath := filepath.Join(t.TempDir(), "test.ipa")
	if err := os.WriteFile(ipaPath, []byte("not-a-zip"), 0o644); err != nil {
		t.Fatal(err)
	}

	m, tt := newTest(t, false)
	if err := tt.Click("侧载任务"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("输入路径打开…"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("从本地路径打开 IPA") {
		t.Fatalf("open-by-path modal missing: %q", tt.Texts())
	}

	// Missing file stays open with error message
	m.openPathInput.Set(filepath.Join(t.TempDir(), "missing.ipa"))
	tt.Frame()
	if err := tt.Click("打开并检查"); err != nil {
		t.Fatal(err)
	}
	if !m.openPathModal.Peek() || !tt.HasText("找不到该路径或路径是文件夹，请检查后重试。") {
		t.Fatalf("expected missing path error, modal=%v texts=%q", m.openPathModal.Peek(), tt.Texts())
	}

	// Existing file closes modal and inspects file
	m.openPathInput.Set(ipaPath)
	tt.Frame()
	if err := tt.Click("打开并检查"); err != nil {
		t.Fatal(err)
	}
	if m.openPathModal.Peek() || len(m.archives()) != 1 || m.archives()[0].path != ipaPath {
		t.Fatalf("expected modal closed and archive loaded, modal=%v files=%+v", m.openPathModal.Peek(), m.archives())
	}
}

func TestSourceKindSegmentedWrapsWithinBounds(t *testing.T) {
	m, tt := newTest(t, false)
	m.files.Set([]archiveState{{
		path:  "PiliPlus.ipa",
		ready: true,
		report: ipa.Report{
			DisplayName: "PiliPlus",
			BundleID:    "com.example.piliplus",
			Version:     "2.2.1",
		},
	}})
	m.section.Set("文件")
	m.taskStage.Set(1)

	for _, sz := range [][2]float32{{960, 640}, {540, 460}} {
		tt.Resize(sz[0], sz[1])
		if sz[0] < 720 {
			m.narrowDetail.Set(true)
			tt.Frame()
			tt.Advance(450 * time.Millisecond)
			tt.Scroll(ui.Point{X: 270, Y: 300}, 0, 160)
			tt.Frame()
		}
		group, ok := tt.AccessByRole(ui.RoleRadioGroup, "文件来源备注")
		if !ok {
			t.Fatalf("%gx%g: source radio group missing", sz[0], sz[1])
		}
		for _, label := range []string{"开源项目发布包（GitHub Release）", "自己构建 / 导出的包", "本地 IPA（来源未知）"} {
			opt, ok := tt.AccessByRole(ui.RoleRadio, label)
			if !ok {
				t.Fatalf("%gx%g: radio %q missing", sz[0], sz[1], label)
			}
			if opt.Bounds.X+opt.Bounds.W > group.Bounds.X+group.Bounds.W+1 {
				t.Fatalf("%gx%g: option %q overflowed group: opt=%+v group=%+v", sz[0], sz[1], label, opt.Bounds, group.Bounds)
			}
		}
	}

	if err := tt.Click("自己构建 / 导出的包"); err != nil {
		t.Fatal(err)
	}
	if m.sourceKind.Peek() != "self" {
		t.Fatalf("expected sourceKind=self after click, got %q", m.sourceKind.Peek())
	}
}

func TestEmbeddedSideStoreInLiveContainerDetection(t *testing.T) {
	m, tt := newTest(t, false)
	m.SetSnapshot(device.Snapshot{
		Device: device.Device{ID: 1, UDID: "UDID-LC", ConnectionType: "USB"},
		Info:   device.Info{Name: "Lumia1530", Version: "27.0.1", Type: "iPhone13,3"},
		Apps: []device.InstalledApp{
			{BundleID: "com.kdt.livecontainer.8K49", Name: "LiveContainer", Version: "3.8.14", TeamID: "8K49", Signer: "iPhone Developer: test"},
		},
		LiveContainer: &device.InstalledApp{BundleID: "com.kdt.livecontainer.8K49", Name: "LiveContainer", Version: "3.8.14", TeamID: "8K49"},
		SideStoreTree: []device.DocEntry{
			{Name: "SideStore", Path: "/Documents/SideStore", IsDir: true},
		},
		DocsBundleID: "com.kdt.livecontainer.8K49",
		USBVerified:  true,
	}, nil)
	tt.Frame()
	if !tt.HasText("SideStore: 已内置 (LiveContainer)") {
		t.Fatalf("expected embedded SideStore summary on home: %q", tt.Texts())
	}
	if err := tt.Click("设备"); err != nil {
		t.Fatal(err)
	}
	if st, ok := tt.AccessByRole(ui.RoleStatus, "已内置于 LiveContainer"); !ok || st.Name != "已内置于 LiveContainer" {
		t.Fatalf("expected embedded SideStore status, got %+v texts=%q", st, tt.Texts())
	}
	if err := tt.Click("文稿与传输"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("LiveContainer 文稿目录 (/Documents)") {
		t.Fatalf("expected LC docs title: %q", tt.Texts())
	}
}

func TestToolInstallConfirmModalAndLCAdvancedGuides(t *testing.T) {
	m, tt := newTest(t, false)
	m.SetSnapshot(device.Snapshot{
		Device:            device.Device{ID: 1, UDID: "UDID-LC", ConnectionType: "USB"},
		Info:              device.Info{Name: "Lumia1530", Version: "27.0.1", Type: "iPhone13,3"},
		LiveContainer:     &device.InstalledApp{BundleID: "com.kdt.livecontainer.8K49", Name: "LiveContainer", Version: "3.8.14", TeamID: "8K49"},
		SideStoreEmbedded: true,
		USBVerified:       true,
	}, nil)

	if err := tt.Click("设备"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("安装 SideStore"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("确认安装 SideStore") || !tt.HasText(m.msgPeek().ToolConfirmConflictEmbedded()) {
		t.Fatalf("expected tool confirm modal with conflict warning: %q", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if m.pendingToolInstall.Peek() != "" || tt.HasText("确认安装 SideStore") {
		t.Fatalf("expected confirm modal closed after cancel")
	}

	// Stage 4 offers help for LiveContainer apps.
	m.installRoute.Set("livecontainer")
	m.lcPlacement.Set("inside")
	m.section.Set("交接")
	m.taskStage.Set(4)
	tt.Frame()
	if !tt.HasText(m.msgPeek().LcAdvancedTitle()) {
		t.Fatalf("expected LC advanced usage collapsible in stage 4: %q", tt.Texts())
	}
}

func TestRevokeCertConfirmModalAndArchiveRemove(t *testing.T) {
	m, tt := newTest(t, false)
	m.files.Set([]archiveState{{path: "A.ipa", ready: true, report: ipa.Report{DisplayName: "AppA", BundleID: "com.example.a"}}})
	m.section.Set("文件")
	m.taskStage.Set(1)
	tt.Frame()
	if err := tt.Click("移除"); err != nil {
		t.Fatal(err)
	}
	if len(m.archives()) != 0 {
		t.Fatalf("expected archive removed, got %d", len(m.archives()))
	}

	m.pendingRevokeCert.Set(&devportal.DevelopmentCertificate{
		Name:         "iOS Development",
		SerialNumber: "SER123",
		MachineName:  "koiside",
	})
	tt.Frame()
	if !tt.HasText("确认吊销开发证书？") || !tt.HasText("SER123") {
		t.Fatalf("expected revoke cert confirm modal: %q", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if m.pendingRevokeCert.Peek() != nil {
		t.Fatal("expected pendingRevokeCert cleared on cancel")
	}
}

func TestSidebarCollapseToIconRailAndResponsiveBreakpoints(t *testing.T) {
	m, tt := newTest(t, false)
	tt.Resize(960, 640)
	if m.sidebarCollapsed.Peek() {
		t.Fatal("sidebar should start expanded")
	}
	if err := tt.Click("收起侧栏"); err != nil {
		t.Fatal(err)
	}
	if !m.sidebarCollapsed.Peek() {
		t.Fatal("expected sidebarCollapsed=true after clicking collapse")
	}
	// Collapsed icon rail still switches sections
	if err := tt.Click("设备"); err != nil {
		t.Fatal(err)
	}
	if m.section.Peek() != "设备" {
		t.Fatalf("expected section=设备 from icon rail, got %s", m.section.Peek())
	}
	if err := tt.Click("展开侧栏"); err != nil {
		t.Fatal(err)
	}
	if m.sidebarCollapsed.Peek() {
		t.Fatal("expected sidebarCollapsed=false after clicking expand")
	}

	// Medium window (800x600) stacks two-column task layouts cleanly without clipping
	m.files.Set([]archiveState{{
		path:  "PiliPlus.ipa",
		ready: true,
		report: ipa.Report{
			DisplayName: "PiliPlus",
			BundleID:    "com.example.piliplus",
			Version:     "2.2.1",
		},
	}})
	m.section.Set("文件")
	m.taskStage.Set(2)
	tt.Resize(800, 600)
	if !tt.HasText("按此路线继续") || !tt.HasText("PiliPlus") {
		t.Fatalf("medium window stage 2 missing content: %q", tt.Texts())
	}
}

func TestStoreViewAndSinfWorkbenchDirectInstall(t *testing.T) {
	m, tt := newTest(t, false)
	if err := tt.Click("商店"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("App Store 获取") || !tt.HasText("尚未登录 App Store 账号") {
		t.Fatalf("expected store view text, got %q", tt.Texts())
	}

	m.storeResults.Set([]appstore.Software{
		{ID: 1, Name: "FirstApp", BundleID: "com.example.first", Version: "1.0.0", FormattedPrice: "Free"},
		{ID: 2, Name: "SecondApp", BundleID: "com.example.second", Version: "2.3.4", FormattedPrice: "Free", ArtistName: "Acme"},
	})
	m.storeSelected.Set(0)
	tt.Frame()
	if err := tt.Click("SecondApp"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("com.example.second") || !tt.HasText("Acme") {
		t.Fatalf("expected second app detail visible in right pane, got %q", tt.Texts())
	}

	// Compact breakpoint drills into detail view and supports returning via top-bar back button
	tt.Resize(600, 560)
	if err := tt.Click("FirstApp"); err != nil {
		t.Fatal(err)
	}
	if !m.storeNarrowDetail.Peek() || !tt.HasText("com.example.first") {
		t.Fatalf("expected compact drill-down to FirstApp, storeNarrowDetail=%v texts=%q", m.storeNarrowDetail.Peek(), tt.Texts())
	}
	if err := tt.Click("‹ 返回"); err != nil {
		t.Fatal(err)
	}
	if m.storeNarrowDetail.Peek() || !tt.HasText("SecondApp") {
		t.Fatalf("expected compact back to restore search list, storeNarrowDetail=%v texts=%q", m.storeNarrowDetail.Peek(), tt.Texts())
	}
	tt.Resize(1180, 860)

	m.files.Set([]archiveState{{
		path:  "/tmp/WeChat.ipa",
		ready: true,
		report: ipa.Report{
			DisplayName: "WeChat",
			BundleID:    "com.tencent.xin",
			Version:     "8.0.50",
			HasSinf:     true,
			Findings:    []ipa.Finding{{Code: "fairplay", Severity: ipa.Block}},
		},
	}})
	m.selected.Set(0)
	m.section.Set("文件")
	m.taskStage.Set(1)
	tt.Frame()
	if !tt.HasText("已包含 App Store 授权 (SINF)") || !tt.HasText("直接通过 USB 安装正版包") {
		t.Fatalf("expected Store SINF direct install option in workbench, got %q", tt.Texts())
	}
}

func TestMotionTransitionsAndReduceMotionRespect(t *testing.T) {
	m := Open(nil, app.New())
	tt := ui.NewTesterWith(m.view, 1180, 860, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: false, TextScale: 1},
	})

	// 1. Sidebar collapse smoothly interpolates width and settles cleanly
	if err := tt.Click("收起侧栏"); err != nil {
		t.Fatal(err)
	}
	if !m.sidebarCollapsed.Peek() {
		t.Fatal("expected sidebar collapsed")
	}
	if err := tt.Click("展开侧栏"); err != nil {
		t.Fatal(err)
	}
	if m.sidebarCollapsed.Peek() {
		t.Fatal("expected sidebar expanded")
	}

	// 2. Navigation switching and device status pulse transition cleanly
	m.devices.Set([]device.Device{{ID: 1, ConnectionType: "USB"}})
	tt.Frame()
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	if m.section.Peek() != "设置" {
		t.Fatalf("expected section=设置, got %s", m.section.Peek())
	}

	// 3. Invalid bundle ID triggers error feedback and shake path without panic
	m.files.Set([]archiveState{{
		path:  "/tmp/Demo.ipa",
		ready: true,
		report: ipa.Report{
			DisplayName: "Demo",
			BundleID:    "com.example.demo",
			Version:     "1.0.0",
		},
	}})
	m.selected.Set(0)
	m.section.Set("差异")
	m.editBundleID.Set("bad bundle id!")
	tt.Frame()
	if !tt.HasText("Bundle ID") {
		t.Fatalf("expected diff view bundle ID error, texts=%q", tt.Texts())
	}

	// 4. ReduceMotion keeps all interactions & progress states immediate and valid
	tt.SetPreferences(ui.Preferences{ReduceMotion: true, TextScale: 1})
	m.toolInstalling.Set(true)
	m.toolInstallPct.Set(65)
	m.toolInstallMsg.Set("upload_ipa")
	m.section.Set("设备")
	tt.Frame()
	if bar, ok := tt.AccessByRole(ui.RoleProgress, "upload_ipa"); !ok || bar.Now != 0.65 {
		t.Fatalf("install in progress should expose 65%%, got %+v (found %v)", bar, ok)
	}
	m.toolInstalling.Set(false)
	m.toolInstallDone.Set(true)
	m.toolInstallMsg.Set("安装完成：com.example.demo")
	tt.Frame()
	if bar, ok := tt.AccessByRole(ui.RoleProgress, m.toolInstallMsg.Peek()); !ok || bar.Now != 1 {
		t.Fatalf("successful install should expose 100%%, got %+v (found %v)", bar, ok)
	}
	if err := tt.Click("首页"); err != nil {
		t.Fatal(err)
	}
	if m.section.Peek() != "准备" {
		t.Fatalf("expected section=准备 under ReduceMotion, got %s", m.section.Peek())
	}
}

func TestButtonsDisabledWhenDeviceDisconnectedWithTooltip(t *testing.T) {
	m, tt := newTest(t, false)
	needDevTip := m.msgPeek().ToolInstallNeedDevice()

	// 1. Stage 1: Store SINF direct install requires connected device
	m.files.Set([]archiveState{{
		path:  "/tmp/StoreApp.ipa",
		ready: true,
		report: ipa.Report{
			DisplayName: "StoreApp",
			BundleID:    "com.example.storeapp",
			Version:     "1.0.0",
			HasSinf:     true,
			Findings:    []ipa.Finding{{Code: "fairplay", Severity: ipa.Block}},
		},
	}})
	m.selected.Set(0)
	m.section.Set("文件")
	m.taskStage.Set(1)
	m.devices.Set(nil)
	m.directInstallOn.Set(false)
	tt.Frame()

	sinfBtnLabel := m.msgPeek().StoreSinfDirectInstallBtn()
	_ = tt.Click(sinfBtnLabel)
	if m.directInstallOn.Peek() {
		t.Fatalf("expected %q not to trigger directInstallOn when disconnected", sinfBtnLabel)
	}
	sinfBox, ok := tt.Find(sinfBtnLabel)
	if !ok {
		t.Fatalf("could not find %q", sinfBtnLabel)
	}
	tt.MoveTo(ui.Point{})
	tt.Frame()
	tt.MoveTo(ui.Point{X: sinfBox.X + sinfBox.W/2, Y: sinfBox.Y + sinfBox.H/2})
	tt.Frame()
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	if !tt.HasText(needDevTip) {
		t.Fatalf("expected hover tooltip %q on %q, texts=%q", needDevTip, sinfBtnLabel, tt.Texts())
	}

	// 2. Stage 4: Handoff and Direct Install require connected device
	m.section.Set("交接")
	m.taskStage.Set(4)
	m.transferring.Set(false)
	tt.Frame()

	directInstallLabel := m.msgPeek().TransferDirectInstallBtn()
	_ = tt.Click(directInstallLabel)
	if m.directInstallOn.Peek() {
		t.Fatalf("expected %q not to trigger when disconnected", directInstallLabel)
	}
	directBox, ok := tt.Find(directInstallLabel)
	if !ok {
		t.Fatalf("could not find %q", directInstallLabel)
	}
	tt.MoveTo(ui.Point{})
	tt.Frame()
	tt.MoveTo(ui.Point{X: directBox.X + directBox.W/2, Y: directBox.Y + directBox.H/2})
	tt.Frame()
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	if !tt.HasText(needDevTip) {
		t.Fatalf("expected hover tooltip %q on %q, texts=%q", needDevTip, directInstallLabel, tt.Texts())
	}

	// 3. Device View: Tool install and Pairing buttons require connected device
	m.section.Set("设备")
	m.pendingToolInstall.Set("")
	m.pairingBusy.Set(false)
	tt.Frame()

	ssInstallLabel := m.msgPeek().ToolInstallSideStoreBtn()
	_ = tt.Click(ssInstallLabel)
	if m.pendingToolInstall.Peek() != "" {
		t.Fatalf("expected %q not to open confirm modal when disconnected", ssInstallLabel)
	}
	pairingPlaceLabel := m.msgPeek().PairingOneClickBtn()
	_ = tt.Click(pairingPlaceLabel)
	if m.pairingBusy.Peek() {
		t.Fatalf("expected %q not to trigger pairing when disconnected", pairingPlaceLabel)
	}
	ssBox, ok := tt.Find(ssInstallLabel)
	if !ok {
		t.Fatalf("could not find %q", ssInstallLabel)
	}
	tt.MoveTo(ui.Point{})
	tt.Frame()
	tt.MoveTo(ui.Point{X: ssBox.X + ssBox.W/2, Y: ssBox.Y + ssBox.H/2})
	tt.Frame()
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	if !tt.HasText(needDevTip) {
		t.Fatalf("expected hover tooltip %q on %q, texts=%q", needDevTip, ssInstallLabel, tt.Texts())
	}

	// 4. Store View: Download and direct install button requires connected device
	m.section.Set("商店")
	m.devices.Set(nil)
	m.storeResults.Set([]appstore.Software{{
		ID:             101,
		Name:           "TestStoreApp",
		BundleID:       "com.example.teststore",
		Version:        "1.0.0",
		ArtistName:     "Test Dev",
		FormattedPrice: "Free",
	}})
	m.storeSelected.Set(0)
	tt.Frame()

	storeInstallLabel := m.msgPeek().StoreDownloadInstallBtn()
	storeBox, ok := tt.Find(storeInstallLabel)
	if !ok {
		t.Fatalf("could not find %q", storeInstallLabel)
	}
	tt.MoveTo(ui.Point{})
	tt.Frame()
	tt.MoveTo(ui.Point{X: storeBox.X + storeBox.W/2, Y: storeBox.Y + storeBox.H/2})
	tt.Frame()
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	if !tt.HasText(needDevTip) {
		t.Fatalf("expected hover tooltip %q on %q, texts=%q", needDevTip, storeInstallLabel, tt.Texts())
	}

	// 5. Connecting a device enables buttons
	m.SetSnapshot(device.Snapshot{
		Device:            device.Device{ID: 1, UDID: "UDID-CONNECTED", ConnectionType: "USB"},
		Info:              device.Info{Name: "TestPhone", Version: "17.4", Type: "iPhone15,2"},
		SideStoreEmbedded: false,
		USBVerified:       true,
	}, nil)
	m.section.Set("设备")
	tt.Frame()

	if err := tt.Click(ssInstallLabel); err != nil {
		t.Fatalf("expected %q to be clickable once device is connected, got err=%v", ssInstallLabel, err)
	}
}

func TestHandoffCountsEveryExtensionItRegisters(t *testing.T) {
	m, tt := newTest(t, false)
	m.files.Set([]archiveState{{
		path:  "/tmp/Ext.ipa",
		ready: true,
		report: ipa.Report{
			DisplayName: "Ext",
			BundleID:    "com.example.ext",
			Version:     "1.0",
			Components: []ipa.Component{
				{Path: "Payload/Ext.app", Kind: "app", BundleID: "com.example.ext.TEAM"},
				{Path: "Payload/Ext.app/PlugIns/Share.appex", Kind: "extension", BundleID: "com.example.ext.share.TEAM"},
				{Path: "Payload/Ext.app/PlugIns/Deep/Nested.appex", Kind: "extension", BundleID: "com.example.ext.nested.TEAM"},
			},
		},
	}})
	m.selected.Set(0)
	m.section.Set("交接")
	m.taskStage.Set(4)
	tt.Frame()

	const note = "此 IPA 含 2 个扩展"
	if !tt.HasText(note) {
		t.Fatalf("expected the direct-install note, got %q", tt.Texts())
	}
	const toggle = "仅安装主程序，跳过扩展"
	if err := tt.Click(toggle); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if box, ok := tt.AccessByRole(ui.RoleCheckBox, toggle); !ok || !box.Checked {
		t.Fatalf("skip toggle did not stay checked: %+v (found %v)", box, ok)
	}
	if m.skipExtensionsFor.Peek() != "/tmp/Ext.ipa" {
		t.Fatalf("skip choice not remembered for this IPA: %q", m.skipExtensionsFor.Peek())
	}

	fs := append([]archiveState(nil), m.files.Peek()...)
	fs[0].report.Components = fs[0].report.Components[:1]
	m.files.Set(fs)
	tt.Frame()
	if tt.HasText(note) || tt.HasText(toggle) {
		t.Fatalf("extension controls must disappear without extensions, got %q", tt.Texts())
	}
}
func TestDeviceAppsTabRendersManagedExpiryAndRenewButton(t *testing.T) {
	m, tt := newTest(t, false)
	store := m.recordStore()
	_ = store.Upsert(installer.Record{
		InstalledID:   "com.SideStore.SideStore.8K49",
		OriginalID:    "com.SideStore.SideStore",
		Name:          "SideStore",
		TeamID:        "8K49",
		CertSerial:    "42",
		ProfileExpiry: time.Now().Add(5*24*time.Hour + 2*time.Hour).UTC(),
	})
	m.SetSnapshot(device.Snapshot{
		Device: device.Device{ID: 1, UDID: "UDID-1", ConnectionType: "USB"},
		Info:   device.Info{Name: "iPhone", Version: "27.0"},
		Apps: []device.InstalledApp{
			{BundleID: "com.SideStore.SideStore.8K49", Name: "SideStore", Version: "0.7.0", TeamID: "8K49", Signer: "iPhone Developer: test"},
			{BundleID: "com.tencent.xin", Name: "WeChat", Version: "8.0.50"},
		},
		SideStore:   &device.InstalledApp{BundleID: "com.SideStore.SideStore.8K49", Name: "SideStore", Version: "0.7.0", TeamID: "8K49"},
		USBVerified: true,
	}, nil)

	if err := tt.Click("设备"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("已安装应用"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("SideStore") || !tt.HasText("剩余 5 天") {
		t.Fatalf("expected managed SideStore with 5 days left, got %q", tt.Texts())
	}
	if !tt.HasText("KoiSide 托管 (1)") {
		t.Fatalf("expected managed count in filter, got %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "一键续签"); !ok {
		t.Fatal("expected one-click renew button for managed app")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "一键续签全部 (1)"); !ok {
		t.Fatal("expected batch renew-all button for managed apps")
	}
}

func TestSharedElementCardTransitions(t *testing.T) {
	tr := sharedCardTransition("store", "42")
	if tr.Animation.Duration != 400*time.Millisecond {
		t.Fatalf("expected 400ms shared card transition duration, got %v", tr.Animation.Duration)
	}
	if !tr.Position || !tr.Size || !tr.Colors || !tr.Radius || !tr.Shadow || !tr.Fly {
		t.Fatalf("expected Position/Size/Colors/Radius/Shadow/Fly enabled on sharedCardTransition, got %+v", tr)
	}
	if tr.Match != (sharedCardMatch{scope: "store", id: "42"}) {
		t.Fatalf("unexpected shared card match key: %#v", tr.Match)
	}
	hero := heroIconTransition("Orbit.ipa")
	if hero.Animation.Duration != 400*time.Millisecond || !hero.Fly {
		t.Fatalf("expected heroIconTransition to sync at 400ms with Fly, got %+v", hero)
	}

	m, tt := newTest(t, false)
	m.SetSnapshot(device.Snapshot{
		Device: device.Device{ID: 1, UDID: "UDID-SET", ConnectionType: "USB"},
		Info:   device.Info{Name: "TestPhone", Version: "18.0", Type: "iPhone16,1"},
	}, nil)
	tt.Frame()

	// 1. Home device card -> Device detail card -> Home reverse flight
	if err := tt.Click("TestPhone"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(200 * time.Millisecond)
	tt.Advance(250 * time.Millisecond)
	if m.section.Peek() != "设备" || !tt.HasText("型号：iPhone16,1") {
		t.Fatalf("expected device detail after shared transition, section=%s texts=%q", m.section.Peek(), tt.Texts())
	}
	if err := tt.Click("首页"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(200 * time.Millisecond)
	tt.Advance(250 * time.Millisecond)
	if m.section.Peek() != "准备" {
		t.Fatalf("expected return to home after reverse transition, section=%s", m.section.Peek())
	}

	// 2. Compact Archive list card -> detail card -> back reverse flight
	m.files.Set([]archiveState{
		{
			path:  "Orbit.ipa",
			ready: true,
			report: ipa.Report{
				DisplayName: "Orbit",
				BundleID:    "com.example.orbit",
				Version:     "1.2.0",
			},
		},
		{
			path:  "Nova.ipa",
			ready: true,
			report: ipa.Report{
				DisplayName: "Nova",
				BundleID:    "com.example.nova",
				Version:     "2.0.0",
			},
		},
	})
	m.section.Set("文件")
	m.taskStage.Set(1)
	tt.Resize(600, 560)
	if err := tt.Click("Orbit"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(200 * time.Millisecond)
	tt.Advance(250 * time.Millisecond)
	if !m.narrowDetail.Peek() || !tt.HasText("com.example.orbit") {
		t.Fatalf("expected archive detail card in compact mode, narrowDetail=%v texts=%q", m.narrowDetail.Peek(), tt.Texts())
	}
	if err := tt.Click("‹ 返回"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(200 * time.Millisecond)
	tt.Advance(250 * time.Millisecond)
	if m.narrowDetail.Peek() || !tt.HasText("Nova") {
		t.Fatalf("expected reverse flight back to archive list, narrowDetail=%v texts=%q", m.narrowDetail.Peek(), tt.Texts())
	}

	// 3. Compact Store result card -> detail card -> back reverse flight
	m.section.Set("商店")
	m.storeResults.Set([]appstore.Software{
		{ID: 101, Name: "FirstApp", BundleID: "com.example.first", Version: "1.0.0", FormattedPrice: "Free"},
		{ID: 102, Name: "SecondApp", BundleID: "com.example.second", Version: "2.0.0", FormattedPrice: "Free"},
	})
	m.storeSelected.Set(0)
	tt.Frame()
	if err := tt.Click("FirstApp"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(200 * time.Millisecond)
	tt.Advance(250 * time.Millisecond)
	if !m.storeNarrowDetail.Peek() || !tt.HasText("com.example.first") {
		t.Fatalf("expected store detail card in compact mode, storeNarrowDetail=%v texts=%q", m.storeNarrowDetail.Peek(), tt.Texts())
	}
	if err := tt.Click("‹ 返回"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(200 * time.Millisecond)
	tt.Advance(250 * time.Millisecond)
	if m.storeNarrowDetail.Peek() || !tt.HasText("SecondApp") {
		t.Fatalf("expected reverse flight back to store list, storeNarrowDetail=%v texts=%q", m.storeNarrowDetail.Peek(), tt.Texts())
	}
}

func TestLosslessReauthModalAndDirectSigningOptions(t *testing.T) {
	mgr := &fakeAccountManager{
		signedIn: true,
		email:    "ada@example.com",
		fullName: "Ada Lovelace",
		saved:    []string{"ada@example.com"},
	}
	m := Open(nil, app.Services{Accounts: mgr})
	tt := ui.NewTester(m.view, 1180, 860)

	// 1A: Lossless re-authentication opens modal without signing out.
	if err := tt.Click("Apple 账号"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "无损续登录"); !ok {
		t.Fatalf("expected lossless re-auth button when signed in, texts=%q", tt.Texts())
	}
	if err := tt.Click("无损续登录"); err != nil {
		t.Fatal(err)
	}
	if !m.reauthOpen.Peek() || !tt.HasText("无损刷新开发者会话") {
		t.Fatalf("expected lossless re-auth modal open, open=%v texts=%q", m.reauthOpen.Peek(), tt.Texts())
	}
	if !mgr.signedIn {
		t.Fatal("opening re-auth modal must not sign out existing developer session")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if m.reauthOpen.Peek() || !mgr.signedIn {
		t.Fatalf("canceling re-auth modal should close modal and keep session, open=%v signedIn=%v", m.reauthOpen.Peek(), mgr.signedIn)
	}

	// 2A: Direct-install pre-sign advanced options collapsible toggles signals.
	m.files.Set([]archiveState{{
		path:  "/tmp/Orbit.ipa",
		ready: true,
		report: ipa.Report{
			DisplayName: "Orbit",
			BundleID:    "com.example.orbit",
			Version:     "1.2.0",
		},
	}})
	m.selected.Set(0)
	m.section.Set("交接")
	m.taskStage.Set(4)
	tt.Frame()

	if !m.directHighMem.Peek() || m.directFileSharing.Peek() {
		t.Fatalf("unexpected initial direct options: highMem=%v fileSharing=%v", m.directHighMem.Peek(), m.directFileSharing.Peek())
	}
	if err := tt.Click("签名前高级选项"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(250 * time.Millisecond)
	if err := tt.Click("启用高内存权限 (Increased Memory Limit)"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("开启「文件」App 共享 (UIFileSharingEnabled)"); err != nil {
		t.Fatal(err)
	}
	m.directCustomName.Set("Orbit Custom")
	tt.Frame()
	if m.directHighMem.Peek() || !m.directFileSharing.Peek() || m.directCustomName.Peek() != "Orbit Custom" {
		t.Fatalf("direct signing options did not update: highMem=%v fileSharing=%v customName=%q",
			m.directHighMem.Peek(), m.directFileSharing.Peek(), m.directCustomName.Peek())
	}
}
