package signing

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

	"howett.net/plist"

	"koiside/pkg/devportal"
)

// Property test for commit ee18de5: unprovisioned extensions must never silently use MainProfile.
func TestSignAppBundleExtensionIsolationProperty(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "Apple Development: Test"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}

	appDir := t.TempDir()
	mainInfo, _ := plist.Marshal(map[string]any{
		"CFBundleIdentifier": "com.example.app",
		"CFBundleExecutable": "AppBin",
	}, plist.XMLFormat)
	_ = os.WriteFile(filepath.Join(appDir, "Info.plist"), mainInfo, 0o644)
	_ = os.WriteFile(filepath.Join(appDir, "AppBin"), []byte("not-macho"), 0o755)

	extDir := filepath.Join(appDir, "PlugIns", "Widget.appex")
	_ = os.MkdirAll(extDir, 0o755)
	extInfo, _ := plist.Marshal(map[string]any{
		"CFBundleIdentifier": "com.example.app.widget",
		"CFBundleExecutable": "WidgetBin",
	}, plist.XMLFormat)
	_ = os.WriteFile(filepath.Join(extDir, "Info.plist"), extInfo, 0o644)
	_ = os.WriteFile(filepath.Join(extDir, "WidgetBin"), []byte("not-macho"), 0o755)

	cfg := BundleSignConfig{
		TeamID: "TEAM123456",
		Cert: &devportal.CertificateIdentity{
			PrivateKey:  key,
			Certificate: cert,
		},
		MainProfile: &ProvisioningProfile{
			Raw:          []byte("main-prof"),
			Entitlements: map[string]any{"application-identifier": "TEAM123456.com.example.app"},
		},
		ExtProfiles:                 map[string]*ProvisioningProfile{},
		DropUnprovisionedExtensions: false,
	}

	err = SignAppBundle(appDir, cfg)
	if err == nil {
		t.Fatal("expected error when extension lacks its own profile and DropUnprovisionedExtensions is false")
	}
}

func BenchmarkBuildCodeResources(b *testing.B) {
	dir := b.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "Info.plist"), []byte("<plist></plist>"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "MainApp"), []byte("exec"), 0o755)
	payload := make([]byte, 128*1024)
	for i := range 8 {
		_ = os.WriteFile(filepath.Join(dir, "asset_"+string(rune('0'+i))+".bin"), payload, 0o644)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := BuildCodeResources(dir, "MainApp"); err != nil {
			b.Fatal(err)
		}
	}
}
