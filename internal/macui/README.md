# Mac presentation

The app and menu flyout share the same model. Only the device store can
report approval, readiness or remote removal. Job views use local CLI
receipts. Open a conflict to compare versions, save a PC copy outside the
project or select managed files for replacement. Applying the confirmed list
does not rerun a command. Real comparisons require an authenticated Host. Older
receipts without a project root and conflict list are read-only.

For UI QA, build the separate automation entry point on macOS.

```sh
dir=$(mktemp -d)
go build -tags e2e -o "$dir/preview" ./cmd/winrei-app
MYGO_AUTOMATION="$dir/ui.sock" "$dir/preview" ready ko
```

Use `local` or `menu-local` to inspect the current build with pairing
unavailable. The other fixtures show the onboarding flow and paired states
with synthetic data. Choose `setup`, `repair`, `pick`, `code`, `ready`, `settings`,
`jobs`, `conflict`, `binary`, `menu`, `menu-empty`, `menu-many` or `menu-warning`
and `ko` or `en`.
The conflict fixtures simulate saving and applying in memory. The menu
fixture renders the flyout view in a standalone window for deterministic
captures. Check the actual tray separately. Production builds exclude both
the fixtures and the automation plugin.

## Artwork and attribution

SVGs and the wordmark come from [the boards](../../docs/design/assets).
The menu icons are PNGs rendered from the matching SVGs with
`rsvg-convert -w 48 -h 48` and displayed at 16 points.

WinRei Display is a renamed 900-weight subset of
[Noto Serif KR](https://github.com/google/fonts/tree/main/ofl/notoserifkr)
by Google and Adobe, under the [SIL Open Font License](assets/OFL.txt).
Source file `NotoSerifKR[wght].ttf` has SHA-256
`11f8d5de6f1b79195efba3828aaa2ec95c1178f5ae976fb23c8d53250a9938f3`.
The subset retains printable ASCII, punctuation and the characters used by
the views. MyGo falls back to system fonts for other device-name characters.
