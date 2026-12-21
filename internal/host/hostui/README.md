# Windows Host presentation

The settings window and notification area menu use MyGo Native UI. Open
settings with a left click. Right-click for pause, resume or quit. Ctrl+Q quits the Host. Closing
installed settings hides the window. Closing setup cancels it before approval.
Installation is per user, and Mac access remains unavailable in this preview.

The backend owns all changes. A tool found on disk indicates presence only.
An RDP configuration flag does not prove a working connection. Keep display
names separate from the stable, nonsecret device IDs used for revocation.

## Languages and layout

The language selector uses native names. An empty preference follows Windows
at launch. English is the fallback. To add a translation, register one
complete `Text` in [the Host catalog](../locale/catalog_windows.go). The
menu, supported tags and installer validation use that same list. Check
the typeface, long labels, keyboard navigation and the narrow layout before
shipping another locale. Run `go test -mod=readonly ./internal/host/locale`
to check for missing strings and duplicate tags.

Compare the [current Windows captures](../../../packaging/windows/ux.md)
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
`approval` or `long-approval` with `en`, `ko` or `system`. Pairing previews
use disposable policy data, a sample code and a synthetic exchange. The
packaged backend has no enrollment exchange and cannot offer these controls. An initial read error has no saved language and uses the system
default.
Use the pinned `automation` guide to inspect this window from another
shell. Give the helper the same session and socket. The release executable
does not import the fixture or automation plugin. Verify tray interaction
and real installation separately.

## Artwork

Icons, wordmark and state glyphs follow the [design boards](../../../docs/design/README.md).
The copies here use the [Mac artwork and font subset](../../macui/README.md#artwork-and-attribution)
from the same repository. WinRei Display embeds a renamed subset of Noto
Serif KR under the [SIL Open Font License](assets/OFL.txt).
