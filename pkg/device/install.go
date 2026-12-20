package device

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"howett.net/plist"
)

// InstallProgress reports staging upload and installation_proxy progress (0..100).
type InstallProgress func(pct int, status string)

// Mkdir creates a directory path (recursively) inside the connected AFC service.
func (a *AFC) Mkdir(remotePath string) error {
	clean := path.Clean(remotePath)
	if clean == "." || clean == "/" {
		return nil
	}
	parts := strings.Split(strings.TrimPrefix(clean, "/"), "/")
	cur := ""
	if strings.HasPrefix(clean, "/") {
		cur = ""
	}
	for _, p := range parts {
		if p == "" {
			continue
		}
		if cur == "" && strings.HasPrefix(clean, "/") {
			cur = "/" + p
		} else if cur == "" {
			cur = p
		} else {
			cur = cur + "/" + p
		}
		_, _, _ = a.roundTrip(afcOpMakeDir, append([]byte(cur), 0), nil)
	}
	return nil
}

// WriteFile writes raw bytes to remotePath directly using 512 KB chunks.
func (a *AFC) WriteFile(remotePath string, body []byte) error {
	return a.writeFile(remotePath, body)
}

// UploadDir recursively uploads localDir to remoteDir via AFC.
func (a *AFC) UploadDir(localDir, remoteDir string, onProgress func(uploaded, total int64)) error {
	var total int64
	_ = filepath.WalkDir(localDir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if info, statErr := d.Info(); statErr == nil {
				total += info.Size()
			}
		}
		return nil
	})
	if total == 0 {
		total = 1
	}

	if err := a.Mkdir(remoteDir); err != nil {
		return err
	}

	var uploaded int64
	return filepath.WalkDir(localDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(localDir, p)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		remotePath := path.Join(remoteDir, filepath.ToSlash(rel))
		if d.IsDir() {
			return a.Mkdir(remotePath)
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		fi, err := f.Stat()
		if err != nil {
			_ = f.Close()
			return err
		}
		fileSize := fi.Size()
		writeErr := a.WriteReader(remotePath, f, fileSize, func(fileUploaded, _ int64) {
			if onProgress != nil {
				onProgress(uploaded+fileUploaded, total)
			}
		})
		_ = f.Close()
		if writeErr != nil {
			return writeErr
		}
		uploaded += fileSize
		return nil
	})
}

// InstallAppDir uploads a signed .app directory to PublicStaging/<name> via com.apple.afc
// and triggers com.apple.mobile.installation_proxy Install.
func (s *Session) InstallAppDir(appDir string, onProgress InstallProgress) error {
	return s.installAppDir(appDir, "Install", onProgress)
}

// UpgradeAppDir replaces an installed app using installation_proxy Upgrade.
func (s *Session) UpgradeAppDir(appDir string, onProgress InstallProgress) error {
	return s.installAppDir(appDir, "Upgrade", onProgress)
}

func (s *Session) installAppDir(appDir, command string, onProgress InstallProgress) error {
	report := func(pct int, status string) {
		if onProgress != nil {
			onProgress(pct, status)
		}
	}

	report(5, "Connecting to AFC")
	afcConn, err := s.StartService("com.apple.afc")
	if err != nil {
		return fmt.Errorf("device: start com.apple.afc: %w", err)
	}
	afc := NewAFC(afcConn)
	stageDir := path.Join("PublicStaging", filepath.Base(appDir))

	report(10, "Uploading app bundle")
	uploadErr := afc.UploadDir(appDir, stageDir, func(uploaded, total int64) {
		pct := 10 + int(float64(uploaded)*60.0/float64(total))
		if pct > 70 {
			pct = 70
		}
		report(pct, "Uploading app bundle")
	})
	_ = afc.Close()
	if uploadErr != nil {
		return fmt.Errorf("device: upload to %s: %w", stageDir, uploadErr)
	}

	report(72, "Connecting to installation_proxy")
	instConn, err := s.StartService("com.apple.mobile.installation_proxy")
	if err != nil {
		return fmt.Errorf("device: start installation_proxy: %w", err)
	}
	defer instConn.Close()

	return installStagedPackage(instConn, stageDir, command, InstallOptions{PackageType: "Developer"}, onProgress)
}

// BlockedAppStoreVersionID is written into softwareVersionExternalIdentifier when
// blocking App Store updates, exceeding any real Apple external version ID.
const BlockedAppStoreVersionID uint64 = 2_000_000_000

// InstallOptions configures installation_proxy ClientOptions and behavior for staged packages.
type InstallOptions struct {
	// PackageType overrides ClientOptions["PackageType"] (e.g. "Developer"). Empty omits it (standard for Store IPAs).
	PackageType string
	// BundleID identifies the app for AutoUpgrade lookup and ClientOptions["CFBundleIdentifier"].
	// When empty during InstallIPAFile with AutoUpgrade, it is read from Payload/*.app/Info.plist.
	BundleID string
	// AutoUpgrade checks installation_proxy before installing and switches to Command="Upgrade"
	// when the app is already installed, preserving its sandbox data in place.
	AutoUpgrade bool
	// BlockUpdates rewrites the IPA's iTunesMetadata.plist softwareVersionExternalIdentifier to
	// BlockedAppStoreVersionID and sends it via ClientOptions["iTunesMetadata"] so App Store
	// does not offer updates for the installed version.
	BlockUpdates bool
	// ITunesMetadata overrides ClientOptions["iTunesMetadata"] directly with raw binary plist bytes.
	// Takes precedence over BlockUpdates if explicitly set.
	ITunesMetadata []byte
}

// IsAppInstalled queries installation_proxy Lookup for a single bundleID.
func (s *Session) IsAppInstalled(bundleID string) (bool, error) {
	bundleID = strings.TrimSpace(bundleID)
	if bundleID == "" {
		return false, nil
	}
	conn, err := s.StartService(installationProxyService)
	if err != nil {
		return false, fmt.Errorf("device: start installation_proxy: %w", err)
	}
	defer conn.Close()

	req := map[string]any{
		"Command": "Lookup",
		"ClientOptions": map[string]any{
			"ApplicationType":  "Any",
			"BundleIDs":        []string{bundleID},
			"ReturnAttributes": []string{"CFBundleIdentifier"},
		},
	}
	if err := writePlistFrame(conn, req); err != nil {
		return false, err
	}
	reply, err := readPlistFrame(conn)
	if err != nil {
		return false, fmt.Errorf("device: installation_proxy lookup read: %w", err)
	}
	if errMsg := stringValue(reply["Error"]); errMsg != "" {
		return false, fmt.Errorf("device: installation_proxy lookup: %s", errMsg)
	}
	lookupRes, ok := reply["LookupResult"].(map[string]any)
	if !ok {
		return false, errors.New("device: installation_proxy lookup missing LookupResult")
	}
	_, installed := lookupRes[bundleID]
	return installed, nil
}

func readIPAEntryLimited(zf *zip.File, limit int64, label string) ([]byte, error) {
	rc, err := zf.Open()
	if err != nil {
		return nil, fmt.Errorf("device: open %s: %w", label, err)
	}
	b, readErr := io.ReadAll(io.LimitReader(rc, limit+1))
	_ = rc.Close()
	if readErr != nil {
		return nil, fmt.Errorf("device: read %s: %w", label, readErr)
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("device: %s exceeds 4 MiB limit", label)
	}
	return b, nil
}

func readIPAMetadataAndBundleID(ipaPath string, wantMeta, wantBundleID bool) (bundleID string, metaRaw []byte, err error) {
	r, err := zip.OpenReader(ipaPath)
	if err != nil {
		return "", nil, fmt.Errorf("device: open IPA for metadata: %w", err)
	}
	defer r.Close()

	const maxPlistBytes = 4 << 20
	for _, zf := range r.File {
		if wantMeta && len(metaRaw) == 0 && zf.Name == "iTunesMetadata.plist" {
			b, readErr := readIPAEntryLimited(zf, maxPlistBytes, "iTunesMetadata.plist")
			if readErr != nil {
				return "", nil, readErr
			}
			metaRaw = b
		} else if wantBundleID && bundleID == "" &&
			strings.HasPrefix(zf.Name, "Payload/") &&
			strings.HasSuffix(zf.Name, ".app/Info.plist") &&
			!strings.Contains(zf.Name, "/Watch/") {
			parts := strings.Split(zf.Name, "/")
			if len(parts) == 3 && strings.HasSuffix(parts[1], ".app") {
				b, readErr := readIPAEntryLimited(zf, maxPlistBytes, "Info.plist")
				if readErr != nil {
					return "", nil, readErr
				}
				var info map[string]any
				if _, uErr := plist.Unmarshal(b, &info); uErr == nil && info != nil {
					bundleID = strings.TrimSpace(stringValue(info["CFBundleIdentifier"]))
				}
			}
		}
		if (!wantMeta || len(metaRaw) > 0) && (!wantBundleID || bundleID != "") {
			break
		}
	}
	return bundleID, metaRaw, nil
}

func encodeBlockedUpdateMetadata(raw []byte) ([]byte, error) {
	if len(raw) == 0 {
		return nil, errors.New("device: IPA has no iTunesMetadata.plist; cannot block App Store updates")
	}
	var record map[string]any
	if _, err := plist.Unmarshal(raw, &record); err != nil || record == nil {
		return nil, fmt.Errorf("device: parse iTunesMetadata.plist: %w", err)
	}
	record["softwareVersionExternalIdentifier"] = BlockedAppStoreVersionID
	bin, err := plist.Marshal(record, plist.BinaryFormat)
	if err != nil {
		return nil, fmt.Errorf("device: encode blocked iTunesMetadata.plist: %w", err)
	}
	return bin, nil
}

// BuildBlockedUpdateMetadata extracts iTunesMetadata.plist from ipaPath, raises
// softwareVersionExternalIdentifier to BlockedAppStoreVersionID, and returns binary plist bytes.
func BuildBlockedUpdateMetadata(ipaPath string) ([]byte, error) {
	_, raw, err := readIPAMetadataAndBundleID(ipaPath, true, false)
	if err != nil {
		return nil, err
	}
	return encodeBlockedUpdateMetadata(raw)
}

// InstallIPAFile streams a local .ipa file to PublicStaging/<name>.ipa via com.apple.afc
// and installs (or upgrades when opts.AutoUpgrade is set and the app is already installed)
// via com.apple.mobile.installation_proxy without re-signing.
func (s *Session) InstallIPAFile(ipaPath string, opts InstallOptions, onProgress InstallProgress) error {
	report := func(pct int, status string) {
		if onProgress != nil {
			onProgress(pct, status)
		}
	}

	opts.BundleID = strings.TrimSpace(opts.BundleID)
	needMeta := opts.BlockUpdates && len(opts.ITunesMetadata) == 0
	needBundleID := opts.BundleID == "" && opts.AutoUpgrade
	if needMeta || needBundleID {
		bid, rawMeta, readErr := readIPAMetadataAndBundleID(ipaPath, needMeta, needBundleID)
		if readErr != nil && needMeta {
			return readErr
		}
		if needMeta {
			blockedMeta, err := encodeBlockedUpdateMetadata(rawMeta)
			if err != nil {
				return err
			}
			opts.ITunesMetadata = blockedMeta
		}
		if needBundleID && bid != "" {
			opts.BundleID = bid
		}
	}

	command := "Install"
	if opts.AutoUpgrade && opts.BundleID != "" {
		report(3, "Checking existing installation")
		installed, err := s.IsAppInstalled(opts.BundleID)
		if err != nil {
			return err
		}
		if installed {
			command = "Upgrade"
		}
	}

	f, err := os.Open(ipaPath)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	total := st.Size()
	if total <= 0 {
		total = 1
	}

	report(5, "Connecting to AFC")
	afcConn, err := s.StartService("com.apple.afc")
	if err != nil {
		return fmt.Errorf("device: start com.apple.afc: %w", err)
	}
	afc := NewAFC(afcConn)
	_ = afc.Mkdir("PublicStaging")
	stagePath := path.Join("PublicStaging", filepath.Base(ipaPath))

	report(10, "Uploading IPA")
	uploadErr := afc.WriteReader(stagePath, f, total, func(uploaded, tot int64) {
		if tot <= 0 {
			tot = 1
		}
		pct := 10 + int(float64(uploaded)*60.0/float64(tot))
		if pct > 70 {
			pct = 70
		}
		report(pct, "Uploading IPA")
	})
	_ = afc.Close()
	if uploadErr != nil {
		return fmt.Errorf("device: upload to %s: %w", stagePath, uploadErr)
	}

	defer func() {
		if cleanConn, cErr := s.StartService("com.apple.afc"); cErr == nil {
			cleanAFC := NewAFC(cleanConn)
			_ = cleanAFC.Remove(stagePath)
			_ = cleanAFC.Close()
		}
	}()

	report(72, "Connecting to installation_proxy")
	instConn, err := s.StartService("com.apple.mobile.installation_proxy")
	if err != nil {
		return fmt.Errorf("device: start installation_proxy: %w", err)
	}
	defer instConn.Close()

	return installStagedPackage(instConn, stagePath, command, opts, onProgress)
}

// InstallStagedPackageWithOptions sends Install to installation_proxy with configurable ClientOptions.
func InstallStagedPackageWithOptions(conn io.ReadWriteCloser, packagePath string, opts InstallOptions, onProgress InstallProgress) error {
	return installStagedPackage(conn, packagePath, "Install", opts, onProgress)
}

func installStagedPackage(conn io.ReadWriteCloser, packagePath, command string, opts InstallOptions, onProgress InstallProgress) error {
	clientOpts := map[string]any{}
	if opts.PackageType != "" {
		clientOpts["PackageType"] = opts.PackageType
	}
	if opts.BundleID != "" {
		clientOpts["CFBundleIdentifier"] = opts.BundleID
	}
	if len(opts.ITunesMetadata) > 0 {
		clientOpts["iTunesMetadata"] = opts.ITunesMetadata
	}
	req := map[string]any{
		"Command":       command,
		"PackagePath":   packagePath,
		"ClientOptions": clientOpts,
	}
	if err := writePlistFrame(conn, req); err != nil {
		return err
	}
	return watchInstallProgress(conn, onProgress)
}

// InstallStagedPackage sends the Install command to installation_proxy and streams progress until Complete.
func InstallStagedPackage(conn io.ReadWriteCloser, packagePath string, onProgress InstallProgress) error {
	return InstallStagedPackageWithOptions(conn, packagePath, InstallOptions{PackageType: "Developer"}, onProgress)
}

func watchInstallProgress(conn io.ReadWriteCloser, onProgress InstallProgress) error {
	for {
		reply, err := readPlistFrame(conn)
		if err != nil {
			return fmt.Errorf("device: installation_proxy read: %w", err)
		}
		if errDesc, _ := reply["ErrorDescription"].(string); errDesc != "" {
			if errCode, _ := reply["Error"].(string); errCode != "" {
				return fmt.Errorf("device: install failed (%s): %s", errCode, errDesc)
			}
			return fmt.Errorf("device: install failed: %s", errDesc)
		}
		if errCode, _ := reply["Error"].(string); errCode != "" {
			return fmt.Errorf("device: install failed: %s", errCode)
		}
		status, _ := reply["Status"].(string)
		if pct, ok := numberOrZero(reply["PercentComplete"]); ok && onProgress != nil {
			scaled := 70 + (pct*30)/100
			if status == "" {
				status = "Installing"
			}
			onProgress(scaled, status)
		}
		if status == "Complete" {
			if onProgress != nil {
				onProgress(100, "Complete")
			}
			return nil
		}
	}
}

func numberOrZero(v any) (int, bool) {
	switch x := v.(type) {
	case int:
		return x, true
	case int64:
		return int(x), true
	case uint64:
		return int(x), true
	default:
		return 0, false
	}
}

// EnableWifiDebugging enables wireless lockdown debugging on the device so lockdown pairing works over Wi-Fi/tunnel.
func (s *Session) EnableWifiDebugging() error {
	reply, err := exchange(s.conn, map[string]any{
		"Label":   "koiside",
		"Request": "SetValue",
		"Domain":  "com.apple.mobile.wireless_lockdown",
		"Key":     "EnableWifiDebugging",
		"Value":   true,
	})
	if err != nil {
		return err
	}
	if errMsg := stringValue(reply["Error"]); errMsg != "" {
		return fmt.Errorf("device: enable wifi debugging: %s", errMsg)
	}
	return nil
}

// ExportLockdownPairingPlist reads the usbmuxd pairing record for udid, injects UDID,
// and serializes it as XML plist bytes (compatible with SideStore PairingFile_Lockdown.plist).
func ExportLockdownPairingPlist(dial Dialer, udid string) ([]byte, error) {
	if dial == nil {
		dial = func() (io.ReadWriteCloser, error) {
			return NewDialerConn()
		}
	}
	conn, err := dial()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	rec, err := New(conn).ReadPairRecord(udid)
	if err != nil {
		return nil, err
	}
	doc := map[string]any{
		"HostID":            rec.HostID,
		"SystemBUID":        rec.SystemBUID,
		"HostCertificate":   rec.HostCertificate,
		"HostPrivateKey":    rec.HostPrivateKey,
		"DeviceCertificate": rec.DeviceCertificate,
		"RootCertificate":   rec.RootCertificate,
		"UDID":              udid,
	}
	return plist.Marshal(doc, plist.XMLFormat)
}
