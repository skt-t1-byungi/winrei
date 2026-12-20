# win:rei · Plugsuit White

Design proposal for the Mac app and Windows Host. The screens use synthetic data.
The [product specifications](../README.md) govern behavior.

![Three sky-blue panes and a red circle, app icons and seven 16 px menu and tray states](screens/identity.png)

The [mark](assets/logo/mark-color.svg) has three softly rounded sky-blue
panes (`#89BBDF`) and a red circle (`#E23D50`) in place of the lower-left
pane. Use it directly on Windows and inside both apps. The
[macOS icon](assets/logo/app-icon-macos.svg) adds a white tile.

Keep the surface white. Use one flat ice-blue panel for the main result, a
condensed serif title, an ink hairline and a 24 × 3 px red tab. On a safety
stop, replace the tab with a red hexagon and say what was prevented.
Reserve ruler ticks for steps and time, and the [plug](assets/icons/plug.svg)
for a verified connection. Use native controls and a 4/8 spacing grid.

## From pairing to work

After a successful command and verified file round trip, development can be
ready while the desktop stays locked ([CON-02](../spec/connection.md#con-02),
[UI-01](../spec/desktop.md#ui-01)).

![Mac setup complete with command and file checks and a locked desktop](screens/ready.png)

<details>
<summary>Setup, discovery and approval · PKG-01–03, CON-01–03</summary>

[Set up both apps](../spec/distribution.md). Keep existing tools and keys.
[Pair the chosen PC](../spec/connection.md) and show the account's authority
before approval. The code, timer and comparison phrase are illustrative.

![Mac terminal and agent setup with an existing skill folder](screens/setup.png)
![Windows installation changes and optional RDP](screens/install.png)
![Mac discovery and manual address entry](screens/pick.png)
![Windows code display and separate Mac approval dialog](screens/pair.png)
![Mac code entry and matching phrase](screens/code.png)

</details>

## Menu bar and tray

![Mac device menu, Windows Host available and Windows Host paused](screens/menu.png)

The [16 px glyphs](assets/logo/) keep the lower-left circle in the system
foreground color. The lower-right pane carries the state symbol. Only a
safety stop uses red. Give each glyph its accessible state name and list
concurrent states in the menu. Keep the device visible when
[access changes](../spec/connection.md#con-03).

| Label | Meaning and next action |
|---|---|
| 사용 가능 / 준비됨 | The Host is available / the Mac has verified development access. |
| 실행 중 | Show the selected run and its log. A launch alone proves no GUI result. |
| PC 잠김 | Unlock the PC and recheck the desktop. |
| 네트워크 권한 필요 | Show attention and offer to open System Settings. |
| 기기 ID 불일치 | Stop before sending anything. Ask the user to verify the PC. |
| 일시 중지됨 | Resume on the PC. Existing jobs continue. |
| 해제 대기 | The PC has yet to confirm key removal. Retry revocation. |
| 오프라인 / Host 응답 없음 | Keep the target. Recheck connectivity and authorization. |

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

Open [screens.html](screens.html) locally. It uses [shared CSS](screens.css)
and local assets. Capture each changed `section` at 1× as `screens/<id>.png`
with Noto Serif KR and Noto Sans KR installed. The [wordmark PNGs](assets/png/)
preserve the lettering across systems.

Native controls, dark bars, motion and trademark clearance remain unverified.
