# Mac presentation

The app and the menu flyout share one model. Only the device store can report
approval, readiness or removal. Activity and the review read local CLI
receipts.

- The steps on the left appear until the first PC is connected. After that,
  the window has two places, Devices and Activity. More PCs are connected
  inside the device list.
- The default PC is mentioned only when several PCs are connected.
- While a job runs in the background, the app asks its PC once a minute through
  `client.Refresh`, away from the window. It gives up after three tries without
  an answer, or at once if the PC is paused. The job is then shown as unknown,
  and its receipt stays as it was. A new command, a check of the PC or opening
  the menu makes the app ask again.
- The conflict review applies all choices at once, through `Client.Settle`.
  Nothing is chosen beforehand, and a file that changed again needs a new
  choice. Versions that can't be compared as text open in Quick Look, from
  private quarantined copies that go away with the review. The review never
  runs a command.
- The window and the menu show no request, device or run ID. Copied commands
  contain them.

For UI QA, build the separate automation entry point on macOS.

```sh
dir=$(mktemp -d)
go build -tags e2e -o "$dir/preview" ./cmd/winrei-app
MYGO_AUTOMATION="$dir/ui.sock" "$dir/preview" ready ko
```

The first argument is a scene, the second a language: `en`, `ko`, `ja`, `zh-Hans`
or `zh-Hant`.

| Part | Scenes |
|---|---|
| First connection | `setup`, `repair`, `pick`, `pick-empty`, `pick-blocked`, `code`, `ready` |
| Devices | `settings`, `states`, `choose`, `connect`, `reconnect`, `tools` |
| Activity and review | `jobs`, `jobs-empty`, `conflict`, `conflict-one`, `binary` |
| Menu | `menu`, `menu-empty`, `menu-many`, `menu-choose`, `menu-warning` |
| Build that can't connect a PC | `local`, `menu-local` |

Scenes use synthetic data and change it in memory only. Every connection code
works, except `000000`, which the PC refuses. `binary` writes one picture to
`winrei-demo` in the temporary folder, so that Open has something to show. A
menu scene draws the flyout in a window of its own. Check the actual tray
separately. Production builds contain neither the scenes nor the automation
plugin.

The texts of all languages except English are in [words.json](words.json), under
their English text. `t` takes the English and Korean text and finds the others
there. `TestWords` fails for a missing or unused text, and for a character that
the title font of its language lacks.

Shared artwork, colors and shapes are in `internal/design`. See
[artwork and attribution](../../docs/design/README.md#artwork-and-attribution).
