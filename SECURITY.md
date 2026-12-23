# Security Policy

## Supported versions

Only the latest release is supported. Older builds do not receive fixes.

## Reporting a vulnerability

Report privately through
[GitHub Security Advisories](https://github.com/kevinpradith/whatsapp-webview/security/advisories/new).
Please do not open a public issue for anything exploitable.

Expect an acknowledgement within seven days, and a fix or an explanation of why
it is not one within thirty.

## Scope

This is a desktop wrapper around `https://web.whatsapp.com` in Microsoft Edge
WebView2. Issues in WhatsApp Web itself, in WebView2, or in Windows belong to
their vendors. In scope are the wrapper's own code: the tray, notifications,
badge, links, injected scripts under `web/`, the patches under
`vendor/github.com/jchv/go-webview2`, and the release workflow that builds
`WhatsApp.exe`.

Every release has a SHA-256 file next to the executable, and releases after v1.4.0
also carry a proof of where they were built.
[Check the download](README.md#check-the-download) before you run it.
