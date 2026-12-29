## What this changes

<!-- One or two sentences. -->

## Why

<!-- What was wrong or missing before. -->

## How it was verified

<!-- What you did in the app and what happened. Say if an account was signed in. -->

- [ ] `go vet .` and staticcheck report nothing, and `go test .` passes on Windows, with `WHATSAPP_EXE` set
- [ ] A fix has a test that fails without it
- [ ] Changes to `web/injected.js` were tried with an account signed in
- [ ] `CHANGELOG.md` says what changes for people who use the app
