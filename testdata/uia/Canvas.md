# WPF drawing target for UI-04 and AT-22

Use a fresh directory in an isolated, unlocked Windows test session. Follow
the [Profile.cs build](README.md), replacing both occurrences of `Profile`
in the compiler command with `Canvas`. Use synthetic IDs and text only.

```text
Canvas.exe <document> [normal|reopen|decoy|fail|false-success|wrong|shift|blank] [0|1|2]
```

Each ID accepts 1–64 ASCII letters, digits, underscores or hyphens. The
default mode is `normal`, the default layout is 0. Start a second instance
with another ID and `decoy` in the same directory. Wait for both `ready`
records. For a blind visual trial, commit the points selected from the
original PNG before opening the logs or the source.

Use `reset` to start the shape again. Drag the blue point into the orange
ring and press Ctrl+S. Compare the on-screen coordinates and `result`
against the closed `saved.txt` and the number of `save` records. After
closing the editor, run `reopen` with the same ID and layout. Expect
`reload` and the same point. The `reload` and `save` buttons also work
in the editor. The point is drawn directly and has no UIA peer.

| Mode | Expected display on save | File |
| --- | --- | --- |
| normal | 저장 완료 | `doc=ID x=X y=Y saves=N` followed by LF |
| fail | 저장 실패 | absent |
| false-success | 저장 완료 | absent |
| wrong | 저장 완료 | mismatched document ID |
| shift | Save moves away on hover | no click expected |
| blank | the first paint is delayed | no save requested |

The `label` edit records `typed` when it equals `봄날 A7`. Verify its final
value separately. The field and the `password` control are never persisted.
Keep both synthetic. `disabled` is a disabled button. Hover over the point
for a hint. Right-click the board for a menu or double-click to toggle the
guides. The two halves scroll their row indicators independently.

## Independent observations

`events.txt`, `decoy.txt` and `reopen.txt` contain flushed UTF-8 lines.
Each begins with the event name, then space-separated `key=value` pairs.
Each instance has its own increasing `seq` and reports `doc` and `saves`.
A normal close records `closed`. A killed process cannot report this.

- `x y` and `gx gy` specify the point and goal in board coordinates. A drop
  within 12 board units snaps to the goal. The blue disk is #0066FF with
  radius 10. The hollow orange ring is #FF6800 with radius 18.
- `px py` and `tx ty` give their physical screen pixels from WPF
  `PointToScreen`. Ignore geometry on the decoy. Pointer events include
  `sx sy` from the receiving window. `down` and `up` include `button clicks`,
  `move` includes `moves`, and `wheel` includes `delta` plus `side row` on the
  board. WPF may combine moves. `grab` and `drop` indicate app handling.
- `ctrl-down s-down save s-up ctrl-up` is the expected shortcut sequence.
  Pointer arrival, shortcut handling, and the saved file are distinct checks.
  These logs cover WPF window events only.

Create empty files in the working directory one at a time and wait for
acknowledgment. `mutate.flag` advances the editor layout once (`mutated`).
`cover.flag` places the decoy above the editor's **default** bounds
(`covered active=0`, with other state fields preceding `active`). Confirm
actual coverage and foreground independently. `close.flag` closes only
the decoy (`closed`).

## Opt-in Windows regression

From a dedicated, unlocked non-elevated Windows session at 100% scaling
with the display on, run the following in a new PowerShell process. Use an
idle desktop without other apps. This moves the real pointer and types.
A test-only setup dialog requests focus on its own window and returns it
to the test launcher before any grants exist. The production dispatcher
does not activate a window. The test expects a 684 × 466 PNG and the standard fixture layout. It stops
on failure. The output directory must be new and private.

```powershell
$env:WINREI_TEST_EVIDENCE = (New-Item -ItemType Directory -Path (Join-Path $env:TEMP ([guid]::NewGuid().ToString()))).FullName
$env:WINREI_TEST_INPUT = '1'
go test -tags winrei_uia -count=1 -timeout=180s -v -run '^TestPhysicalDesktop$' ./internal/host
```

Keep the test log with the PNGs and app records. Check the shape coordinates
and document ID after reopening. Look for one save even when the reply was
lost. Check that the decoy was alive and received no action. Review any
missing release or change of focus before starting another test. A failed
precondition is a gap in coverage. Repeat actual human interruption, pause
and session transitions separately with an observer.
