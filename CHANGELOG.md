# Changelog

All notable changes to this project are documented here.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [1.5.0] - 2026-12-29

### Added

- Unread messages can be read without opening the chat, so that no read receipt
  goes out.
- A chat with a number that is not saved as a contact, from the tray menu or with
  `Ctrl+Shift+O`.
- A second account, with a window, a tray icon and a sign-in of its own.
- A green dot for contacts that are online.
- Releases carry a proof that they were built from this repository, by its release
  workflow, and the licenses of the libraries inside.

### Changed

- The first window fits the screen and follows its scale.
- A build no longer holds the name of the folder it was made in, so a release can be
  built again and compared.

### Fixed

- The window appears when it has something to show. It was empty at first, and
  starting in the tray showed it as well.
- A computer without WebView2 gets a message that says where to get it. The app
  ended without a word.
- The window stays maximized when it comes back from the tray or is called again.
- The place of the window is kept when Windows shuts down.
- Links in embedded pages, such as the player of a video, open in the browser.
  They opened nowhere, and neither did a link with a stray percent sign.
- Links in an open document work. A click on one put an error in the place of the
  document, or WhatsApp Web when it led to another place in the document.
- An open document scrolls with the keyboard at once, and `Esc` closes it also after
  a click in it. While it is open, `Tab` no longer reaches the page behind.
- The menu of a picture shows in the list of unread messages too. It opened behind.

### Security

- Only WhatsApp Web gets the camera, the microphone, the clipboard and
  notifications without a question. Any page in the window had them.
- A script can no longer lead the window to another site.
- `WebView2Loader.dll` is taken from `System32` only. A file of that name next to
  the program or in the current folder ran inside the app.
- mammoth.js 1.13.1, which reads Word documents, with current versions of the
  libraries it builds on. A crafted document could freeze the page or tamper with
  its scripts.
- Go 1.26.12. The releases since 1.26.4 fix flaws in parts that the app uses.
- Links are escaped before Windows opens them, so that none can add an argument to
  the command that starts the browser.

## [1.4.0] - 2026-12-02

### Added

- A click on a notification opens the chat it is about.
- The unread count on the taskbar button, and a red dot on the tray icon.
- Links to other sites open in the default browser.
- The window opens where it was left.
- The app can start with Windows, hidden in the tray.
- Stickers with sound, made from a video or a sound file.
- A security policy.

### Changed

- Notifications come from the tray icon. No PowerShell is started for them any more.
- Do not disturb holds back only the sounds that WhatsApp Web makes by itself. A
  voice note or a video plays.
- A new icon.

### Fixed

- Stickers that said "Couldn't play sticker sound" play again.

## [1.3.0] - 2026-09-21

### Added

- A right click on a picture offers to copy it.
- A document that is open can be saved.

### Fixed

- Spreadsheets open. They ended in an error.

### Security

- A document is shown in a frame in which nothing can run. A crafted Word document
  could run a script in the page of WhatsApp Web.

## [1.2.0] - 2026-09-09

### Added

- Spreadsheets and Word documents open in the window.
- Dragging a message to the right, or swiping over it with two fingers, replies to
  it.
- The app makes no sound while Windows is set to do not disturb.

### Changed

- Minimizing leaves the button on the taskbar.

## [1.1.1] - 2026-09-08

### Fixed

- The icon of a notification is a part of the program. It was read from a file next
  to it.

## [1.1.0] - 2026-09-08

The first version of this fork.

### Added

- Closing the window hides it in the tray, and the app goes on running.
- WebView2 is asked to use less memory while the window is hidden.
- Each release has a checksum.

### Removed

- A library that nothing used. Building the app takes no C compiler any more.

## [1.0.1] - 2026-09-03

### Added

- Voice and video calls, with the camera and the microphone.

## [1.0.0] - 2026-09-03

The first version, by [Adytm404](https://github.com/Adytm404/whatsapp-web.view).

[Unreleased]: https://github.com/kevinpradith/whatsapp-webview/compare/v1.5.0...HEAD
[1.5.0]: https://github.com/kevinpradith/whatsapp-webview/compare/v1.4.0...v1.5.0
[1.4.0]: https://github.com/kevinpradith/whatsapp-webview/compare/v1.3.0...v1.4.0
[1.3.0]: https://github.com/kevinpradith/whatsapp-webview/compare/v1.2.0...v1.3.0
[1.2.0]: https://github.com/kevinpradith/whatsapp-webview/compare/v1.1.1...v1.2.0
[1.1.1]: https://github.com/kevinpradith/whatsapp-webview/compare/v1.1.0...v1.1.1
[1.1.0]: https://github.com/kevinpradith/whatsapp-webview/compare/v1.0.1...v1.1.0
[1.0.1]: https://github.com/kevinpradith/whatsapp-webview/compare/v1.0.0...v1.0.1
[1.0.0]: https://github.com/Adytm404/whatsapp-web.view/releases/tag/v1.0.0
