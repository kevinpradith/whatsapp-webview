# Contributing

Thanks for taking the time. The app is small on purpose: prefer what Windows and
WebView2 can already do over a new library, and a few lines over a new file.

## Getting set up

You need [Go](https://go.dev/dl/). It fetches the exact version that `go.mod` asks
for by itself, and everything else is in the repository. No C compiler is involved.

On Windows:

```powershell
git clone https://github.com/kevinpradith/whatsapp-webview.git
cd whatsapp-webview
go build -trimpath -ldflags="-H windowsgui -s -w" -o WhatsApp.exe .
```

On Linux and in WSL the last line is:

```bash
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
  go build -trimpath -ldflags="-H windowsgui -s -w" -o WhatsApp.exe .
```

`-H windowsgui` keeps a console window away. `-s -w` leaves out what only a debugger
needs, and `-trimpath` the name of the folder you build in.

Give your build a session of its own, so that it runs beside the app you use and
leaves its data alone:

```powershell
.\WhatsApp.exe --profile=dev
```

## Finding your way

| Path | What is in it |
| --- | --- |
| `main.go` | the window, links, permissions, do not disturb, what the page may call |
| `tray.go` | the tray icon, its menu, less memory while hidden |
| `notify.go`, `badge.go` | notifications, the unread count |
| `window.go` | the place of the window, starting with Windows |
| `profile.go` | the second account |
| `assets.go` | what is built into the program |
| `web/injected.js` | the script that runs in WhatsApp Web |
| `web/vendor/` | the two document libraries, unchanged |
| `vendor/` | the Go libraries, [five files of them patched](docs/internals.md#the-patched-library) |
| `scripts/` | draws the icons, checks the document libraries |
| `rsrc.syso` | icons, manifest and version, made from `resource.rc` |

[docs/internals.md](docs/internals.md) says how each part works and why it is built
that way. Read the part you want to change first: much of it is there because the
obvious way did not work.

## Before you open a pull request

```powershell
go fmt .
go vet .
go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 .
node scripts/check_document_library.js
$env:WHATSAPP_EXE = "$PWD\WhatsApp.exe"
go test .
```

With `WHATSAPP_EXE` set, the tests start your build. They open and close windows,
move the mouse, click, press keys, and open pages in your default browser, so leave
the computer alone for about a minute. Without it, only the tests run that need no
window. The page script is tested in Edge, on a page that stands in for WhatsApp Web.

On Linux only the first four lines work, the second one as `GOOS=windows go vet .`.
[Staticcheck](https://staticcheck.dev) has to read the code for Windows there as well:
its step in [ci.yml](.github/workflows/ci.yml) shows how.
CI runs everything on every pull request.

- A fix comes with a test that fails without it.
- If you change `web/injected.js`, try it with an account signed in as well. The
  stand-in cannot show whether WhatsApp Web still has what the script looks for.
- If a page or a command line decides what a function gets, there is a fuzz test to
  extend. This runs one:

  ```powershell
  go test -run '^$' -fuzz '^FuzzExternalAddress$' -fuzztime 20s .
  ```

- `main` only takes pull requests, and their checks have to pass.

## New versions of libraries

### Go

`go mod vendor` puts the original files back and with them undoes the patches, of
which the build does not notice every one. Get them back from Git afterwards:

```bash
go get golang.org/x/sys@latest
go mod tidy
go mod vendor
git checkout -- vendor/github.com/jchv/go-webview2
```

For a new version of `go-webview2` itself, carry the
[five patches](docs/internals.md#the-patched-library) over by hand. CI compares
`vendor/` with what `go.sum` says and names every other file that differs.

### Document libraries

Change the version in `web/package.json` and build the files. `npm update` in place
of `npm install` also takes new versions of what the libraries build on:

```bash
cd web
npm install --ignore-scripts
npm run build
```

CI fails when `web/vendor/` is not what these versions make.

## Icons and version

`python3 scripts/gen_icon.py` draws both icons from `icon.png` and needs
[Pillow](https://pypi.org/project/pillow/). The icons, `app.manifest` and
`resource.rc` get into the program through `rsrc.syso`. Make that again when one of
them has changed, with the `windres` of MinGW-w64:

```bash
x86_64-w64-mingw32-windres -O coff -i resource.rc -o rsrc.syso
```

## Building a release again

A release after v1.4.0 can be built again, byte for byte. Clone the repository with
all its tags, because Go writes the version into the file, check out the tag and
build as above. This shows the commit and the Go version of a file:

```powershell
go version -m WhatsApp.exe
```

## Releasing

1. Raise the version in `resource.rc`, in all four places, and make `rsrc.syso`
   again. Give the unreleased part of [CHANGELOG.md](CHANGELOG.md) its number and
   date.
2. Once that is on `main`, start the workflow *Release* by hand. It does everything
   but publish.
3. Push a tag such as `v1.5.0`. The workflow builds, signs and publishes. A release
   cannot be changed after that.

## Style

- `gofmt` for Go. The page script has no build step, so follow what is there.
- What people see is in Indonesian. Code, comments and documents are in English.
- Comments say why a line exists, not what it does.
- Commit messages follow [Conventional Commits](https://www.conventionalcommits.org/).
  The body says in full sentences what was wrong before.

## Reporting things

Questions and bugs go to [Kevin Praditiansyah](https://kevinpradith.cv/#contact).
For anything security related, read [SECURITY.md](SECURITY.md) first.
