# Windows Host presentation

One window shows this PC, its state and the connected Macs. A left click on the
tray icon opens it, or hides it if it is in front. A right click opens the
native menu with pause, resume and quit. Ctrl+Q quits too. Closing the window
hides it. The external installer opens
[machine setup](../../../packaging/windows/README.md#machine-setup).
Use `--preview` for the separate per-user settings preview.

The language follows Windows. English is the fallback. To add one, register a
complete `Text` in [the Host catalog](../locale/catalog_windows.go).

## Start and return

The window opens only when somebody asks for it. At sign-in, and after Windows
has closed it, only the tray icon appears.

A locked PC, a session change, a service restart and a UAC prompt end the
channel of the window. The launcher, the installed program that a person or the
sign-in entry started, then opens it again as soon as the desktop is back. See
`service.Keep` for the reason why no other process may do it. The launcher ends
with Quit, when another start takes over, and when the program was updated or
removed.

`--tray` between the mode and the pipe asks the helper to start hidden. It comes
from the launcher only. The service neither sends nor sees it.

## State

`status` gives the word and the tray icon, for the window, the menu and the
tooltip alike. A pause with Macs hides every network problem, because the
listeners are closed then. Without a Mac, a pause is only how an installation
starts: there is nothing to resume, and Connect a Mac ends it.

- A problem names what is wrong and the step that helps, above everything else.
  Nothing asks for a retry that already runs on its own.
- Keep a failed action's message until the next action. A failed pause says that
  Macs can still use this PC.
- The strong button is the next step. Only one exists at a time.
- Connect a Mac is the last row of the list, as Connect a PC is in the Mac app. It
  becomes the strong button without a Mac or after a code that nobody used.
- Show who a Mac is by the owner's name for it, then the name it sent, and always
  the generated name beside it, uncut. Two Macs can send the same name. The date
  tells two entries of one Mac apart. It has a time only if it must.
- A row keeps its height while it asks or is edited. The place that was clicked
  becomes Cancel.

## One code

Entering the code on the Mac is the only confirmation. The conditions are in
[Grant without a click](../../../docs/wire-v1.md#grant-without-a-click). For
this window they mean:

- The code page shows the digits and everything they allow, without scrolling at
  500 × 420, in every language, with both warnings and with a failure line above
  the footer. In a small window the address comes below and may need scrolling.
- `hideCode` ends the code when the window is hidden, minimized or closed, or on
  another virtual desktop. An action that is still running may have opened one,
  so it is checked again when that action ends, after each new state and once a
  second. A window behind others keeps its code. Quit ends the code first and
  stays if a Mac was faster.
- After Cancel, read the state again. It shows no code and no new Mac, or the
  Mac that was faster. Never add a message that the code was cancelled.
- A notice comes before the list. It brings the window up once and stays until
  the owner chooses Close or Disconnect. Opening another code doesn't remove it.
  The tray icon shows in every state that one is waiting, but never a name. The
  first Quit with a hidden window shows it instead.
- Say connecting until the first sign-in and connected only after it. If the
  time runs out, say that the access was removed.
- Disconnect acts on the exact grant of its own notice or row. Ignore clicks for
  half a second after the page has moved, the window has come up or another press
  on the page. Such a click was meant for something else. Pause never waits for
  a list that has changed.
- The question of a row says what Disconnect can't stop: programs that already
  run or, with administrator rights, a hostile Mac. A notice says the latter too.

## Isolated view checks

Build from the repository root on Windows.

```powershell
go test -mod=readonly -count=1 ./internal/host/hostui ./internal/host/locale
go -C tools/mygo tool mygo vet ../../internal/host/hostui
$out = New-Item -ItemType Directory -Path (Join-Path $env:TEMP ([guid]::NewGuid().ToString("N")))
go build -mod=readonly -tags e2e -o "$out/preview.exe" ./internal/host/hostui/preview
go build -mod=readonly -o "$out/qa.exe" github.com/egoist/mygo/plugins/automation/cmd/mygo-automation
$env:MYGO_AUTOMATION = "$out/ui.sock"
$env:MYGO_AUTOMATION_SESSION = "host-qa"
& "$out/preview.exe" settings en
```

The QA window uses synthetic state, a disposable policy, sample codes that no
Mac can use and a separate single-instance lock. Give a scene and a language:
`en`, `ko`, `ja`, `zh-Hans`, `zh-Hant` or `system`. `scenes` in
[the preview](preview/main_windows.go) lists all of them, one for each state
that the window can open in. In `fail` every action fails and in `busy` it takes
ten seconds. Check all five languages at 624 × 640 and 500 × 420.

Set `WINREI_TEST_WINDOW=1` for the test that opens real windows and starts the
program again, with and without `--tray`. Use the pinned `automation` guide to
press buttons from another shell with the same session and socket. The release
executable does not import the fixture or the plugin. The tray icon, a lock and
the real installation need a check by hand.

## Artwork

Shared artwork, colors and shapes are in `internal/design`. See the
[design baseline and attribution](../../../docs/design/README.md#artwork-and-attribution).
