package shell

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/egoist/mygo/ui"

	app "koiside/internal/desktop/app"
	"koiside/pkg/device"
	"koiside/pkg/ipa"
)

func makeTestIconPNG() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 128, 128))
	for y := range 128 {
		for x := range 128 {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x * 2), G: uint8(y * 2), B: 200, A: 255})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func BenchmarkCachedBitmap(b *testing.B) {
	pngData := makeTestIconPNG()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if bm := cachedBitmap(pngData); bm == nil {
			b.Fatal("nil bitmap")
		}
	}
}

func BenchmarkShellViewHome(b *testing.B) {
	services := app.New()
	m := Open(nil, services)
	m.appearance.Set("dark")
	m.language.Set("zh-Hans")
	m.section.Set("准备")
	m.devices.Set([]device.Device{{ID: 1, ConnectionType: "USB"}})
	icon := makeTestIconPNG()
	m.files.Set([]archiveState{
		{
			path:      "/Users/test/Orbit_1.2.0.ipa",
			sizeBytes: 28400000,
			ready:     true,
			report: ipa.Report{
				DisplayName: "Orbit",
				BundleID:    "com.example.orbit",
				Version:     "1.2.0",
				IconPNG:     icon,
			},
		},
		{
			path:      "/Users/test/Stream_3.1.0.ipa",
			sizeBytes: 62700000,
			ready:     true,
			report: ipa.Report{
				DisplayName: "Stream",
				BundleID:    "com.example.stream",
				Version:     "3.1.0",
				IconPNG:     icon,
			},
		},
	})

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		ui.Render(m.view, 960, 640, 2)
	}
}

func BenchmarkShellViewDeviceApps(b *testing.B) {
	services := app.New()
	m := Open(nil, services)
	m.appearance.Set("dark")
	m.language.Set("zh-Hans")
	apps := make([]device.InstalledApp, 100)
	for i := range apps {
		apps[i] = device.InstalledApp{
			BundleID: fmt.Sprintf("com.example.app%03d", i),
			Name:     fmt.Sprintf("App %03d", i),
			Version:  "1.0.0",
			TeamID:   "TEAM123456",
			Signer:   "Apple Development: Test",
		}
	}
	m.SetSnapshot(device.Snapshot{
		Device: device.Device{ID: 1, UDID: "UDID-1", ConnectionType: "USB"},
		Info:   device.Info{Name: "iPhone", Version: "27.0"},
		Apps:   apps,
	}, nil)
	m.section.Set("设备")
	m.deviceTab.Set(1)

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		ui.Render(m.view, 960, 640, 2)
	}
}
