# WhatsApp Web View

A lightweight Windows desktop client for [WhatsApp Web](https://web.whatsapp.com), written in Go on top of the Microsoft Edge WebView2 runtime. No Electron, no bundled browser: the executable is under 5 MB and reuses the WebView2 runtime that ships with Windows.

Forked from [Adytm404/whatsapp-web.view](https://github.com/Adytm404/whatsapp-web.view) and extended with a system tray, an unread badge, an idle memory mode, swipe to reply, an in-app document viewer, and a build that needs no C toolchain.

## Features

- Native WebView2 window rather than a bundled Chromium.
- System tray: closing the window hides it to the tray, the app keeps running and keeps receiving messages. Minimizing behaves normally and keeps the taskbar button.
- Windows notifications for incoming messages, raised through the tray icon, so no helper process starts per message. Clicking one opens the chat it is about. Silent while Windows is in do not disturb.
- Unread count: a number on the taskbar button and a red dot on the tray icon, with the count in the tray tooltip.
- Links to other sites open in the default browser instead of a bare popup window, also those in the player of another site. WhatsApp links such as group invites stay in the app.
- Start with Windows, optional, from the tray menu: the app starts hidden in the tray at sign in.
- The window comes back at the size, position and maximized state it was left in.
- Stickers with sound: an attach menu entry turns a video into an animated sticker that plays its sound, in one step, or puts an audio clip on the next sticker sent in that chat. WhatsApp Web plays these stickers but offers no way to make them.
- Peek at unread messages: right click a chat for Intip tanpa centang biru, which shows its unread messages, photos, videos and voice notes included, without opening the chat. No read receipt goes out, in groups too, and the chat stays unread on every device. View once messages are left to the phone.
- Chat with a number that is not saved as a contact: `Ctrl+Shift+O`, or Chat ke nomor in the tray menu. A number starting with 0 is read as Indonesian.
- A second account: Buka akun kedua in the tray menu starts a separate copy with its own session, window, tray icon and start with Windows entry.
- Online contacts get a green dot on their picture in the chat list.
- Swipe to reply: drag a message to the right, or swipe two fingers across it on a touchpad, to open the reply composer.
- Right click an image for a copy entry: WhatsApp Web swallows the right click, so the WebView2 menu never reaches a photo. Its own menu stays one click away.
- Documents open in the app: spreadsheets and Word files render in an overlay instead of downloading, with a download button in the overlay for the times the file is wanted on disk. Rendering is local, the file is never uploaded, and the rendered document is confined to a sandboxed frame.
- Camera and microphone for WhatsApp voice and video calls, without a question. That goes for WhatsApp Web alone: another page in the window would have to ask, as in a browser.
- Persistent session: cookies, LocalStorage, IndexedDB, and service worker data live in a dedicated profile, so the QR code is scanned once.
- Dark title bar and window frame matching the WhatsApp Web header.
- Lowered WebView2 memory usage target while the window is hidden.
- Single instance per account: launching the executable again restores the running window instead of starting a second copy.
- Per-monitor DPI awareness, also for the size of the first window.

## Requirements

- Windows 10 version 1809 or newer, 64-bit.
- The Microsoft Edge WebView2 runtime. Windows 11 and most Windows 10 machines have it. Where it is missing or damaged, the app says so and where to get it.
- A phone with WhatsApp, to pair the session once.

## Install

Download `WhatsApp.exe` from the [latest release](https://github.com/kevinpradith/whatsapp-webview/releases/latest) and run it. Nothing is installed and nothing is written outside the profile directory described below.

Every release also ships `WhatsApp.exe.sha256`, so the download can be verified:

```powershell
(Get-FileHash WhatsApp.exe -Algorithm SHA256).Hash.ToLower()
Get-Content WhatsApp.exe.sha256
```

Releases after v1.4.0 are also signed. With the [GitHub CLI](https://cli.github.com) this shows that a file was built from this repository by its release workflow, and from which commit:

```powershell
gh attestation verify WhatsApp.exe --repo kevinpradith/whatsapp-webview
```

## Usage

Run `WhatsApp.exe`, scan the QR code, and allow camera and microphone access when Windows asks. From then on:

| Action | Result |
| --- | --- |
| Close the window | Hides to the tray, the app keeps running |
| Minimize the window | Stays on the taskbar, memory target drops |
| Left click the tray icon | Restores the window |
| Right click the tray icon | Menu with open, chat to a number, start with Windows, the other account, and quit |
| Click a message notification | Restores the window on that chat |
| Click a link to another site | Opens it in the default browser |
| Run the executable again | Restores the running instance |
| Drag a message right, or two-finger swipe it | Replies to that message |
| Click an `.xlsx`, `.xls`, `.csv` or `.docx` attachment | Opens it in an overlay, `Esc` closes it |
| Right click an image | Copy it to the clipboard, or fall through to the WhatsApp menu |
| Attach, then Sticker bersuara, then a video | Sends it as an animated sticker with its sound, cut to 10 seconds |
| Attach, then Sticker bersuara, then an audio file | The next sticker sent in that chat carries the sound, up to 30 seconds; Batal on the notice drops it |
| Right click a chat, then Intip tanpa centang biru | Shows its unread messages without opening it; no read receipt is sent |
| `Ctrl+Shift+O`, or Chat ke nomor in the tray menu | Opens a chat with a phone number, saved as a contact or not |
| Tray menu, Buka akun kedua | Starts a second account in its own window, signed in with its own QR code |
| Turn on Windows do not disturb | Incoming messages arrive without a sound |

Quitting is only available from the tray menu, which is what keeps notifications arriving after the window is closed.

Each account keeps its data in a folder of its own: the main account in `%APPDATA%\WhatsAppDesktopLight\UserData`, an account started with `--profile=<name>` in `%APPDATA%\WhatsAppDesktopLight\Profiles\<name>\UserData`. Buka akun kedua starts the profile `2`.

## Build from source

Only Go is needed. The dependencies are vendored and none of them use cgo, so no C compiler and no `go mod download` step are required.

On Windows:

```powershell
go build -trimpath -ldflags="-H windowsgui -s -w" -o WhatsApp.exe .
```

Cross-compiling from Linux or WSL:

```bash
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
  go build -trimpath -ldflags="-H windowsgui -s -w" -o WhatsApp.exe .
```

`-H windowsgui` suppresses the console window, `-s -w` strips the symbol table and DWARF data. `-trimpath` leaves out the folder it was built in, so the same commit and the same Go version give the same file anywhere, and a release can be built again and compared. The icon and the application manifest are compiled in through the committed `rsrc.syso`, so regenerate that file only when `icon.ico`, `icon-unread.ico`, `app.manifest`, or `resource.rc` change, with `x86_64-w64-mingw32-windres -O coff -i resource.rc -o rsrc.syso`. Both icons are produced by `scripts/gen_icon.py` from `icon.png`.

The result is a single self-contained executable: it needs no files beside it and writes only to its own profile directory.

## Session data

The WebView2 profile is stored at:

```text
%APPDATA%\WhatsAppDesktopLight\UserData
```

Deleting that folder signs the session out and requires a new QR scan. Closing the app never clears it. The window position is kept beside it in `%APPDATA%\WhatsAppDesktopLight\window.bin`.

Start with Windows writes one value, `WhatsAppDesktopLight`, under `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`, pointing at the executable with `--tray`. Unticking it in the tray menu removes the value.

## Repository layout

| Path | Purpose |
| --- | --- |
| `main.go` | Window creation, dark frame, session profile, page bridges, external links |
| `tray.go` | Tray icon and menu, window procedure subclass, WebView2 memory usage target |
| `notify.go` | Notifications through the tray icon, and their click |
| `badge.go` | Unread count on the taskbar button and the tray icon |
| `window.go` | Window placement memory and start with Windows |
| `profile.go` | The second account: its name, and what is kept apart by it |
| `assets.go` | Embeds the injected script and the two document libraries |
| `main_test.go`, `profile_test.go` | Tests and fuzz targets for what a page or a command line passes in, run on Windows with `go test ./...` |
| `start_test.go` | Starts the program, watches which windows appear and clicks links, when `WHATSAPP_EXE` names a build |
| `page_test.go`, `web/injected_test.js` | Run the page script in Edge, on a page that stands in for WhatsApp Web |
| `web/injected.js` | Page script: notifications, unread count, swipe to reply, document overlay |
| `web/vendor/` | Third-party browser libraries, unmodified, listed below |
| `web/package.json`, `web/package-lock.json` | Which packages the files in `web/vendor/` come from |
| `icon.ico` | Application icon, embedded as a Windows resource |
| `icon-unread.ico` | Tray icon shown while chats are unread |
| `app.manifest` | DPI awareness and common controls manifest |
| `resource.rc`, `rsrc.syso` | Icon, manifest and version resources compiled into the executable |
| `icon.png` | Source artwork for the icon |
| `scripts/gen_icon.py` | Regenerates both multi-size icons from `icon.png` (needs Pillow) |
| `scripts/check_document_library.js` | Checks that the document libraries still publish their entry point on `window`, and opens documents made to harm the page |
| `vendor/` | Vendored dependencies, including five local patches described below |

## Local vendor patches

Five files under `vendor/github.com/jchv/go-webview2` differ from upstream:

- `pkg/edge/ICoreWebView2_19.go` is new. Upstream wraps the WebView2 runtime only up to `ICoreWebView2_3`, and this binds `MemoryUsageTargetLevel`, the documented way to make WebView2 drop caches without pausing script timers the way `TrySuspend` does. The vtable slot order is taken from `WebView2.h` in the `Microsoft.Web.WebView2` package and is guarded by a compile-time assertion on the vtable size.
- `pkg/edge/links.go` is new. It asks the host about every address a page wants to go to, which upstream does not, and which a script in the page cannot do for the frames of other sites. The answer is `externalAddress` in `main.go`.
- `webview.go` exposes the embedded Chromium instance so the host can reach that interface, and can create the window hidden. The latter is a part of [jchv/go-webview2#85](https://github.com/jchv/go-webview2/pull/85) by Erik Bugge, which upstream has not merged: the window used to be empty until WebView2 was ready, and starting in the tray showed it as well.
- `pkg/edge/chromium.go` asks the host which page may have the camera, the microphone and the like, and which one may call the host at all; the answers are `permission` and `isWhatsAppWeb` in `main.go`. Upstream serves every page alike, and passes a value where the runtime needs a pointer to write down what a page asks for, so not even that works. The file also reports a runtime that does not start, where upstream crashes. That is [jchv/go-webview2#87](https://github.com/jchv/go-webview2/pull/87) by Peter Plamondon, which upstream has not merged.
- `webviewloader/module.go` looks for an installed `WebView2Loader.dll` in `System32` only. Upstream also looks next to the program and in the current folder, so a file of that name in the downloads folder would run inside the app. Without an installed one the copy inside the program is used, as before.

Running `go mod vendor` undoes all five, and the build notices all but the last. CI compares `vendor/` with what `go.sum` pins and fails when anything but these five files differs. Restore them from Git if that happens.

## Injected page script

`web/injected.js` is evaluated by the host on every document, before the page scripts run, and stops at once in all but WhatsApp Web itself. Host evaluated scripts are not subject to the Content Security Policy of WhatsApp Web, which is what makes it possible to load a document library at all.

Notifications are handled here too. The page script replaces `window.Notification` and hands each one to the host, which shows it as a tray balloon; Windows 10 and 11 render that as an ordinary notification under the name in the executable's `FileDescription`. A click on it reaches the window procedure as `NIN_BALLOONUSERCLICK`, and the host fires `click` on the latest notification object, which is where WhatsApp Web opens the chat. Earlier releases went through `go-toast`, which wrote a PowerShell script to the temp folder and started PowerShell for every message.

The unread count comes from the document title, which WhatsApp Web prefixes with `(n)`. The taskbar number is drawn at run time and set through `ITaskbarList3::SetOverlayIcon`; the tray switches to `icon-unread.ico`, because a window closed to the tray has no taskbar button.

Do not disturb is handled here as well. Windows silences its own notifications, but WhatsApp Web rings through an audio element of its own that the system never sees, so the script drops the page's own alert sounds, the ones it loads from an `http` or `https` address, while the active do not disturb profile is anything other than `Unrestricted`. Media from a chat, which plays from a `blob:` address, always plays: a voice note, a video, a sticker's sound. A call ringtone is one of the alert sounds, so it is silent under do not disturb too.

WhatsApp Web has a race in its media cache: a sticker's decrypted sound is handed to a worker, which takes the buffer, before the cache write has copied it, so Cache Storage keeps an empty entry and every later play fails with "Couldn't play sticker sound". The script refuses empty writes to that cache and treats an empty entry already there as missing, so the sound is downloaded again.

Stickers with sound are sent by WhatsApp's own code, reached through its module loader, because making them is switched off on the server for WhatsApp Web. Audio is decoded by the browser and encoded to Ogg Opus with WebCodecs and a small Ogg writer in the script. A video becomes an animated WebP: frames at 12 per second, fitted inside 512 by 512 pixels, each written by the canvas WebP encoder and joined into one animation, with quality and then frame rate lowered until the file fits WhatsApp's 500 KB sticker limit.

Peeking relies on when read receipts are sent: WhatsApp Web sends them when its conversation view opens a chat, not when a message arrives. The peek panel reads the unread messages from WhatsApp's own message store and decrypts their media through its download manager, so the chat is never opened; voice notes play in a plain audio element, which sends no played receipt. The menu entry is added by catching the page's assignment of its module define function and wrapping the chat menu module as it is defined. The wrapper keeps the factory's declared parameter count, because the loader decides from that count which extra modules to pass in.

Chat to a number uses the lookup WhatsApp Web runs for unknown numbers in its own search, which asks the server whether the number has WhatsApp before the chat is created.

The online dots subscribe to the presence of the one-to-one chats visible in the list, as WhatsApp Web does for a chat when it is opened, and renew that every five minutes. A contact who hides their online status never gets a dot.

A received document is untrusted input, so both renderers write their output into an `iframe` carrying an empty `sandbox` attribute rather than into the page. Script in a crafted document therefore cannot run in the web.whatsapp.com origin, and no HTML sanitiser has to be kept correct for that to hold.

Both document libraries are UMD bundles, and WhatsApp Web defines `module`, `exports`, and `define` on the page. Left alone, a bundle finds those and registers itself with the page module loader instead of the window, which for SheetJS means `window.XLSX` exists but is empty. `documentLibrary` in `assets.go` therefore evaluates each bundle inside a wrapper that hides those three names, and publishes `window.XLSX` by hand, since the wrapper makes the library's own `var` a local. `scripts/check_document_library.js` reproduces that page shape in a sandbox and fails if either entry point stops reaching the window. It also opens two Word documents that were made to harm the page. CI runs it on every change:

```
node scripts/check_document_library.js
```

Apart from stickers with sound, the script only reads and drives the WhatsApp Web DOM, since WhatsApp Web exposes no API. A redesign upstream can therefore break any feature, and an update to WhatsApp's internal modules can break stickers with sound. Every entry point fails silently or with a notice and leaves the normal behaviour in place, so a broken selector costs a gesture, not a message.

## Third-party libraries

Both are vendored under `web/vendor/`, unmodified, and evaluated only when the first document is opened:

| Library | Version | License | Used for |
| --- | --- | --- | --- |
| [SheetJS](https://sheetjs.com) `xlsx` | 0.20.3 | Apache-2.0 | `.xlsx`, `.xlsm`, `.xltx`, `.xls`, `.csv` |
| [mammoth.js](https://github.com/mwilliamson/mammoth.js) | 1.13.1 | BSD-2-Clause | `.docx` |

`web/package.json` names the packages they come from, which is where GitHub looks when a flaw becomes known. Nothing is installed from it to build or run the app. CI installs the packages and fails when a file in `web/vendor/` is not the one its author published. To take a new version, change `web/package.json` and copy the file:

```bash
cd web
npm install --ignore-scripts
cp node_modules/mammoth/mammoth.browser.min.js node_modules/xlsx/dist/xlsx.full.min.js vendor/
```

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
