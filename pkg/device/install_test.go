package device

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"testing"

	"howett.net/plist"
)

type fakeInstallConn struct {
	written []byte
	reply   []byte
	read    int
}

func (f *fakeInstallConn) Write(p []byte) (int, error) {
	f.written = append(f.written, p...)
	return len(p), nil
}

func (f *fakeInstallConn) Read(p []byte) (int, error) {
	if f.read >= len(f.reply) {
		return 0, io.EOF
	}
	n := copy(p, f.reply[f.read:])
	f.read += n
	return n, nil
}

func (f *fakeInstallConn) Close() error { return nil }

func encodePlistFrameBytes(v any) []byte {
	raw, _ := plist.Marshal(v, plist.XMLFormat)
	out := make([]byte, 4+len(raw))
	binary.BigEndian.PutUint32(out[:4], uint32(len(raw)))
	copy(out[4:], raw)
	return out
}

func TestInstallStagedPackageStreamsProgressAndHandlesErrors(t *testing.T) {
	var reply bytes.Buffer
	reply.Write(encodePlistFrameBytes(map[string]any{"PercentComplete": int64(50), "Status": "ExtractingPackage"}))
	reply.Write(encodePlistFrameBytes(map[string]any{"PercentComplete": int64(100), "Status": "Complete"}))

	conn := &fakeInstallConn{reply: reply.Bytes()}
	var pcts []int
	err := InstallStagedPackage(conn, "PublicStaging/SideStore.app", func(pct int, _ string) {
		pcts = append(pcts, pct)
	})
	if err != nil {
		t.Fatalf("InstallStagedPackage failed: %v", err)
	}
	if len(pcts) < 2 || pcts[len(pcts)-1] != 100 {
		t.Fatalf("expected streamed progress ending at 100, got %v", pcts)
	}
	if !bytes.Contains(conn.written, []byte("PublicStaging/SideStore.app")) {
		t.Fatal("Install command missing PackagePath")
	}

	errConn := &fakeInstallConn{
		reply: encodePlistFrameBytes(map[string]any{
			"Error":            "ApplicationVerificationFailed",
			"ErrorDescription": "Failed to verify code signature",
		}),
	}
	if err := InstallStagedPackage(errConn, "PublicStaging/Bad.app", nil); err == nil {
		t.Fatal("expected install error")
	}
}

func TestInstallStagedPackageWithOptionsOmitsPackageTypeForStore(t *testing.T) {
	var reply bytes.Buffer
	reply.Write(encodePlistFrameBytes(map[string]any{"PercentComplete": int64(100), "Status": "Complete"}))

	conn := &fakeInstallConn{reply: reply.Bytes()}
	err := InstallStagedPackageWithOptions(conn, "PublicStaging/StoreApp.ipa", InstallOptions{}, nil)
	if err != nil {
		t.Fatalf("InstallStagedPackageWithOptions failed: %v", err)
	}
	if !bytes.Contains(conn.written, []byte("PublicStaging/StoreApp.ipa")) {
		t.Fatal("Install command missing PackagePath")
	}
	if bytes.Contains(conn.written, []byte("PackageType")) {
		t.Fatal("Store install should not force PackageType=Developer")
	}
}

func TestStagedUpgradeUsesUpgradeCommand(t *testing.T) {
	conn := &fakeInstallConn{reply: encodePlistFrameBytes(map[string]any{"Status": "Complete"})}
	err := installStagedPackage(conn, "PublicStaging/LiveContainer.app", "Upgrade", InstallOptions{PackageType: "Developer"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var request map[string]any
	if _, err := plist.Unmarshal(conn.written[4:], &request); err != nil {
		t.Fatal(err)
	}
	if request["Command"] != "Upgrade" || request["PackagePath"] != "PublicStaging/LiveContainer.app" {
		t.Fatalf("unexpected upgrade request: %v", request)
	}
}

func TestRpPairingFileAndOpackAndDetectTargets(t *testing.T) {
	rpf, err := GenerateRpPairingFile("koiside-test")
	if err != nil {
		t.Fatal(err)
	}
	rpf.AltIRK = bytes.Repeat([]byte{0xAB}, 16)
	raw, err := rpf.MarshalPlist()
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseRpPairingFile(raw)
	if err != nil || parsed.Identifier != rpf.Identifier || len(parsed.AltIRK) != 16 {
		t.Fatalf("RpPairingFile roundtrip mismatch: %+v (%v)", parsed, err)
	}

	in := map[string]any{
		"altIRK":    []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16},
		"accountID": "acc-1",
		"name":      "koiside",
	}
	op := encodeOpackDict(in)
	dec, err := decodeOpackDict(op)
	if err != nil || dec["accountID"] != "acc-1" || dec["name"] != "koiside" {
		t.Fatalf("OPACK roundtrip mismatch: %+v (%v)", dec, err)
	}

	targets := DetectPairingTargets([]InstalledApp{
		{BundleID: "com.SideStore.SideStore.8K49", Name: "SideStore"},
		{BundleID: "com.kdt.livecontainer.8K49", Name: "LiveContainer"},
		{BundleID: "com.rileytestut.AltStore", Name: "AltStore"},
		{BundleID: "com.tencent.xin", Name: "微信"},
	})
	if len(targets) != 3 || targets[0].Name != "SideStore" || targets[1].Name != "LiveContainer" || targets[2].Name != "AltStore" {
		t.Fatalf("unexpected pairing targets: %+v", targets)
	}
	altFound := false
	for _, p := range targets[2].Paths {
		if p == "ALTPairingFile.plist" {
			altFound = true
			break
		}
	}
	if !altFound {
		t.Fatalf("AltStore missing ALTPairingFile.plist in targets: %+v", targets[2])
	}
}
func TestInstallProvisioningProfileSendsMisagentPayload(t *testing.T) {
	conn := &fakeInstallConn{
		reply: encodePlistFrameBytes(map[string]any{"Status": int64(0)}),
	}
	payload := []byte("fake-mobileprovision-bytes")
	sess := &Session{
		startService: func(name string) (io.ReadWriteCloser, error) {
			if name != misagentService {
				t.Fatalf("unexpected service: %s", name)
			}
			return conn, nil
		},
	}
	if err := sess.InstallProvisioningProfile(payload); err != nil {
		t.Fatalf("InstallProvisioningProfile failed: %v", err)
	}

	var req map[string]any
	if _, err := plist.Unmarshal(conn.written[4:], &req); err != nil {
		t.Fatal(err)
	}
	if req["MessageType"] != "Install" || req["ProfileType"] != "Provisioning" {
		t.Fatalf("unexpected misagent message: %+v", req)
	}
	if !bytes.Equal(req["Profile"].([]byte), payload) {
		t.Fatalf("unexpected profile payload in misagent request")
	}
}

func TestInstallProvisioningProfileHandlesRefusal(t *testing.T) {
	conn := &fakeInstallConn{
		reply: encodePlistFrameBytes(map[string]any{
			"Status": int64(1),
			"Error":  "ProfileNotFound",
		}),
	}
	sess := &Session{
		startService: func(_ string) (io.ReadWriteCloser, error) {
			return conn, nil
		},
	}
	if err := sess.InstallProvisioningProfile([]byte("sample")); err == nil {
		t.Fatal("expected error on status != 0, got nil")
	}
}

func TestSetSideStorePairingPreferences(t *testing.T) {
	conn := &afcConn{}
	afc := NewAFC(conn)
	prefsPath := "/Documents/SideStore/Library/Preferences/com.SideStore.SideStore.plist"
	if err := SetSideStorePairingPreferences(afc, prefsPath); err != nil {
		t.Fatalf("SetSideStorePairingPreferences failed: %v", err)
	}
	// Verify written bytes contain isPairingReset and rppairing
	if !bytes.Contains(conn.written, []byte("isPairingReset")) || !bytes.Contains(conn.written, []byte("rppairing")) {
		t.Fatalf("expected written preferences to contain isPairingReset and rppairing, got: %s", string(conn.written))
	}
}

func writeTestIPAForInstall(t *testing.T, dir, bundleID string, withMetadata bool) string {
	t.Helper()
	p := filepath.Join(dir, "StoreApp.ipa")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	infoBytes, _ := plist.Marshal(map[string]any{
		"CFBundleIdentifier": bundleID,
		"CFBundleExecutable": "StoreApp",
	}, plist.XMLFormat)
	w, err := zw.Create("Payload/StoreApp.app/Info.plist")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(infoBytes); err != nil {
		t.Fatal(err)
	}
	if withMetadata {
		metaBytes, _ := plist.Marshal(map[string]any{
			"itemId":                            uint64(736536022),
			"softwareVersionBundleId":           bundleID,
			"softwareVersionExternalIdentifier": uint64(891730218),
		}, plist.BinaryFormat)
		mw, err := zw.Create("iTunesMetadata.plist")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := mw.Write(metaBytes); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestBuildBlockedUpdateMetadata(t *testing.T) {
	dir := t.TempDir()
	ipaPath := writeTestIPAForInstall(t, dir, "com.example.store", true)
	blocked, err := BuildBlockedUpdateMetadata(ipaPath)
	if err != nil {
		t.Fatalf("BuildBlockedUpdateMetadata failed: %v", err)
	}
	if !bytes.HasPrefix(blocked, []byte("bplist")) {
		t.Fatalf("expected binary plist, got %q", blocked[:min(8, len(blocked))])
	}
	var parsed map[string]any
	if _, err := plist.Unmarshal(blocked, &parsed); err != nil {
		t.Fatalf("unmarshal blocked metadata: %v", err)
	}
	if parsed["softwareVersionExternalIdentifier"] != BlockedAppStoreVersionID {
		t.Fatalf("expected blocked version ID %d, got %v", BlockedAppStoreVersionID, parsed["softwareVersionExternalIdentifier"])
	}

	noMetaIPA := writeTestIPAForInstall(t, t.TempDir(), "com.example.nometa", false)
	if _, err := BuildBlockedUpdateMetadata(noMetaIPA); err == nil {
		t.Fatal("expected error when IPA has no iTunesMetadata.plist")
	}
}

func TestIsAppInstalledLookup(t *testing.T) {
	lookupInstalled := &fakeInstallConn{
		reply: encodePlistFrameBytes(map[string]any{
			"LookupResult": map[string]any{
				"com.example.store": map[string]any{"CFBundleIdentifier": "com.example.store"},
			},
		}),
	}
	sess := &Session{
		startService: func(name string) (io.ReadWriteCloser, error) {
			if name != installationProxyService {
				t.Fatalf("unexpected service: %s", name)
			}
			return lookupInstalled, nil
		},
	}
	ok, err := sess.IsAppInstalled("com.example.store")
	if err != nil || !ok {
		t.Fatalf("expected installed=true, got ok=%v err=%v", ok, err)
	}
	var req map[string]any
	if _, err := plist.Unmarshal(lookupInstalled.written[4:], &req); err != nil {
		t.Fatal(err)
	}
	if req["Command"] != "Lookup" {
		t.Fatalf("expected Lookup command, got %v", req["Command"])
	}

	lookupMissing := &fakeInstallConn{
		reply: encodePlistFrameBytes(map[string]any{"LookupResult": map[string]any{}}),
	}
	sess.startService = func(_ string) (io.ReadWriteCloser, error) { return lookupMissing, nil }
	ok, err = sess.IsAppInstalled("com.example.missing")
	if err != nil || ok {
		t.Fatalf("expected installed=false, got ok=%v err=%v", ok, err)
	}
}

func TestInstallIPAFileAutoUpgradeAndBlockUpdates(t *testing.T) {
	ipaPath := writeTestIPAForInstall(t, t.TempDir(), "com.example.store", true)

	var lookupConn, installConn *fakeInstallConn
	instCalls := 0
	sess := &Session{
		startService: func(name string) (io.ReadWriteCloser, error) {
			switch name {
			case "com.apple.afc":
				return &afcConn{}, nil
			case installationProxyService:
				instCalls++
				if instCalls == 1 {
					lookupConn = &fakeInstallConn{
						reply: encodePlistFrameBytes(map[string]any{
							"LookupResult": map[string]any{
								"com.example.store": map[string]any{"CFBundleIdentifier": "com.example.store"},
							},
						}),
					}
					return lookupConn, nil
				}
				installConn = &fakeInstallConn{
					reply: encodePlistFrameBytes(map[string]any{"PercentComplete": int64(100), "Status": "Complete"}),
				}
				return installConn, nil
			default:
				t.Fatalf("unexpected service: %s", name)
				return nil, nil
			}
		},
	}

	err := sess.InstallIPAFile(ipaPath, InstallOptions{
		AutoUpgrade:  true,
		BlockUpdates: true,
	}, nil)
	if err != nil {
		t.Fatalf("InstallIPAFile failed: %v", err)
	}
	if lookupConn == nil || installConn == nil {
		t.Fatalf("expected lookup and install proxy calls, got %d", instCalls)
	}
	var req map[string]any
	if _, err := plist.Unmarshal(installConn.written[4:], &req); err != nil {
		t.Fatal(err)
	}
	if req["Command"] != "Upgrade" {
		t.Fatalf("expected Upgrade when app is already installed, got %v", req["Command"])
	}
	clientOpts, _ := req["ClientOptions"].(map[string]any)
	if clientOpts["CFBundleIdentifier"] != "com.example.store" {
		t.Fatalf("expected CFBundleIdentifier=com.example.store, got %v", clientOpts["CFBundleIdentifier"])
	}
	rawMeta, ok := clientOpts["iTunesMetadata"].([]byte)
	if !ok || len(rawMeta) == 0 {
		t.Fatalf("expected binary iTunesMetadata in ClientOptions, got %T", clientOpts["iTunesMetadata"])
	}
	var meta map[string]any
	if _, err := plist.Unmarshal(rawMeta, &meta); err != nil {
		t.Fatalf("unmarshal ClientOptions iTunesMetadata: %v", err)
	}
	if meta["softwareVersionExternalIdentifier"] != BlockedAppStoreVersionID {
		t.Fatalf("expected blocked version ID %d, got %v", BlockedAppStoreVersionID, meta["softwareVersionExternalIdentifier"])
	}
}
