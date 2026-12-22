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

Use `local` or `menu-local` to inspect a build without pairing. The other
fixtures show the onboarding flow and paired states with synthetic data. Choose `setup`, `repair`, `pick`, `code`, `ready`, `settings`,
`jobs`, `conflict`, `binary`, `menu`, `menu-empty`, `menu-many` or `menu-warning`
and `ko` or `en`.
The conflict fixtures simulate saving and applying in memory. The menu
fixture renders the flyout view in a standalone window for deterministic
captures. Check the actual tray separately. Production builds exclude both
the fixtures and the automation plugin.

Shared artwork, colors and shapes are in `internal/design`. See
[artwork and attribution](../../docs/design/README.md#artwork-and-attribution).
