# WhatsApp Web View

A lightweight Windows desktop client for [WhatsApp Web](https://web.whatsapp.com), written in Go on top of the Microsoft Edge WebView2 runtime. No Electron, no bundled browser: the executable is about 6 MB and reuses the WebView2 runtime that ships with Windows.

Forked from [Adytm404/whatsapp-web.view](https://github.com/Adytm404/whatsapp-web.view) and extended with a system tray, an idle memory mode, swipe to reply, an in-app document viewer, and a build that needs no C toolchain.

## Features

- Native WebView2 window rather than a bundled Chromium.
- System tray: closing the window hides it to the tray, the app keeps running and keeps receiving messages. Minimizing behaves normally and keeps the taskbar button.
- Windows toast notifications for incoming messages, silent while Windows is in do not disturb.
- Swipe to reply: drag a message to the right, or swipe two fingers across it on a touchpad, to open the reply composer.
- Right click an image for a copy entry: WhatsApp Web swallows the right click, so the WebView2 menu never reaches a photo. Its own menu stays one click away.
- Documents open in the app: spreadsheets and Word files render in an overlay instead of downloading, with a download button in the overlay for the times the file is wanted on disk. Rendering is local, the file is never uploaded, and the rendered document is confined to a sandboxed frame.
- Camera and microphone permission for WhatsApp voice and video calls.
- Persistent session: cookies, LocalStorage, IndexedDB, and service worker data live in a dedicated profile, so the QR code is scanned once.
- Dark title bar and window frame matching the WhatsApp Web header.
- Lowered WebView2 memory usage target while the window is hidden.
- Single instance: launching the executable again restores the running window instead of starting a second copy.
- Per-monitor DPI awareness.

## Requirements

- Windows 10 version 1809 or newer, 64-bit.
- The Microsoft Edge WebView2 runtime, preinstalled on Windows 11 and installed on demand on Windows 10.
- A phone with WhatsApp, to pair the session once.

## Install

Download `WhatsApp.exe` from the [latest release](https://github.com/kevinpradith/whatsapp-web.view/releases/latest) and run it. Nothing is installed and nothing is written outside the profile directory described below.

Every release also ships `WhatsApp.exe.sha256`, so the download can be verified:

```powershell
(Get-FileHash WhatsApp.exe -Algorithm SHA256).Hash.ToLower()
Get-Content WhatsApp.exe.sha256
```

## Usage

Run `WhatsApp.exe`, scan the QR code, and allow camera and microphone access when Windows asks. From then on:

| Action | Result |
| --- | --- |
| Close the window | Hides to the tray, the app keeps running |
| Minimize the window | Stays on the taskbar, memory target drops |
| Left click the tray icon | Restores the window |
| Right click the tray icon | Menu with open and quit |
| Run the executable again | Restores the running instance |
| Drag a message right, or two-finger swipe it | Replies to that message |
| Click an `.xlsx`, `.xls`, `.csv` or `.docx` attachment | Opens it in an overlay, `Esc` closes it |
| Right click an image | Copy it to the clipboard, or fall through to the WhatsApp menu |
| Turn on Windows do not disturb | Incoming messages arrive without a sound |

Quitting is only available from the tray menu, which is what keeps notifications arriving after the window is closed.

## Build from source

Only Go is needed. The dependencies are vendored and none of them use cgo, so no C compiler and no `go mod download` step are required.

On Windows:

```powershell
go build -ldflags="-H windowsgui -s -w" -o WhatsApp.exe .
```

Cross-compiling from Linux or WSL:

```bash
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
  go build -ldflags="-H windowsgui -s -w" -o WhatsApp.exe .
```

`-H windowsgui` suppresses the console window, `-s -w` strips the symbol table and DWARF data. The icon and the application manifest are compiled in through the committed `rsrc.syso`, so regenerate that file only when `icon.ico`, `app.manifest`, or `resource.rc` change. The icon itself is produced by `scripts/gen_icon.py` from `icon.png`.

The result is a single self-contained executable: it needs no files beside it and writes only to its own profile directory.

## Session data

The WebView2 profile is stored at:

```text
%APPDATA%\WhatsAppDesktopLight\UserData
```

Deleting that folder signs the session out and requires a new QR scan. Closing the app never clears it.

## Repository layout

| Path | Purpose |
| --- | --- |
| `main.go` | Window creation, dark frame, session profile, notification bridge |
| `tray.go` | Tray icon, window procedure subclass, WebView2 memory usage target |
| `assets.go` | Embeds the injected script and the two document libraries |
| `web/injected.js` | Page script: swipe to reply and the document overlay |
| `web/vendor/` | Third-party browser libraries, unmodified, listed below |
| `icon.ico` | Application icon, embedded twice: as a Windows resource and through `go:embed` for toasts |
| `app.manifest` | DPI awareness and common controls manifest |
| `resource.rc`, `rsrc.syso` | Icon and manifest resources compiled into the executable |
| `icon.png` | 1024x1024 source artwork for the icon |
| `scripts/gen_icon.py` | Regenerates the multi-size `icon.ico` from `icon.png` (needs Pillow) |
| `scripts/check_document_library.js` | Checks that the document libraries still publish their entry point on `window` |
| `vendor/` | Vendored dependencies, including two local patches described below |

## Local vendor patches

Two files under `vendor/github.com/jchv/go-webview2` are patched in place, because the upstream package wraps the WebView2 runtime only up to `ICoreWebView2_3`:

- `pkg/edge/ICoreWebView2_19.go` binds `MemoryUsageTargetLevel`, the documented way to make WebView2 drop caches without pausing script timers the way `TrySuspend` does. The vtable slot order is taken from `WebView2.h` in the `Microsoft.Web.WebView2` package and is guarded by a compile-time assertion on the vtable size.
- `webview.go` exposes the embedded Chromium instance so the host can reach that interface.

Running `go mod vendor` deletes both. Restore them from Git if that happens.

## Injected page script

`web/injected.js` is evaluated by the host on every document, before the page scripts run. Host evaluated scripts are not subject to the Content Security Policy of WhatsApp Web, which is what makes it possible to load a document library at all.

Do not disturb is handled here as well. Windows silences its own toasts, but WhatsApp Web rings through an audio element of its own that the system never sees, so the script drops any sound the page starts on its own while the active do not disturb profile is anything other than `Unrestricted`. Sound the user starts, a voice note for instance, always plays. A call ringtone counts as page started, so it is silent under do not disturb too.

A received document is untrusted input, so both renderers write their output into an `iframe` carrying an empty `sandbox` attribute rather than into the page. Script in a crafted document therefore cannot run in the web.whatsapp.com origin, and no HTML sanitiser has to be kept correct for that to hold.

Both document libraries are UMD bundles, and WhatsApp Web defines `module`, `exports`, and `define` on the page. Left alone, a bundle finds those and registers itself with the page module loader instead of the window, which for SheetJS means `window.XLSX` exists but is empty. `documentLibrary` in `assets.go` therefore evaluates each bundle inside a wrapper that hides those three names, and publishes `window.XLSX` by hand, since the wrapper makes the library's own `var` a local. `scripts/check_document_library.js` reproduces that page shape in a sandbox and fails if either entry point stops reaching the window:

```
node scripts/check_document_library.js
```

The script only reads and drives the WhatsApp Web DOM, since WhatsApp Web exposes no API. A redesign upstream can therefore break either feature. Every entry point fails silently and leaves the normal behaviour in place, so a broken selector costs a gesture, not a message.

## Third-party libraries

Both are vendored under `web/vendor/`, unmodified, and evaluated only when the first document is opened:

| Library | Version | License | Used for |
| --- | --- | --- | --- |
| [SheetJS](https://sheetjs.com) `xlsx` | 0.20.3 | Apache-2.0 | `.xlsx`, `.xlsm`, `.xltx`, `.xls`, `.csv` |
| [mammoth.js](https://github.com/mwilliamson/mammoth.js) | 1.8.0 | BSD-2-Clause | `.docx` |

## Memory

WebView2 shares the runtime that Windows already loads, so the resident cost is far below an Electron client, but it is not free: expect roughly 900 MB of committed memory with a signed-in session. That figure is dominated by the JavaScript heap of web.whatsapp.com itself and is not something the host process can reduce. Chromium command line switches, `TrySuspend`, and the low memory usage target were all measured against it and none of them moved it.

Measure committed memory (`PrivateMemorySize64`) rather than the working set, which Windows trims unpredictably:

```powershell
$ids = (Get-CimInstance Win32_Process | Where-Object {
  $_.Name -eq 'WhatsApp.exe' -or
  ($_.Name -eq 'msedgewebview2.exe' -and $_.CommandLine -like '*WhatsAppDesktopLight*') }).ProcessId
Get-Process -Id $ids | Measure-Object PrivateMemorySize64 -Sum
```

## Privacy

The app loads web.whatsapp.com directly and adds no server of its own. Messages and authentication state are handled by WhatsApp Web and stored locally in the profile directory above. Documents are decoded in the window itself, not through an online viewer, so nothing is sent anywhere else. This project is not affiliated with WhatsApp or Meta.

## License

No license has been declared, neither here nor upstream, so the usual default applies: all rights reserved by the respective authors.
