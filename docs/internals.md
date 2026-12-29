# How it works

The program is a window of Edge WebView2 with WhatsApp Web in it, a tray icon, and
a script that runs in the page. This says how the parts work and why they are built
this way. Which file holds what is in
[CONTRIBUTING.md](../CONTRIBUTING.md#finding-your-way).

## The page script

The program hands `web/injected.js` to WebView2, which runs it in every document
before the scripts of the page. The Content Security Policy of WhatsApp Web does not
apply to what comes from the program, which is how a document library gets in later.

"Every document" includes the frames of other sites, such as a video player, and the
page on which a network asks for a sign-in. The script therefore stops at once in
everything but WhatsApp Web itself, and the program answers calls from
`https://web.whatsapp.com` and no others. Another page in the window gets what it
would get in a browser.

These are the calls the program answers:

| Call | What it does |
| --- | --- |
| `waNotify(title, body)` | shows a notification |
| `waNotificationsAllowed()` | says whether Windows wants to be left alone |
| `waSetUnread(count)` | shows how much is unread |
| `waLoadLibrary(name)` | loads a document library into the page |

WhatsApp Web offers nothing to build on, so the script reads its page and uses its
buttons. Stickers with sound, reading without a receipt, writing to a number and the
online dots also call modules inside WhatsApp Web. Both can change at any time. A
part that no longer finds what it needs does nothing or says so, and WhatsApp Web
goes on as before: a changed button costs a gesture, not a message.

## Links

WebView2 tells the program about every address that is to replace the page or to
open in a window of its own. Web addresses outside `whatsapp.com`, `whatsapp.net`
and `wa.me` go to the default browser. Group invites and the like stay in the app.

- The program decides and not the page script, because what a frame of another site
  calls does not reach the program. Links in such a frame used to open nowhere.
- Only `http` and `https` go outside. A page decides what a link says, and none may
  open a local file or start another program. Windows puts the address on the
  command line of the browser, so everything that
  [an address may not hold](https://www.rfc-editor.org/rfc/rfc3986#section-2) is
  escaped first.
- While the window shows something else than WhatsApp, links stay in it. That is how
  somebody signs in to a network.
- A window that nobody clicked for does not open, as in a browser.
- A link that would replace the page is asked for twice: WebView2 has sent its
  request before the program can say no.
- A window that a page opens empty and leads somewhere later is a bare window of
  WebView2.
- WebView2 hands mail links to the mail program by itself.

## Camera, microphone and clipboard

WhatsApp Web gets them, and notifications, without a question. It needs them for
calls and for pasting. When another page asks, WebView2 puts the question to the
person or says no by itself.

## Notifications

The script puts a class of its own in the place of `window.Notification` and hands
each notification to the program, which shows it through the tray icon. Windows
displays that as an ordinary notification, under the name in the `FileDescription`
of the executable. No other process is started for it.

A click brings the window back and fires `click` on the notification in the page,
where WhatsApp Web opens the chat. The program is not told which notification was
clicked, so it is always the newest one.

## Unread count

WhatsApp Web puts it in front of the title of the page, as in `(3) WhatsApp`. The
number on the taskbar button is drawn when it changes. A window in the tray has no
such button, which is why the tray icon gets a red dot as well.

## Do not disturb

Windows holds back its own notifications then, but WhatsApp Web rings through an
audio element that Windows knows nothing about. The script asks every ten seconds
and leaves out the sounds that the page starts by itself: those from an `http` or
`https` address, without a click. The ringtone of a call is one of them. Whatever
comes from a chat has a `blob:` address and always plays.

The state is read from the registry, from the entry whose name ends in
`windows.data.donotdisturb.quiethourssettings`, because on Windows 11
`SHQueryUserNotificationState` goes on answering that notifications are welcome. If
the entry is not there or cannot be read, they count as welcome, so none is lost.

## Sounds that could not be played

WhatsApp Web keeps the files it has decrypted in a cache. It hands the sound of a
sticker to a worker before that copy is made. The cache then holds an empty file,
and the sticker says "Couldn't play sticker sound" from then on. The script keeps
empty files out of that cache and treats one that is there as missing, so the sound
is downloaded again.

## Pictures

The app runs without the menu that WebView2 has for a right click, so the script
brings one for pictures: copy it or, in a message, open the menu of WhatsApp Web.
The clipboard takes PNG, so any other picture is converted.

## Documents

WhatsApp Web downloads a document by clicking a link that it has just made. The
script catches that for `.xlsx`, `.xlsm`, `.xltx`, `.xls`, `.csv` and `.docx` and
shows the document in the window instead. Two libraries read them, on the computer.
Each is loaded with the first document that needs it:

| Library | Version | License | Reads |
| --- | --- | --- | --- |
| [SheetJS](https://sheetjs.com) | 0.20.3 | Apache-2.0 | spreadsheets |
| [mammoth.js](https://github.com/mwilliamson/mammoth.js) | 1.13.1 | BSD-2-Clause | Word documents |

A document comes from somebody else, so nothing in it may run. What the libraries
make of it goes into a frame whose `sandbox` attribute lets a link open a window and
nothing else. That does not depend on a list of things to remove from the document.

- A web or mail address opens a new window, which the program treats like any other
  link. In the frame the policy of WhatsApp Web refuses it, and the error would take
  the place of the document.
- A link to a place in the document, as in a table of contents, gets `about:srcdoc`
  in front. The frame has the base address of WhatsApp Web, which would load there
  instead.
- Any other link, for example to a file, loses its address.
- What is pressed in the frame stays there. `Esc` reaches the program all the same,
  which tells the page to close the document.

`web/build.mjs` makes the two files in `web/vendor/`. SheetJS is the file that its
author publishes. The one of mammoth.js holds old versions of the libraries it
builds on, above all of its XML parser: one crafted document of 121 KB froze the
window for 25 seconds. So mammoth.js is put together here, with the versions in
`web/package-lock.json`, where GitHub sees them and warns of new flaws.

SheetJS looks for a module loader before it puts itself into the window, and
WhatsApp Web has one. It would leave an empty `window.XLSX` behind, so
`documentLibrary` in `assets.go` hides the loader from it.
`scripts/check_document_library.js` checks that both libraries can be found in the
window and leave nothing else there, and opens Word documents that were made to harm
the page.

## Stickers with sound

WhatsApp Web plays them, but in December 2026 it had no way to make one: that is
switched off on the server. The script calls the code that WhatsApp Web has for it.

- A sound becomes mono Ogg Opus, encoded by WebCodecs, 30 seconds at most. It is
  kept for the chat that is open and goes with the next sticker sent there.
- A video becomes an animated WebP of 512 by 512 pixels with 12 frames a second, 10
  seconds at most. The browser encodes single pictures only, so the script joins
  them. The quality goes down first and then the number of frames, until the file
  is below WhatsApp's limit of 500 KB.

## Reading without a receipt

WhatsApp Web sends the receipt when it opens a chat, not when a message arrives. The
script takes the messages from the store in the page and shows them in a panel of
its own. The chat is never opened and stays unread on every device. A voice note
plays in a plain audio element, so nobody is told that it was played. What may be
seen only once is not shown.

WhatsApp Web makes the menu of a chat together with the list of chats, so the entry
has to be there before that: the script adds it at the moment the module of the menu
is defined. The function that it puts in the place of the original one declares as
many parameters, because the loader looks at their number to decide what to pass in.

## Writing to a number

The script uses the look-up that WhatsApp Web has for unknown numbers. It asks the
server whether the number has WhatsApp, and only then makes the chat.

## Online dots

WhatsApp Web learns who is online for the chats it asks about, which it does when one
is opened. The script asks in the same way about every chat with one person that is
visible in the list, and again every five minutes. Somebody who hides this never gets
a dot.

## The window

- It is made hidden and shown once it is dark, has its place and a page. Starting in
  the tray shows nothing at all.
- The first time it opens in the middle of the screen, 1100 by 750 pixels at a scale
  of 100 %, and never larger than the space beside the taskbar. After that it opens
  where it was, which is written to `window.bin` when it goes to the tray, when the
  app is quit and when Windows shuts down.
- Closing hides it. Minimizing leaves the button on the taskbar.
- There is one copy for each account. A second start asks the running one to show
  its window and ends.
- The title bar is dark. On Windows 11 it has the color of WhatsApp Web's dark
  theme.

## Accounts

`--profile=<name>` starts the app with a session of its own. The name may have up to
32 letters, digits, dashes and underscores. The second account in the tray menu is
the profile `2`. Each has its own data folder, window, tray icon and entry for
starting with Windows, and they run side by side.

| What | Where |
| --- | --- |
| first account | `%APPDATA%\WhatsAppDesktopLight\UserData` |
| another profile | `%APPDATA%\WhatsAppDesktopLight\Profiles\<name>\UserData` |
| place of the window | `window.bin` next to `UserData` |
| start with Windows | `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` |

## Memory

With an account signed in the app took 1,255 MB in September 2026, the mean of four
samples. Between 620 and 970 MB of that belonged to the page of WhatsApp Web itself,
which took as much in the official client.

Command line switches for Chromium were tried and taken out again. With them it was
1,227 MB, and the samples of one kind differed by more than that. While the window
is in the tray or minimized, the program sets
[`MemoryUsageTargetLevel`](https://learn.microsoft.com/en-us/microsoft-edge/webview2/reference/win32/icorewebview2_19)
to low, which lets the page go on. `TrySuspend` would stop its timers, and with them
the messages.

This measures it. The working set that the Task Manager shows says less, because
Windows cuts it at will:

```powershell
$ids = (Get-CimInstance Win32_Process | Where-Object {
  $_.Name -eq 'WhatsApp.exe' -or
  ($_.Name -eq 'msedgewebview2.exe' -and $_.CommandLine -like '*WhatsAppDesktopLight*') }).ProcessId
Get-Process -Id $ids | Measure-Object PrivateMemorySize64 -Sum
```

## The patched library

Five files under `vendor/github.com/jchv/go-webview2` are not the ones its author
published:

| File | What is different |
| --- | --- |
| `pkg/edge/ICoreWebView2_19.go` | New. Asks WebView2 to use less memory. |
| `pkg/edge/links.go` | New. Asks the program about every address a page wants to open. |
| `pkg/edge/chromium.go` | Asks the program what a page may have and whether it may call. Says so when WebView2 does not start. |
| `webview.go` | Makes the window hidden, and gives the program access to WebView2. |
| `webviewloader/module.go` | Looks for `WebView2Loader.dll` in `System32` only. |

- `ICoreWebView2_19.go` takes the order of the functions from `WebView2.h` in
  Microsoft's `Microsoft.Web.WebView2` package. The build fails when their number is
  not right.
- `chromium.go` also corrects how the original reads what a page asks for, which
  never worked. That it says when WebView2 does not start, where the original
  crashes, is [#87](https://github.com/jchv/go-webview2/pull/87) by Peter Plamondon.
- The hidden window is a part of
  [#85](https://github.com/jchv/go-webview2/pull/85) by Erik Bugge. The author of the
  library has taken neither so far.
- The original also looks for `WebView2Loader.dll` next to the program and in the
  current folder. Any file of that name among the downloads would run inside the app.
  Where Windows has none, the copy inside the program is used, as in the original.

`webviewloader/sdk/LICENSE.txt` is the license of `WebView2Loader.dll`. The library
comes with it, but `go mod vendor` leaves it out.

CI compares `vendor/` with what `go.sum` says and fails when any other file differs.
[CONTRIBUTING.md](../CONTRIBUTING.md#new-versions-of-libraries) says how to keep the
patches.
