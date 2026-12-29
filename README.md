# WhatsApp Web View

[![CI](https://github.com/kevinpradith/whatsapp-webview/actions/workflows/ci.yml/badge.svg)](https://github.com/kevinpradith/whatsapp-webview/actions/workflows/ci.yml)

A lightweight WhatsApp Web desktop client for Windows, made with Go and Edge
WebView2. There is no Electron in it: one file under 5 MB shows
[WhatsApp Web](https://web.whatsapp.com) in the browser engine that Windows
already has, and adds a tray icon, a second account and more.

> [!IMPORTANT]
> This is not made or endorsed by WhatsApp or Meta. WhatsApp's
> [terms](https://www.whatsapp.com/legal/terms-of-service) forbid altering its
> services and allow it to suspend an account that does.

## What it does

The window:

- Closing it hides it in the tray, and messages go on arriving. It comes back
  where you left it.
- New messages raise a Windows notification. A click on it opens the chat of the
  newest one.
- The taskbar button shows how much is unread, and the tray icon gets a red dot.
- Links to other sites open in your default browser.
- If you like, it starts with Windows, hidden in the tray.

Messages:

- Read what is unread without opening the chat, so that no read receipt goes out.
- Write to a number that is not in your contacts.
- Drag a message to the right, or swipe over it with two fingers on a touchpad, to
  reply to it.
- Send stickers with sound, made from a video or a sound file.
- See who is online by a green dot in the list of chats.

Files:

- Spreadsheets and Word documents open in the window. They are read on your
  computer, and nothing they carry can run.
- A right click on a picture offers to copy it.

A second account gets a window, a tray icon and a sign-in of its own.

The second account, reading without a receipt, writing to a number and the green dot
are newer than v1.4.0 and come with the next release. Until then,
[build the app yourself](CONTRIBUTING.md#getting-set-up) to have them.

## Install

You need 64-bit Windows 10 (version 1809 or newer) or Windows 11, and WhatsApp on
your phone. Microsoft Edge WebView2, which shows the page, comes with Windows 11,
and most computers with Windows 10 have it. If yours does not,
[get it from Microsoft](https://developer.microsoft.com/en-us/microsoft-edge/webview2/).

1. Download `WhatsApp.exe` from the
   [latest release](https://github.com/kevinpradith/whatsapp-webview/releases/latest)
   into a folder where it can stay. There is no installer.
2. Start it. Windows may warn you first, because
   [few people download this file](https://learn.microsoft.com/en-us/windows/security/operating-system-security/virus-and-threat-protection/microsoft-defender-smartscreen/).
   [Check it](#check-the-download) to be sure that it is the right one.
3. Link it with your phone, as on WhatsApp Web.

### Check the download

Put `WhatsApp.exe.sha256` from the same release next to the file and open
PowerShell in that folder. Both lines have to print the same checksum:

```powershell
(Get-FileHash WhatsApp.exe -Algorithm SHA256).Hash.ToLower()
Get-Content WhatsApp.exe.sha256
```

Releases after v1.4.0 also carry a proof that they were built from this repository,
by its release workflow. To check it you need the
[GitHub CLI](https://cli.github.com) and a GitHub account:

```powershell
gh attestation verify WhatsApp.exe --repo kevinpradith/whatsapp-webview
```

### Update

The app does not look for new versions. Quit it from the tray menu and put the new
`WhatsApp.exe` in the place of the old one. You stay signed in.

### Remove

Sign out of WhatsApp Web, untick **Jalankan saat Windows mulai** in the tray menu
and quit. Do the same in the second account if you have one. Then delete
`WhatsApp.exe` and the folder `%APPDATA%\WhatsAppDesktopLight`.

## Use it

The menus that the app adds are in Indonesian. WhatsApp Web itself keeps your
language.

| To | Do this |
| --- | --- |
| show the window again | click the tray icon, or start the app a second time |
| open the tray menu | right-click the tray icon |
| quit | **Keluar** in the tray menu |
| start with Windows | **Jalankan saat Windows mulai** in the tray menu |
| switch to the other account | **Buka akun kedua** or **Buka akun utama** in the tray menu |
| write to a number | `Ctrl+Shift+O`, or **Chat ke nomor...** in the tray menu |
| read without a receipt | right-click the chat in the list, then **Intip tanpa centang biru** |
| copy a picture | right-click it, then **Salin gambar** |
| get WhatsApp's own menu there | right-click the picture, then **Menu WhatsApp** |
| save a document that is open | **Unduh** above it; `Esc` closes it |
| send a sticker with sound | attach, **Sticker bersuara**, then pick a video or a sound |

- A number that starts with 0 counts as an Indonesian one. For any other country,
  start with its code.
- A video becomes a sticker at once, cut to 10 seconds. A sound, cut to 30 seconds,
  goes with the next sticker you send in that chat, unless you press **Batal**.
- Photos, videos and voice notes can be looked at without a receipt too. What may
  be seen only once has to be opened on the phone.
- While Windows is set to do not disturb, messages and calls make no sound.

## Good to know

- All of this builds on how WhatsApp Web works today. After a change there, a part
  of it may stop working until this app follows.
- Swiping and stickers with sound look for WhatsApp's own buttons, and know them in
  English and Indonesian only.
- Do not disturb was tried on Windows 11 only.
- With an account signed in, it takes
  [a little over 1 GB of memory](docs/internals.md#memory), most of it for the page
  of WhatsApp Web.

## Privacy

- The app has no server of its own and talks to WhatsApp only, through WhatsApp Web.
  For the green dots it asks who is online, about each person you can see in the
  list of chats.
- WhatsApp Web may use the camera, the microphone and the clipboard without asking
  you, so that calls and pasting work. Any other page has to ask.
  [Windows has a switch](https://support.microsoft.com/en-us/windows/privacy/manage-app-permissions-for-a-camera-in-windows)
  that takes the camera from all desktop apps at once.
- Your sign-in and everything else WhatsApp Web keeps on the computer is in
  `%APPDATA%\WhatsAppDesktopLight`. Starting with Windows adds one entry to the
  registry, which is gone when you untick it.
- Documents are read by the app itself, not by a viewer on the internet.
- WebView2 is a part of Microsoft Edge and sends
  [diagnostic data](https://learn.microsoft.com/en-us/microsoft-edge/webview2/concepts/data-privacy)
  of its own. It includes Microsoft Defender SmartScreen, which collects your
  information and sends it to Microsoft, as disclosed in the
  [Microsoft Privacy Statement](https://aka.ms/privacy) and under
  [SmartScreen in User data and privacy in Microsoft Edge](https://learn.microsoft.com/en-us/legal/microsoft-edge/privacy#smartscreen).

## Help and contributing

[Kevin Praditiansyah](https://kevinpradith.cv/#contact) looks after this project
and is the one to write to about questions and bugs. If others could abuse what you
have found, follow [SECURITY.md](SECURITY.md) instead.

Changes are welcome as pull requests. [CONTRIBUTING.md](CONTRIBUTING.md) says how to
build and test the app, [docs/internals.md](docs/internals.md) how it works, and
[CHANGELOG.md](CHANGELOG.md) what has changed.

It began as a fork of
[Adytm404/whatsapp-web.view](https://github.com/Adytm404/whatsapp-web.view).

## License

None has been declared, neither here nor in the original, so
[all rights stay with the authors](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/customizing-your-repository/licensing-a-repository).
The libraries in `vendor/` and `web/vendor/` have licenses of their own, which are
there next to them. `THIRD_PARTY_NOTICES.txt` in a release has them all.
