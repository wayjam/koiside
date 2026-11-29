<div align="center">

<img src="docs/images/readme-brand.webp" alt="KoiSide — Sideloading, made simple." width="100%" />

**Prepare, sign, and sideload your own iPhone apps with guidance along the way.**

[![Platform](https://img.shields.io/badge/macOS_14%2B-Apple_Silicon_%26_Intel-black?logo=apple)](https://github.com/wayjam/koiside/releases)
[![Go](https://img.shields.io/badge/Go-1.27.4%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/)

[Download](https://github.com/wayjam/koiside/releases) · [Build from source](#build-from-source) · [Report an issue](https://github.com/wayjam/koiside/issues)

</div>

## Why KoiSide?

Start with an IPA and follow a guided sideloading workflow. KoiSide helps you inspect the file, choose an installation route, make optional changes, and find the next step on your iPhone. Return later to continue a task or review refresh instructions.

Built in Go with [mygo](https://github.com/egoist/mygo), KoiSide uses GPU-rendered native UI with light and dark appearances. Device communication and IPA preparation run within the app, with macOS system services handling the connection to your iPhone.

## Features

- **Pure Go architecture with zero external dependencies.** All iOS device protocols (usbmuxd, lockdown, AFC, house_arrest, installation_proxy, AMFI, and misagent), Apple GrandSlam SRP authentication, and Mach-O code signing run natively within the app. No iTunes, Homebrew, or external command-line utilities required.
- **Inspect, modify, and prepare IPA files.** Inspect bundle structure, minimum OS versions, component trees, architectures, and FairPlay encryption flags. Modify display names or Bundle IDs with before-and-after diff previews while preserving the original file. Inspection and export work fully offline.
- **App Store search, version history, and SINF direct install.** Search the App Store across regions, inspect version identifiers, download official IPAs, and install FairPlay SINF packages over USB without re-signing.
- **Fast profile renewal via misagent.** Renew active provisioning profiles directly on the device in seconds without re-signing binaries or re-uploading large IPA archives.
- **App extension management for free App ID quotas.** Automatically inspect and register application extensions or exclude unneeded extensions to stay within Apple's 10 App ID rolling limit.
- **On-device pairing automation.** Generate and inject Lockdown and RemotePairing (RPPairing) credentials into SideStore, LiveContainer, AltStore, and other pairing-aware apps over USB. Automatically configure SideStore preferences for immediate remote pairing.
- **Bypass the 3-app limit with LiveContainer.** Install standalone or combined LiveContainer editions. Inspect container-guest states (Shared, Multitask, and isolated data containers) and export signed iOS Shortcuts for one-tap launch.
- **Keychain security model.** Apple ID session tokens, developer keys, and machine credentials are stored in macOS Keychain. Passwords remain in memory only during authentication and are never written to disk.
- **Headless CLI and Model Context Protocol (MCP) server.** Drive device queries, IPA inspection, and sideloading operations from the terminal or connect AI coding agents via standard stdio MCP tools.
- **Importable core packages under `pkg/`.** Core sideloading capabilities (device lockdown/AFC/misagent, Apple authentication, Developer Portal, App Store downloader, and pure-Go Mach-O code signing) live under `pkg/` with zero internal dependencies and can be imported directly into other Go projects.
- **Headless server binary.** `cmd/koiside-server` ships as a compact, headless service (~9 MB) with no desktop UI, GPU, or font dependencies, designed for local background automation and Linux/NAS home servers.
- **Multilingual interface.** Native support for Simplified Chinese, English, Japanese, and Russian.

## Screenshots

| Device & pairing | Sideload help & tools |
| --- | --- |
| <img src="docs/screenshots/device.webp" alt="Connected iPhone, sideloading tools, and pairing options" width="400" /> | <img src="docs/screenshots/help.webp" alt="Sideloading routes and contextual setup guides" width="400" /> |

## Free Apple Account Limits and Solutions

Apple enforces specific restrictions on free Personal Team accounts:

| Apple restriction | Impact | KoiSide solution |
| :--- | :--- | :--- |
| **7-day signature expiry** | Apps stop opening after 7 days | **Misagent fast renewal:** Renew profiles in seconds over USB without re-signing.<br>**On-device refresh:** Export a signed iOS Shortcut paired with LocalDevVPN for daily automated background refresh. |
| **3 active sideloaded apps** | SpringBoard refuses a fourth app | **LiveContainer integration:** Run multiple containerized apps within a single signed host slot without consuming additional SpringBoard slots. |
| **10 App IDs per 7 days** | Apps with extensions consume multiple IDs | **Extension pruning:** Choose whether to register extensions or install the main app alone, keeping App ID usage predictable. |

## Install

Requires **macOS 14 or later on Apple Silicon or Intel**.

1. Download the macOS `arm64` (Apple Silicon) or `amd64` (Intel) build from [Releases](https://github.com/wayjam/koiside/releases).
2. Extract the archive or open the disk image and move **KoiSide.app** to **Applications**.
3. Open KoiSide and select an IPA. Connect and unlock your iPhone when prompted, then confirm **Trust** on the device.

For an ad-hoc signed build that macOS blocks, review the app's source and follow Apple's instructions for opening an app from an unidentified developer. [Apple's opening instructions](https://support.apple.com/en-us/102445)

### Sideloading requirements

- Free Personal Team provisioning profiles expire after seven days. Refresh before expiry through KoiSide's USB renewal or the on-device Shortcuts workflow.
- USB file transfer and installation have separate outcomes. USB transfer stages the IPA into the app's document container; the target tool completes installation on the device.
- In-container apps run under LiveContainer's sandbox. Compatibility varies depending on app architectures and system APIs.

### Core workflows

#### 1. Direct desktop sign and USB install
1. Select an IPA file in KoiSide or choose an official build from **Device → Install Tools**.
2. Connect and unlock your iPhone over USB, then confirm **Trust** on the device.
3. Sign in to your Apple Account under **Apple Account → Apple Account (Developer)**.
4. Click **Sign & Install Directly via USB**. If the IPA includes extensions, choose whether to register App IDs for all extensions or install the main app only.
5. On the iPhone, enable Developer Mode (**Settings → Privacy & Security → Developer Mode**), restart when prompted, and trust your certificate in **Settings → General → VPN & Device Management**.

#### 2. On-device refresh and pairing setup
1. Install SideStore or the LiveContainer + SideStore combined edition from **Device**.
2. Click **Generate & Place Pairing Files** to write pairing files and configure RemoteRP preferences automatically.
3. Open **Sideload Help → iPhone Shortcuts** and export the **Refresh App Signatures** shortcut.
4. AirDrop the shortcut to your iPhone, add it in the Shortcuts app, connect LocalDevVPN, and test running it. To automate, create a daily **Time of Day** personal automation.

#### 3. LiveContainer Home Screen shortcuts and multitasking
1. Open LiveContainer on your iPhone, import your apps, and test that they launch.
2. Hold an app card, select **Settings**, and tap **Convert to Shared App**. Set **Multitask** to **Yes** if you want the app to stay active when switching back to the launcher.
3. In KoiSide, open **Sideload Help → iPhone Shortcuts → Launch App from Home Screen**.
4. Select the detected app and its data container, then export the signed shortcut to place an icon directly on your Home Screen.

#### 4. App Store search and official package installation
1. Sign in to your App Store account under **Apple Account → App Store Account**.
2. Open **Store**, search for an app, and select **Version History** to pick a specific release.
3. Download the official package and click **Install IPA** to install the genuine SINF package directly over USB without re-signing.

### Recovering expired apps without data loss

If an installed app expires before renewal, do not delete it from your iPhone. Deleting the app removes its sandbox data.

1. Connect your iPhone to your Mac over USB and open KoiSide.
2. Go to **Device** or **Sideload Help → Refresh and recover expired apps**.
3. Re-install or recover the app using the same Apple Account and developer team. KoiSide verifies the bundle identifier and updates the existing installation in place, preserving container documents and user settings.
4. Once restored, open the app on your phone and resume your regular refresh schedule.

## Build from source

Install **Go 1.27.4 or later**, as specified in [go.mod](go.mod).

```sh
git clone https://github.com/wayjam/koiside.git
cd koiside

# Run the desktop app
go run ./cmd/koiside

# Build the Apple Silicon or Intel app bundle
go tool mygo build -platform darwin/arm64 -skip-dmg
# or for Intel Mac:
# go tool mygo build -platform darwin/amd64 -skip-dmg

# Open the built application
open build/darwin-arm64/KoiSide.app
```

Omit `-skip-dmg` to also produce a disk image.

### CLI and MCP

The bundled executable is available at `/Applications/KoiSide.app/Contents/MacOS/KoiSide`. From a source checkout, run the following commands.

```sh
# Inspect an IPA
go run ./cmd/koiside ipa inspect /path/to/app.ipa --json

# Query a connected iPhone
go run ./cmd/koiside device status --json

# Start the MCP stdio server
go run ./cmd/koiside mcp
```

### HTTP profile renewal

On macOS, run `koiside-server -records /path/to/installed_records.json` as the user who signed in to KoiSide. Send a `POST` request to `/api/v1/devices/{udid}/apps/{bundle}/renew` with the server token in the `Authorization: Bearer` header. Use the installed bundle ID from the record. The iPhone must be visible to usbmuxd over USB or Wi-Fi.

### Sync an Apple developer session to KoiSide Server

Configure TLS with a certificate trusted by the desktop Mac. Set `KOISIDE_SERVER_TOKEN` to a private API token and `KOISIDE_SERVER_SESSION_KEY` to a persistent 32-byte key encoded as 64 hex characters. Generate each secret independently with `openssl rand -hex 32`. Keep the encryption key separate from the session file.

```sh
koiside-server -addr 127.0.0.1:8443 \
  -tls-cert /path/to/cert.pem -tls-key /path/to/key.pem \
  -session-vault /path/to/developer-session.enc \
  -records /path/to/installed_records.json
```

Create the vault's parent directory before starting the server. Use a LAN address in `-addr` when the desktop runs on another host, and match the desktop URL to the certificate. In KoiSide, open **Settings → KoiSide Server**, enter the HTTPS URL and token, then select **Connect**. Once signed in to the Apple developer account, select **Sync developer session**. The server checks the session against Apple before saving it. It can then use the encrypted copy for profile renewal with the matching install record and a reachable device.

Sync transfers the active developer session and its Anisette state. Apple passwords, App Store sessions, signing keys, device pairing files, and installation records stay on the desktop. Sync again after signing back in if Apple invalidates the session. To remove the server's copy, stop the server and delete the configured vault file.

KoiSide stores Apple account sessions, developer keys, and pairing material in macOS Keychain; it does not fall back to plaintext files. The MCP server uses local stdio and does not open a network listener. A configured MCP client can still invoke KoiSide tools with the current user's access, including reading device/account details, installing apps, deleting files in supported app containers, and placing pairing credentials. Only connect trusted clients, review requested actions, and do not export or share pairing files.

## Development

```sh
go tool revive -config revive.toml ./...
go vet ./...
go vet -tags e2e ./...
go test -count=1 ./...
```

The macOS Keychain round-trip test uses a temporary keychain and deletes it during cleanup.

## Acknowledgments

- [mygo](https://github.com/egoist/mygo) provides the native GPU-rendered Go UI framework.
- [SideStore](https://sidestore.io/) provides on-device sideloading and refresh workflows.
- [LiveContainer](https://github.com/LiveContainer/LiveContainer) provides an on-device app container runtime.
- [Phosphor Icons](https://phosphoricons.com/) provides the interface icons.

## License

KoiSide is licensed under the [MIT License](LICENSE). Attribution and license information for the included Phosphor icon assets is in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md). Go dependencies are declared in `go.mod` and are not vendored.
