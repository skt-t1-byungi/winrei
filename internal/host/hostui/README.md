# Windows Host presentation

The settings window and notification area panel use MyGo Native UI.
Left-click the tray icon for a status summary and choose Open settings.
Escape or a click outside dismisses the panel. Right-click for the native
menu with pause, resume and quit. Ctrl+Q quits the main app. Closing
installed settings hides the window. Closing setup cancels it before approval.
The external installer opens [machine setup](../../../packaging/windows/README.md#machine-setup-for-the-first-trial)
without a tray. Use `--preview` for the separate per-user settings preview.

The backend owns all changes. A tool found on disk indicates presence only.
An RDP configuration flag does not prove a working connection. Keep display
names separate from the stable, nonsecret device IDs used for revocation.

## Registered Macs

List registered Macs first, the newest at the top. The row that connects a new
one comes below them, without a device icon, and is hidden while paused. Show
the owner's name for a Mac, then the name it sent, then the generated one. Keep
the generated name visible under any other name, because two Macs can send the
same name. The date next to it tells two entries of one Mac apart, so no long
name may cut it. It has seconds only if two entries would otherwise read the
same. The full key fingerprint is under Details.

Use the section spacing, text sizes and lines of the Mac app. Each row has at
most one bordered button. Put a note about the page's main action under the
page title, not below a list it does not describe.

## Pairing with one code

Entering the code on the Mac is the only confirmation. The conditions are in
[Grant without a click](../../../docs/wire-v1.md#grant-without-a-click). For
this window they mean:

- The code page shows the digits and everything they allow, without scrolling at
  500 × 420, in every language and with a failure line above the footer. The
  address and the count of unseen Macs come below and may need scrolling.
- `hideCode` ends the code when the window is hidden, minimized or closed, or on
  another virtual desktop. An action that is still running may have opened one,
  so it is checked again when that action ends, after each new state and once a
  second. A window behind others keeps its code. Quit ends the code first and
  stays if a Mac was faster.
- After Cancel, read the state again. It shows no code and no new Mac, or the
  Mac that was faster. Never add a message that the pairing was cancelled.
- A notice comes before everything else on the page. It brings the window up
  once and stays until the owner chooses OK or Disconnect. Opening another code
  doesn't remove it. The tray icon shows in every state that one is waiting,
  but never a name. The first Quit with a hidden window shows it instead.
- The headline of a notice is the owner's name for the Mac or else the generated
  one, which the Mac showed to its user before the code. The name that the Mac
  sent comes below, last on its own line, so that it can't pose as our text.
- Say Connecting until the first sign-in and Connected only after it. If the
  time runs out, say that this access was never used. Don't ask to pair again,
  because the Mac may still work with its earlier key.
- Disconnect acts on the exact grant of its own notice. Ignore clicks on it, on
  OK and on Connect a new Mac for half a second after the page has moved, the
  window has come up or another press on the page. Such a click was meant for
  something else. Pause never waits for a list that has changed.
- Next to Disconnect and Revoke, say what they can't stop. With administrator
  rights that includes a hostile Mac.

## Languages and layout

The language selector uses native names. An empty preference follows Windows
at launch. English is the fallback. To add a translation, register one
complete `Text` in [the Host catalog](../locale/catalog_windows.go). The
menu, supported tags and installer validation use that same list. Check
the typeface, long labels, keyboard navigation and the narrow layout before
shipping another locale. Run `go test -mod=readonly ./internal/host/locale`
to check for missing strings and duplicate tags.

Compare the [native evidence](../../../packaging/windows/verification.md#before-the-first-pair)
with the [Mac examples](https://github.com/skt-t1-byungi/winrei/issues/5#issuecomment-7913987963).
Keep the title divider full width. Reserve the outer inset for scrolling
and keep the per-device confirmation attached to the selected row.

## Isolated view checks

Build from the repository root on Windows.

```powershell
go test -mod=readonly -count=1 ./internal/host/hostui
go -C tools/mygo tool mygo vet ../../internal/host/hostui
$out = New-Item -ItemType Directory -Path (Join-Path $env:TEMP ([guid]::NewGuid().ToString("N")))
go build -mod=readonly -tags e2e -o "$out/preview.exe" ./internal/host/hostui/preview
go build -mod=readonly -o "$out/qa.exe" github.com/egoist/mygo/plugins/automation/cmd/mygo-automation
$env:MYGO_AUTOMATION = "$out/ui.sock"
$env:MYGO_AUTOMATION_SESSION = "host-qa"
& "$out/preview.exe" setup en
```

The QA window uses synthetic state and a separate single-instance lock.
Choose `setup`, `repair`, `settings`, `paused`, `long`, `error`, `pair`,
`pair-admin`, `notice` or `notices` with `en`, `ko` or `system`. Pairing previews
use disposable policy data and a sample code that no Mac can use. In the
packaged app only the [machine setup](../../../packaging/windows/README.md#machine-setup-for-the-first-trial)
offers these controls. An initial read error has no saved language and uses
the system default.
To open the status panel in an isolated QA session, set
`$env:MYGO_TRAY_PREVIEW = '1'` before launching the `settings` or `paused`
scene. Reset the variable after the run. This hook only builds with `e2e`.
Use the pinned `automation` guide to inspect this window from another
shell. Give the helper the same session and socket. The release executable
does not import the fixture or automation plugin. Verify tray interaction
and real installation separately.

## Artwork

Shared artwork, colors and shapes are in `internal/design`. See the
[design boards and attribution](../../../docs/design/README.md#artwork-and-attribution).
