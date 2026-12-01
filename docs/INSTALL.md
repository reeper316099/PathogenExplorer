# Installing PathogenExplorer

Download the file for your system from the GitHub **Releases** page. Each release also has a
`SHA256SUMS` file you can use to check that your download wasn't corrupted.

| System | File | Notes |
|---|---|---|
| macOS 13 Ventura+ (Apple Silicon and Intel) | `PathogenExplorer-vX.Y.Z-macos-universal.dmg` | Open it and drag `pathogenexplorer.app` onto the Applications shortcut, then eject the disk image |
| macOS (alternative) | `…-macos-universal.zip` | Same app, zipped. Unzip it and move the app to Applications |
| Windows 10/11 (64-bit) | `…-windows-amd64-setup.exe` | Installs for your user only, so no admin prompt. Adds Start menu entries and an uninstaller |
| Windows (no install) | `…-windows-amd64-portable.exe` | Run it directly |
| Ubuntu 24.04+, Debian 13+ | `…-linux-amd64.deb` | `sudo apt install ./PathogenExplorer-…-linux-amd64.deb` |
| Fedora / RHEL-family | `…-linux-x86_64.rpm` | `sudo dnf install ./PathogenExplorer-…-linux-x86_64.rpm` |
| Other Linux | `…-linux-x86_64.tar.gz` | Unpack it and run `./pathogenexplorer`. Install GTK 4 and WebKitGTK 6.0 first (see the included README.txt) |

To check a download (macOS/Linux):

```bash
shasum -a 256 -c SHA256SUMS --ignore-missing
```

## The apps are not signed, and what you'll see

Code signing certificates cost money: about $99 a year from Apple, and more for a Windows
certificate. This is a free student project, so the macOS and Windows builds are **unsigned**. Your
operating system will warn you the first time. The warning means "the publisher isn't verified," not
"this file is harmful." If you'd rather not trust a binary, build from source instead (see the main
README).

### macOS: "Apple could not verify 'pathogenexplorer' is free of malware…"

The app is only *ad-hoc* signed (no Apple Developer ID, no notarization), so Gatekeeper blocks the
first open.

1. After copying the app to Applications, double-click it there. When the warning appears, click
   **Done** (not "Move to Trash").
2. Open **System Settings → Privacy & Security** and scroll down to Security. You'll see
   "pathogenexplorer was blocked…". Click **Open Anyway** and confirm with your password or Touch ID.
3. After that, it opens normally.

On macOS 15 and later, Control-click → Open no longer skips this warning. Use the steps above
instead.

**Terminal alternative**, if you're comfortable with it. This removes the "downloaded from the
internet" flag from this one app:

```bash
xattr -dr com.apple.quarantine /Applications/pathogenexplorer.app
```

### Windows: "Windows protected your PC" (SmartScreen, "Unknown publisher")

1. Your browser may say the file "isn't commonly downloaded". Choose **Keep**. In Edge: **…** →
   **Keep** → **Show more** → **Keep anyway**.
2. When you run it, SmartScreen shows **Windows protected your PC**. Click **More info**, then
   **Run anyway**. The publisher will show as "Unknown publisher".

The app uses Microsoft **WebView2**, which ships with Windows 11 and current Windows 10. If it's
missing, the installer runs Microsoft's WebView2 bootstrapper, which needs an internet connection.

### Linux

- Linux has no signing gate.
- **.tar.gz:** uses your system's GTK 4 and WebKitGTK 6.0, so install those first. The commands
  for Ubuntu/Debian, Fedora and Arch are in its `README.txt`.
- **No AppImage** (from v0.1.1). Building one downloaded unpinned tools during every release.
- **.deb and .rpm:** these pull in GTK 4 and WebKitGTK 6.0 (`libgtk-4-1`, `libwebkitgtk-6.0-4`).
  That's why they need Ubuntu 24.04+ or Debian 13+. Older distributions don't ship WebKitGTK 6.0.

## Where the app keeps its files

- **Cache:** your OS user cache folder, under `PathogenExplorer`. It's capped at 200 MB, and the
  Settings button "Clear cache" empties it.
- **Settings, favorites and recent organisms:** your OS user config folder, under `PathogenExplorer`.

Uninstalling the app doesn't delete these folders. Delete them by hand if you want them gone.

## What was tested where

| Platform | Built | App launched | UI checked |
|---|---|---|---|
| macOS 27, Apple Silicon (the author's machine) | yes, locally | yes | yes (Playwright on the same UI + real launch) |
| macOS Intel | in CI (universal binary) | **UNTESTED LOCALLY, verified only by CI** | no |
| Windows 10/11 | in CI | **UNTESTED LOCALLY, verified only by CI** | no |
| Linux (Ubuntu 24.04) | in CI | **UNTESTED LOCALLY, verified only by CI** | no |

The interface runs in each OS's own web engine: WebKit on macOS, WebView2 (Chromium) on Windows,
and WebKitGTK on Linux. Fonts, scrollbars and print layout can therefore look a little different
from the screenshots, which come from macOS and headless Chromium.
