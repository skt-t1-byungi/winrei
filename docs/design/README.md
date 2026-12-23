# win:rei · Plugsuit White

Design proposal for the Mac app and Windows Host. The screens use synthetic data.
The [product specifications](../README.md) govern behavior.

![Three pale blue-gray panes and a red ring, app icons and seven 16 px menu and tray states](screens/identity.png)

The [mark](../../internal/design/assets/mark-color.svg) is a flat 2 × 2 window grid: three
pale blue-gray panes (`#BACAD8`) and a thin red ring (`#C8323C`, zero) in
place of the lower-left pane. No tilt or rounding beyond 2 units. Use it
directly on Windows and inside both apps. The
[macOS icon](assets/logo/app-icon-macos.svg) adds a white tile. The 16 px
glyphs draw the ring in the system foreground color. Earlier
[candidates](assets/logo/candidates/) are kept for reference.

Keep surfaces white with a cool, pale blue-gray (`#F2F6F9` panels,
`#E2E8ED` hairlines). Set titles in a heavy, slightly compressed
myeongjo (Noto Serif KR, 900, 84 % width) and everything else at regular
weight. Open each result with a single ink
hairline and a pale panel only where a value needs grouping. Use gray
serif numerals for steps and sections. Besides the mark's ring, red
(`#C8323C`) is a 6 px tip on each result's seam; as a hairline, hexagon or pattern it
appears only on a safety stop that says what was prevented.
Reserve ruler ticks for steps and time. A solid line marks a verified
connection. Use [MyGo Native UI](../architecture.md#mygo-native-ui) widgets
and a 4/8 spacing grid. Preserve keyboard focus and accessible names when
styling controls.

Give each row a [16 px line icon](../../internal/design/assets/) when it names an action or
a capability. Show state with a small point that echoes the mark: filled
for ready, hatched for held, hollow for offline, a ring for busy and a red
hexagon for a stop. Write labels as plain Korean a user
would say; state what the Mac may do rather than what WinRei is not.

A light accent layer adds stylistic cues: a short seam with a cut end on
each result line, cut corners on the current step and the primary action,
caution hatching on a held capability (locked desktop), compressed heavy
numerals for codes and timers, and one hexagon field behind device names.
The field keeps its pattern and changes color with state: pale blue when
available, slate when held (paused, unreachable, revoking) and red on a
safety stop. Use at
most one accent per surface. `body.plain` removes the layer and
`body.light` returns titles to regular weight; the playground compares
both, plus a heavier `body.rei` variant with ink title bars. Avoid copying marks, lettering or layouts from any
existing work.

## From pairing to work

After a successful command and verified file round trip, development can be
ready while the desktop stays locked ([CON-02](../spec/connection.md#con-02),
[UI-01](../spec/desktop.md#ui-01)).

![Mac setup complete with command and file checks and a locked desktop](screens/ready.png)

<details>
<summary>Setup, discovery and approval · PKG-01–03, CON-01–03</summary>

[Set up both apps](../spec/distribution.md). Keep existing tools and keys.
[Pair the chosen PC](../spec/connection.md) and show the account's authority
next to the code. The code and timer are illustrative. **The two pictures with
a code are outdated:** the comparison phrase and the approval are gone since
[D-008](../changes.md#subsequent-decisions).

![Mac terminal and agent setup with an existing skill folder](screens/setup.png)
![Windows installation changes and optional RDP](screens/install.png)
![Mac discovery and manual address entry](screens/pick.png)
![Windows code display and separate Mac approval dialog](screens/pair.png)
![Mac code entry and matching phrase](screens/code.png)

</details>

## Menu bar and tray

![Mac device menu, Windows Host available and Windows Host paused](screens/menu.png)

The [16 px glyphs](assets/logo/) keep the lower-left ring in the system
foreground color. The lower-right pane carries the state symbol. Only a
safety stop uses red. Give each glyph its accessible state name and list
concurrent states in the menu. Keep the device visible when
[access changes](../spec/connection.md#con-03).

| Label | Meaning and next action |
|---|---|
| 사용 가능 / 준비됨 | The Host is available / the Mac has verified development access. |
| 실행 중 | Show the selected run and its log. A launch alone proves no GUI result. |
| PC 잠김 | Unlock the PC and recheck the desktop. |
| 로컬 네트워크 권한 필요 | Show attention and offer to open System Settings. |
| 다른 기기가 응답함 | Stop before sending anything. Offer to reconnect if the PC was installed again. |
| 일시 중지됨 | Resume on the PC. Existing jobs continue. |
| 오프라인 / 응답 없음 | Keep the target. Recheck connectivity and authorization. |

<details>
<summary>Device settings and file conflicts · CON-03–05, WS-03, WS-05</summary>

[Keep sensitive file exceptions local to the project and PC](../spec/workspace.md#ws-03).
[Stop before overwriting](../spec/workspace.md#ws-05) and let the user compare versions.

![Device settings with a scoped exception and separate desktop readiness](screens/settings.png)
![Conflict review with both versions and no resolution selected](screens/conflict.png)

</details>

## CLI

Keep [receipts](../spec/execution.md#run-05) compact. Include the target, elapsed
time and log reference. Label truncated output. An uncertain result stays
unknown and the command is never retried automatically. [Syntax is illustrative](../cli.md).

```text
✓ lab-pc x64 · exit 0 · 41.2s · winrei logs r-7f3a2
✕ lab-pc x64 · exit 1 · 18.4s · winrei logs r-81c0e
  Test failed in settings_test.go (truncated, last 1 of 214 lines)
```

## Editing

Open [screens.html](screens.html) locally. The boards live in
[boards.js](boards.js), shared with the playground, and use
[shared CSS](screens.css). Capture each changed `section` at 1× as `screens/<id>.png`
with Noto Serif KR and Noto Sans KR installed.

[playground.html](playground.html) pairs each board with a user story, its
requirement IDs and spec-derived variant states. Review criteria, edit copy or
tokens there, then export the feedback as Markdown to apply to `boards.js`.

## Artwork and attribution

Both apps embed the one folder [internal/design/assets](../../internal/design/assets),
and the boards use the same files. [assets](assets/) here holds what no app
embeds: the macOS icon, icons of planned features, earlier candidates and the
SVG sources of rendered PNGs. Render the menu bar and tray glyphs with
`rsvg-convert -w 48 -h 48` and show them at 16 points. The wordmark PNGs
preserve the lettering across systems.

WinRei Display is a renamed 900-weight subset of
[Noto Serif KR](https://github.com/google/fonts/tree/main/ofl/notoserifkr)
by Google and Adobe, under the [SIL Open Font License](../../internal/design/assets/OFL.txt).
Source file `NotoSerifKR[wght].ttf` has SHA-256
`11f8d5de6f1b79195efba3828aaa2ec95c1178f5ae976fb23c8d53250a9938f3`.
The subset retains printable ASCII, punctuation and the characters used by
the views. MyGo falls back to system fonts for other device-name characters.

MyGo rendering on both platforms, dark bars, motion and trademark clearance
remain unverified.
