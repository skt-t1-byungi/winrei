# Windows Host presentation

The settings window and notification area menu use MyGo Native UI. Open
settings with a left click. Right-click for pause, resume or quit. Ctrl+Q quits the Host. Closing
installed settings hides the window. Closing setup cancels it before approval.
Installation is per user, and Mac access remains unavailable in this preview.

The backend owns all changes. A tool found on disk indicates presence only.
An RDP configuration flag does not prove a working connection. Keep display
names separate from the stable, nonsecret device IDs used for revocation.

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
Choose `setup`, `settings`, `paused`, `long` or `error` with `en` or `ko`.
Use the pinned `automation` guide to inspect this window from another
shell. Give the helper the same session and socket. The release executable
does not import the fixture or automation plugin. Verify tray interaction
and real installation separately.

## Artwork

Icons, wordmark and state glyphs follow the [design boards](../../../docs/design/README.md).
The copies here use the [Mac artwork and font subset](../../macui/README.md#artwork-and-attribution)
from the same repository. WinRei Display embeds a renamed subset of Noto
Serif KR under the [SIL Open Font License](assets/OFL.txt).
