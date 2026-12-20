# win:rei — macOS native frame spec (v3)

Target: macOS 14 Sonoma / 15 Sequoia, **light appearance**, 1x pixels. The window, controls and
spacing are Apple's. The identity goes into the slots in §6. Brand tokens come from the
brand spec. Until it lands, use the placeholders below.

```css
--accent:#3A6F98;      /* app AccentColor = brand steel/ice blue. White text on it 5.3:1. NOT red */
--accent-2:#E6F0F7;    /* accent wash (selected-tab bg tint, hero panel) */
--rei:#C8102E;         /* red "eye" point. Small marks only (≤ 8px dots, 1 glyph stroke), never a button fill */
```
Red is never the AccentColor. On macOS a red fill means close, destructive or error. The red point
would lose its meaning if it appeared on every default button.

## 1. Base tokens

| Token | Value | Use |
|---|---|---|
| label | `rgba(0,0,0,.85)` | primary text |
| secondary | `rgba(0,0,0,.62)` | Apple's value is .50. Raised to .62 so it passes 4.5:1 on grey boxes |
| tertiary / disabled | `rgba(0,0,0,.30)` | disabled control text only. Never for information |
| separator | `rgba(0,0,0,.10)`, 1px (0.5pt on Retina) | rows, toolbar bottom |
| windowBg | `#ECECEC` | plain window, sheet, footer bars |
| titlebar/toolbar | `#F6F6F6` | unified toolbar area over content windows |
| contentBg | `#FFFFFF` | lists, diff, text views |
| formPaneBg | `#F4F4F5` | grouped-form pane (Settings detail) |
| groupBox | `rgba(0,0,0,.03)` fill + `0 0 0 1px rgba(0,0,0,.07)` | grouped Form section |
| sidebarBg | `#E9E8EC` (static stand-in for vibrancy). Right edge `1px rgba(0,0,0,.08)` | source list |
| system green / orange / red (symbols) | `#28CD41` / `#FF9500` / `#FF3B30` | SF Symbol fills only |
| green / orange / red (text) | `#1A7F37` / `#A35200` / `#C4161C` | status words (AA) |

Fonts: one `<link>` with
`family=Inter:opsz,wght@14..32,400..700&family=Noto+Sans+KR:wght@400;500;700&family=JetBrains+Mono:wght@400;500`.
`font-family: Inter, "Noto Sans KR", system-ui, sans-serif` (Inter stands in for SF Pro. Noto Sans KR stands in for
Apple SD Gothic Neo). Set `-webkit-font-smoothing:antialiased; font-optical-sizing:auto`. SF Semibold maps
to Inter **590** (600 looks too heavy). SF Bold maps to Inter 680. Korean glyphs: Noto Sans KR 500 for any semibold or bold.
Inter runs about 3% wide, so apply the tracking column below. Numbers in times, sizes and counts use
`font-variant-numeric:tabular-nums`. SF Mono stands in as JetBrains Mono at **11.5px** (= SF Mono 12).

## 2. Type scale (macOS text styles, px = pt @1x)

| Style | Size/line | Weight | Tracking (Inter) | Where |
|---|---|---|---|---|
| Large Title | 26/32 | 680 (emphasized) | -0.5px | onboarding heading only |
| Title 1 | 22/26 | 680 | -0.4px | rarely; large headings outside onboarding |
| Title 2 | 17/22 | 590 | -0.3px | detail header (device name) |
| Title 3 | 15/20 | 590 | -0.2px | popover header, sheet title |
| Headline | 13/16 | 680 | -0.1px | form section header, alert title |
| Body | 13/16 | 400 | -0.1px | every control label, row titles, buttons |
| Callout | 12/15 | 400 | 0 | row subtitles in forms |
| Subheadline | 11/14 | 400 | +0.05px | popover sub-lines, sidebar section heads (590) |
| Footnote | 10/13 | 400 | +0.1px | under-group footers, badges |
| Window title | 13/16 | 590 | -0.1px | titlebar text, `rgba(0,0,0,.85)` (inactive window `.4`) |
Rule: **no text larger than 13px inside a control, list or form row.** Body is 13, never 14 or 15.

## 3. Spacing

- Window content margins **20px**. Settings detail pane 20/20/20/20. Onboarding content column 32px.
- Between related controls 8px horizontally and 6px vertically. Between groups **18px**. Group header to box 6px.
- Grouped Form row: min-height **38px** (single line) / **52px** (title + subtitle). Padding `0 10px`.
  Separators are inset 10px both sides and sit between rows only, never above the first or below the last.
- Button rows: 12px gap between buttons. The default button is the **rightmost**. Cancel/Back sits to its left.
  Help `?` sits far left on the same baseline.
- Sidebar rows inset 10px from the sidebar edges. Icon to label gap 6px.

## 4. Components (CSS-ready)

**Window frame**
```css
.win{border-radius:10px;overflow:hidden;background:#ECECEC;
 box-shadow:0 0 0 .5px rgba(0,0,0,.28),inset 0 .5px 0 rgba(255,255,255,.7),
 0 8px 18px rgba(0,0,0,.12),0 24px 56px rgba(0,0,0,.22)}
.win.inactive{box-shadow:0 0 0 .5px rgba(0,0,0,.2),0 6px 20px rgba(0,0,0,.12)}  /* grey lights, faded title */
```
- Titlebar heights: **standard 28px** (title centred 13/590). **Unified toolbar 52px** (title left-aligned after the
  lights, Headline 13/680, optional subtitle 11 secondary under it). **Settings window 28 + 50 = 78px** (title row +
  icon-tab row). The toolbar's bottom edge has a 1px separator (`rgba(0,0,0,.1)`).
- Traffic lights: **12px circles, 8px gaps (20px centre-to-centre)**. Close `#FF5F57`, minimize `#FEBC2E`,
  zoom `#28C840`. Each has a `0 0 0 .5px rgba(0,0,0,.12)` inset ring. Inactive: all `#DCDCDC` with ring `rgba(0,0,0,.1)`.
  Centres: standard titlebar **(14,14)(34,14)(54,14)**. Unified 52px **(26,26)(46,26)(66,26)**. Never put glyphs in them.
  Settings windows (non-resizable) grey out the zoom light: `#DCDCDC`.

**Sidebar / source list**: full height, running under the titlebar (the lights sit on it). Width 200–220px.
Section head 11/590 `rgba(0,0,0,.62)` (Apple's .5 fails AA on this grey), padding `14px 18px 4px`.
Row 28px, radius **6px**, margin `0 10px`, padding `0 8px`, icon 16px (accent tint) + 13px label.
Selected (key window): `background:var(--accent);color:#fff`. Icon turns white. Unfocused selection: `rgba(0,0,0,.1)`.
Trailing count/badge 11px secondary, right padding 8px.

**Grouped Form (System Settings)**
```css
.grp{background:rgba(0,0,0,.03);box-shadow:0 0 0 1px rgba(0,0,0,.07);border-radius:6px}
.grp>.r{min-height:38px;display:flex;align-items:center;gap:8px;padding:0 10px;position:relative}
.grp>.r+.r::before{content:"";position:absolute;top:0;left:10px;right:10px;height:1px;background:rgba(0,0,0,.08)}
.gh{font:680 13px/16px Inter;margin:0 0 6px 2px}     .gf{font:400 10px/13px Inter;color:rgba(0,0,0,.62);margin:6px 2px 0}
```
Label left (13 body), value or control right-aligned (`margin-left:auto`). A subtitle under the label is 12px secondary.
Values that aren't controls use secondary colour. A row icon (optional) is a 20px rounded-square tile (radius 5) with
a white glyph on a coloured fill. Use it sparingly, only in the Settings header.

**Push button**
```css
.btn{height:21px;min-width:68px;padding:0 12px;border:0;border-radius:5px;background:#fff;
 font:400 13px/21px Inter;color:rgba(0,0,0,.85);
 box-shadow:0 0 0 .5px rgba(0,0,0,.16),0 .5px 1.5px rgba(0,0,0,.18)}
.btn.def{color:#fff;background:linear-gradient(#ffffff1f,#ffffff00),var(--accent);
 box-shadow:0 0 0 .5px rgba(0,0,0,.18),0 .5px 1.5px rgba(0,0,0,.2)}
.btn.lg{height:28px;border-radius:7px;font-size:13px;padding:0 18px;min-width:88px} /* onboarding only */
.btn:disabled{color:rgba(0,0,0,.3);background:#fff}   /* a disabled default button loses its accent */
```
- Small (inside popovers and dense rows): height 18px, radius 4px, font 11px, padding `0 8px`.
- Bordered tinted (secondary emphasis in popovers): `background:rgba(0,0,0,.06);box-shadow:none`.
- Borderless/link: no bg, text `var(--accent)` 13px. Use it for "시스템 설정 열기", never for primary actions.
- Help button: 21px circle, push-button bg and shadow, `?` 13/590 centred.
- Icon button (toolbar/popover): 24×24 (popover) or 28×28 (toolbar), radius 6, transparent. Hover `rgba(0,0,0,.06)`.
  Glyph 15px `rgba(0,0,0,.7)`.
- Destructive is **never a red fill**. Use a plain `.btn` with label "연결 해제…". The red appears only on the
  destructive button *inside* the confirmation alert (text `#C4161C`).

**Text field**: `height:22px;padding:0 6px;border-radius:5px;background:#fff;font:13px Inter;`
`box-shadow:0 0 0 .5px rgba(0,0,0,.22),inset 0 .5px 1px rgba(0,0,0,.06)`. Placeholder `rgba(0,0,0,.4)`.
Focus ring: `box-shadow:0 0 0 .5px var(--accent),0 0 0 3.5px rgb(58 111 152/.35)`. Show focus on one field only per screen.

**Checkbox**: 14×14, radius 3.5. Off: white + push-button shadow. On: `var(--accent)` with a white check
(`<path d="M3.5 7.2l2.3 2.3 4.7-5" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/>` in 14 box).
Label 13px, 6px gap.

**Switch** (form rows use the small size): track **32×18**, radius 9. On `var(--accent)`, off `rgba(0,0,0,.09)` +
`inset 0 0 0 .5px rgba(0,0,0,.06)`. Knob 16px white, 1px inset, shadow `0 0 0 .5px rgba(0,0,0,.06),0 1px 2px rgba(0,0,0,.25)`.

**Segmented control**: container height 22, radius 6, `background:rgba(0,0,0,.06)`, padding 1. Segments 13px,
padding `0 10px`. Selected: `#fff`, radius 5, shadow `0 .5px 1.5px rgba(0,0,0,.2),0 0 0 .5px rgba(0,0,0,.05)`.
Unselected neighbours are split by a `1px×12px rgba(0,0,0,.12)` divider.

**Popup button**: as `.btn`, text left, padding-right 22px, plus a 16×16 radius-4 `var(--accent)` square inset 2px
from the right edge holding white up/down chevrons. In a Form row use the **borderless** variant: value text
13px label colour + grey up/down chevrons (8×11), no bg.

**Progress**: bar 6px tall, radius 3, track `rgba(0,0,0,.08)`, fill `var(--accent)`. Indeterminate spinner 16px (or 12px
in rows). 12 spokes, `stroke:rgba(0,0,0,.6);stroke-width:1.6;stroke-linecap:round`. Spoke opacity goes from 1 down to .15
clockwise.

**List rows (table / inset list on white)**: row 28px (or 44px with subtitle), radius 6, margin `0 10px`.
Selected = accent fill + white text. Unselected rows have no zebra stripes and no separators.

**Settings toolbar tabs**: each item 64×46, centred in the toolbar, 4px apart. Icon 22×22 line (1.5 stroke)
above an 11px label. Selected: `background:rgba(0,0,0,.07);border-radius:6px`. Icon and label turn `var(--accent)`.
The window title equals the selected tab's name.

**MenuBarExtra window (popover)**
```css
.pop{width:340px;border-radius:10px;background:rgba(246,246,248,.86);backdrop-filter:blur(30px) saturate(1.8);
 box-shadow:0 0 0 .5px rgba(0,0,0,.18),inset 0 0 0 .5px rgba(255,255,255,.6),0 10px 32px rgba(0,0,0,.2)}
```
Hangs **5px** below the menu bar. Right edge aligns with the status item's right edge. No arrow (MenuBarExtra has none).
Inner padding 6px. Header 44px (padding `0 10px`). Section head 11/590 secondary, padding `10px 10px 4px`.
Rows 40–44px, radius 6, padding `0 8px`, hover `rgba(0,0,0,.06)`. A 1px separator (`rgba(0,0,0,.1)`, margin `5px 10px`)
sits between sections. The footer contains menu-style rows: 24px tall, 13px, keyboard hint right-aligned in secondary
("설정…  ⌘,", "win:rei 종료  ⌘Q").

**Menu bar strip**: height **24px**, `background:rgba(255,255,255,.55)` over the wallpaper (it is translucent).
Items 13px label colour. Status items are 22px tall hit areas with 8px between them. The clock comes last:
"12월 20일 (일) 오후 2:20". The open status item gets a highlight `rgba(0,0,0,.12)` radius 4, 22px tall, ±5px padding.
Status icons are **monochrome template** glyphs, 16px, `rgba(0,0,0,.85)`. The only colour allowed is the 5px `--rei` attention dot.

**NSMenu (open popup / context)**: radius 6, padding 5, same material as `.pop`. Items 22px, 13px, padding `0 10px 0 22px`
(the checkmark column). Highlight `var(--accent)` radius 4 + white text. Separator 1px margin `5px 10px`.

**Alert (Sonoma)**: width **260px**, radius 12, padding 20, `background:#ECECEC` (+ window shadow). App icon 64px top
centre. Title 13/680 centred, 8px gap, message 11 centred. Two buttons sit side by side and fill the width
(each `.btn`, height 21), 3 or more stack vertically. The default button is on the right (or the bottom when stacked).
**Sheet**: drops from under the titlebar, centred, radius 10, `#ECECEC`, padding 20. Title 13/680. Buttons bottom-right.
The parent window is not dimmed.

**Line icons (SF-Symbol-like, 1.5 stroke, round caps, `currentColor`)**. Use viewBox 24 for toolbar tabs and 16 for rows:
```html
<!-- gear (일반) --><svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="1.5"><circle cx="12" cy="12" r="3"/><path d="M12 2.8v2.4M12 18.8v2.4M2.8 12h2.4M18.8 12h2.4M5.5 5.5l1.7 1.7M16.8 16.8l1.7 1.7M5.5 18.5l1.7-1.7M16.8 7.2l1.7-1.7"/><circle cx="12" cy="12" r="6.2"/></svg>
<!-- pc (기기) --><svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round"><rect x="3" y="4" width="18" height="12.5" rx="2"/><path d="M9 20.5h6M12 16.5v4"/></svg>
<!-- folder (프로젝트) --><svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round"><path d="M3 7.5a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2V17a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/></svg>
<!-- terminal (에이전트) --><svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4.5" width="18" height="15" rx="2.5"/><path d="M7 10l3 2.5L7 15M12.5 15H17"/></svg>
<!-- doc.text (로그) --><svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round"><path d="M6 3h8l4 4v14H6z"/><path d="M14 3v4h4M9 12h6M9 15.5h6"/></svg>
<!-- lock 16 --><svg viewBox="0 0 16 16" width="14" height="14" fill="none" stroke="currentColor" stroke-width="1.4"><rect x="3.5" y="7" width="9" height="6.5" rx="1.5"/><path d="M5.5 7V5a2.5 2.5 0 0 1 5 0v2"/></svg>
<!-- checkmark.circle.fill 16 --><svg viewBox="0 0 16 16" width="16" height="16"><circle cx="8" cy="8" r="7" fill="#28CD41"/><path d="M5 8.2l2 2 4-4.4" stroke="#fff" stroke-width="1.6" fill="none" stroke-linecap="round" stroke-linejoin="round"/></svg>
<!-- exclamationmark.triangle.fill 16 --><svg viewBox="0 0 16 16" width="16" height="16"><path d="M8 1.8l6.6 11.6H1.4z" fill="#FF9500" stroke="#FF9500" stroke-linejoin="round"/><path d="M8 6v3.4M8 11.3v.1" stroke="#fff" stroke-width="1.6" stroke-linecap="round"/></svg>
<!-- display.2 / Windows App --><svg viewBox="0 0 16 16" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.3"><rect x="1.5" y="3" width="13" height="8.5" rx="1.5"/><path d="M6 14h4M8 11.5V14"/><path d="M9.5 5.5h2.5V8" stroke-linecap="round"/></svg>
<!-- updown chevrons --><svg viewBox="0 0 8 11" width="8" height="11" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M1.5 4L4 1.5 6.5 4M1.5 7L4 9.5 6.5 7"/></svg>
```
Other glyphs (stop.circle, pause, xmark.circle, doc.on.doc, plus/minus, info.circle) follow the same grammar: 1.4–1.5 stroke,
2px corner radii, optical size 14–16px in rows. Fill-style symbols (`.fill`) are used only for status.

## 5. Per-screen layout

Every artboard shows the **desktop**: the brand's wallpaper (pale ice gradient + faint seams) fills the frame and the
window floats on it with its real shadow. The window never fills the frame edge to edge.

### Onboarding (Mac-1 … Mac-4), frame 760×580
Structure follows the native precedent of **Installer.app**: a step rail on the left and content on the right.
- Window **700×520 at (30,24)**, radius 10, standard 28px **transparent** titlebar (full-size content, no title text).
  The lights sit at (14,14)…, over the brand panel.
- **Left brand panel 232px**, full height. This is the identity slot (see §6). The step rail is at the bottom of the panel:
  4 rows 28px, "00 도구 · 01 PC · 02 승인 · 03 확인". The current step is label colour with the `--rei` 6px point.
  Done steps show a small accent check. Upcoming steps are secondary. The panel has a 1px `rgba(0,0,0,.08)` right edge.
- **Right content 468px** on `#ECECEC`, padding `40px 32px 0`. Heading = Large Title 26/680 (one line).
  Below it a one-line Body secondary lede (8px gap). Then 20px, then the content (grouped Form boxes, width 404).
- **Bottom bar**: 60px high. Buttons are `.btn.lg` (28px), bottom/right margin 20px. Help `?` sits at the left of the content
  column. Default button = **계속** (Return). The secondary is **뒤로** (Esc only on Mac-3 "취소").
  No separator above the bar. The bar shares the content background.

**Mac-1-Setup (00)**. Heading "터미널과 에이전트 연결". Lede "명령어와 에이전트 스킬을 이 Mac에 연결합니다."
Group "연결 대상", 3 rows at 52px (title + 12px mono-ish subtitle path):
1. `winrei` 명령: `/usr/local/bin/winrei` → right: checkmark.circle.fill + "연결됨" (green text).
2. Claude Code: `~/.claude/skills/winrei` → same "연결됨".
3. Codex: subtitle "같은 이름의 폴더가 이미 있습니다 · 기존 내용은 그대로 둡니다" with the orange triangle before the title →
   right: `.btn` "보관 후 연결…" + borderless "건너뛰기" (8px gap).
Footer `.gf`: "셸 설정 파일과 프로젝트 파일은 수정하지 않습니다." Bar: [?] … [계속] (default). There is no 뒤로 on step 00.

**Mac-2-FindPC (01)**. Heading "PC 선택". Lede "PC의 win:rei에서 ‘Mac 연결’을 누르면 표시됩니다."
Section head row: "주변 PC" (Headline) + 12px spinner + "검색 중" 11 secondary, right-aligned.
White inset list box (contentBg, radius 6, `0 0 0 1px rgba(0,0,0,.08)`), padding 5, 3 rows at 44px:
pc icon 20 + name 13/590 + subtitle 11 ("Windows 11 Pro · x64").
- lab-pc **selected** (accent fill, white text). Right: capsule "코드 표시 중" (11px, `rgba(255,255,255,.22)` on accent).
- test-arm: "Windows 11 Home · ARM64".
- media-pc: whole row disabled (tertiary colours) with right "이미 연결됨".
Then a 14px gap and a Form group with one row: label "주소" + text field 220px placeholder "호스트 이름, IP 또는 VPN 주소" + `.btn`
"연결". Below, an info.circle 14 + Footnote "PC가 보이지 않으면 로컬 네트워크 권한을 확인하세요." + borderless link
"시스템 설정 열기". Bar: [?] … [뒤로] [계속] (default, enabled because lab-pc is selected).

**Mac-3-Code (02)**. Heading "코드 입력". Lede "lab-pc 화면에 표시된 6자리 코드".
Code field: six cells **40×48**, radius 6, text-field style, digits Inter 26/590 tabular, 6px between cells and a 14px gap after
cell 3 ("481 207"). The caret/focus ring sits on none (all filled). 16px below: spinner 16 + "PC에서 승인을 기다리는 중…" body
secondary. Then two groups:
- "확인 문구": one row: label "PC에 표시된 문구와 같은지 확인" + right `BLUE-FERN-42` (JetBrains Mono 13/500, label colour,
  letter-spacing .04em).
- "승인하면 허용되는 권한": 3 rows at 38px with 16px glyphs: terminal "Windows 계정 **dev** 권한으로 모든 명령 실행";
  shield-slash "격리 환경(샌드박스)이 아닙니다"; person "관리자 권한은 요청하지 않습니다".
Bar: [?] … [다른 PC] [계속 (disabled: white, tertiary text)]. While waiting, Esc = 다른 PC.

**Mac-4-Ready (03)**. The brand panel switches to its *ready* variant (the eye point lit, see §6).
Heading "준비됐습니다". Lede "lab-pc · Windows 11 Pro · x64".
Group "준비 상태" (rows 52px, status glyph left):
- checkmark green · "개발" / sub "명령 실행과 파일 왕복을 확인했습니다" · right "준비됨" green text.
- lock orange · "데스크톱" / sub "PC가 잠겨 있어 화면 확인은 대기 중" · right `.btn` small "다시 확인".
- minus-circle grey · "Windows App" / sub "선택 사항 · 설치되지 않음" · right `.btn` small "받기…".
Group (no header), one row with a switch: "기본 PC로 사용" [on].
"예시" Headline + a white text box (radius 6, 1px `rgba(0,0,0,.1)`, padding `8px 10px`), JetBrains Mono 11.5
`$ winrei run -- powershell -File build.ps1` + a 22px copy icon button right. Bar: … [완료] (default only).

### Menu-A (frame 520×760): device-centric MenuBarExtra
Wallpaper with a 24px menu bar across the top. Status items from the right: clock, Control Center, Wi-Fi, **win:rei glyph
(highlighted, open)** at about x=380. `.pop` 340 wide, top 29, right edge = status item right edge.
- Header 44: wordmark "win:rei" (brand, 15px) left. Right: status "켜짐" 11 secondary + gear icon button.
- "PC" section: rows 44. Device glyph sits in a 28px circle tile (`--accent-2` bg + accent glyph when ready, `rgba(0,0,0,.06)`
  + grey glyph when offline). Name 13/590, plus "기본" 10px capsule (`rgba(0,0,0,.06)`, secondary text).
  The sub-line is 11 secondary. lab-pc: "준비됨 · 데스크톱 잠김". test-arm: "오프라인 · 3시간 전". Trailing
  Windows App icon button (lab-pc only).
- "실행 중" section: build.ps1 row = 12px spinner, mono 12 name, sub "lab-pc · 1:42" + a 4px progress bar under the text
  (width 160) + stop.circle icon button. Example.exe row = app glyph, sub "창 1개 · lab-pc" + stop.circle.
- "최근" section: one row, xmark.circle red symbol, `dotnet test`, sub "exit 1 · 2분 전" + borderless "로그".
- Separator, then footer menu rows: "Windows App에서 열기", "설정…  ⌘,", "win:rei 종료  ⌘Q".
Popover height comes from its content, about 520. The leftover wallpaper below stays visible.

### Menu-B (520×760): job-centric
Same frame. Header 44: wordmark + device switcher popup button (borderless) "lab-pc ⌃⌄" + gear.
- **Now card**: a grouped box inside the popover (radius 8, `rgba(0,0,0,.04)`), padding 10. Mono 12/500 "build.ps1",
  right timer "1:42" tabular secondary. A 6px progress bar with "동기화 완료 · 빌드 중" 11 secondary under it. Small buttons
  right-aligned "로그" (tinted) and "취소" (plain).
- "최근" rows 40px with a 16px status glyph:
  `dotnet test` · red xmark.circle · "exit 1 · settings_test.go" + chevron.
  "창 캡처" · orange lock · "PC 잠김 · 잠금 해제 후 재시도 대기" + small "다시 확인".
  `migrate.ps1` · orange questionmark.circle · "연결 끊김 · 결과 불확실 (재실행하지 않음)" + small "결과 확인".
  `build.ps1` · green check · "성공 · 41초".
- Footer menu rows as Menu-A.

### Menu-States (1240×760)
- **Top band (0–230)**: "메뉴 막대 아이콘" Title 3 at (40,32). Show 5 variants as **real 24px menu-bar crops**
  (each 150×24 strip with wallpaper + 2 neighbour icons). Each variant appears twice, on a light strip and a dark strip
  (`rgba(30,30,32,.6)`, glyph white), with a **4× enlargement** (64px) of the glyph above and an 11px caption below:
  평소 (template glyph) · 실행 중 (glyph + 2 tiny progress ticks / "2" count 10px) · 일시 중지 (glyph + pause bars badge, cut-out) ·
  확인 필요 (glyph + 5px `--rei` dot top-right, the only colour) · 연결 안 됨 (glyph at 45% opacity + dashed outline).
- **Grid (y 260–730)**: 3×2 **popover fragments**, each a `.pop` 360 wide × 210 high, gutter 30, left margin 40.
  Each shows the device row in that state and an **inline status box** (radius 8, `rgba(0,0,0,.04)`, padding 10,
  16px fill glyph + 13/590 title + 11 secondary body + small button right):
  1. 일시 중지됨 (pause.circle, secondary): "새 명령·전송·캡처가 막혀 있습니다. 실행 중인 앱은 계속됩니다. 재개는 PC에서만 가능합니다." No button.
  2. 신원이 다름 (xmark.octagon red): "승인하지 않은 기기가 응답했습니다. 연결하지 않았습니다." Button "다시 페어링…".
  3. 해제 확인 대기 (clock orange) media-pc: "PC에 연결되면 권한 삭제를 다시 시도합니다." Button "지금 시도".
  4. Host 응답 없음 (exclamationmark.triangle orange): "일시 중지와 다른 상태입니다. 새 작업을 시작하지 않습니다." Button "진단".
  5. 데스크톱 잠김 (lock orange): "빌드·실행은 가능합니다. 화면 확인만 대기합니다." Button "Windows App".
  6. 로컬 네트워크 권한 꺼짐 (wifi.exclamationmark orange): "macOS가 주변 PC 검색을 막고 있습니다." Button "시스템 설정 열기".

### Ex-Conflict (980×700)
- **Behind**: an *inactive* Terminal window at (24,24) 520×300 (grey lights, standard 28px titlebar "winrei-demo — zsh",
  white bg, JetBrains Mono 11.5/17). It shows the agent's `winrei run -- dotnet build` → `workspace-conflict` (red) lines.
- **Front**: the key window at (200,110), **760×560**, unified toolbar 52px, title "충돌 검토" + subtitle "winrei-demo · lab-pc".
  Toolbar right: none (keep it clean).
- Sidebar 220 (sidebarBg, under the toolbar's left side): section "Windows에서 바뀐 파일 (2)". Rows 44: doc glyph, path 13
  (filename 13/590, folder 11 secondary), trailing decision 11 secondary ("결정 안 함"). Settings.cs is selected (accent).
- Detail (white): header 44 (padding `0 16px`, bottom separator): file path mono 12 + "양쪽 수정" 11 orange text. Right:
  **segmented control** [Windows 사본 저장 | Mac 버전 사용 | 나중에], "Windows 사본 저장" selected.
  Diff below: column header 24px `#F6F6F6` "Mac" | "Windows" (side by side, 1px divider), mono 11.5/18. Line-number gutter
  36px `#F9F9F9` with numbers in secondary. Removed lines `rgba(255,59,48,.10)` + text `#9F1B14`. Added lines
  `rgba(40,205,65,.13)` + text `#1A6B2E`. The `-`/`+` sign sits in its own 14px column.
- **Footer bar** 48px `#ECECEC` + top separator: left info.circle + 11 secondary "에이전트는 덮어쓰기를 고르지 않습니다.
  적용 후 다시 실행하세요." Right: [취소] [적용] (default).
  Under the segmented control, a Footnote describes the current choice: "Windows 사본을 Settings.cs.windows로 옆에 저장".

### Ex-Settings (1040×700)
- Window **920×620 at (60,36)**, Settings style: 28px title row ("기기", centred) + 50px tab row, total 78. Zoom light grey.
  Tabs centred: 일반 · **기기** (selected) · 프로젝트 · 에이전트 · 로그, using the §4 icons.
- Body 542px tall: **sidebar 210** (sidebarBg) + **detail 710** (formPaneBg, scrolls, padding 20).
  Sidebar: section "PC", rows 32 (single line: icon 16 + name 13 + trailing 11px state text):
  lab-pc (selected, accent) "기본", test-arm "오프라인", media-pc "해제 대기" (orange text). Pinned to the sidebar bottom:
  a +/− control (two 22×22 borderless glyph buttons joined, top separator), 10px from the sidebar's left edge.
- Detail header (no box): 40px tile (radius 9, `--accent-2` bg, accent pc glyph) + "lab-pc" Title 2 + Callout secondary
  "Windows 11 Pro · x64 · ID wr-3f9c…e21" (ID in mono 11). Then groups, 18px apart:
  1. **일반**: 별칭 [text field 180, "lab-pc"] · 기본 PC [switch on].
  2. **상태** (glyph + value right): 개발 "준비됨" green · 데스크톱 "잠김 · 확인 대기" orange · Windows App "설치 안 됨"
     secondary + small "받기…". Footer row: right-aligned `.btn` "다시 확인".
  3. **프로젝트**: `~/src/winrei-demo` (mono 12) → right "자동 선택" borderless popup. · 작업 공간 "1.2 GB" + `.btn` "정리…".
  4. **민감 파일 예외**: `.env.test` / sub "winrei-demo · 이 PC만" · `.btn` "철회". `.gf`: "값은 전송 기록에 남지 않습니다."
  5. Bottom row (no box), right-aligned: `.btn` "연결 해제…". `.gf` left: "PC에 연결되지 않으면 ‘해제 대기’로 표시됩니다."
  If it overflows, let the pane clip at the bottom like a real scroll view and show a 7px overlay scroller
  (`rgba(0,0,0,.35)` radius 4) at the right.

## 6. Identity slots (where brand art goes, inside native frames)
1. **AccentColor** = `--accent`: default buttons, selection, switches, focus rings, selected tab. This is the only
   colour on controls.
2. **Onboarding brand panel** (232×520): the white "suit" panel with ice-blue and dark seam lines, the 零 monogram
   (~96px), large "00/01/02/03" numerals or a condensed-serif title card per step. The red eye point marks the current step.
   On Mac-4 the panel shows the *ready* state (eye lit and a seam completed). The panel is full-bleed under the
   transparent titlebar.
3. **App icon**: alerts (64px), Settings header tile option, the Dock (not shown). It is a squircle (radius 22.5% of size,
   macOS icon grid 824/1024 with drop shadow), not a circle.
4. **Menu bar glyph**: a monochrome template derived from the monogram. Red only for the 5px attention dot.
5. **Popover header wordmark** "win:rei" (the colon's lower dot may be `--rei`). Empty states (e.g. a sidebar with no PCs)
   may use the monogram at 48px in `rgba(0,0,0,.15)`.
6. **Desktop wallpaper** of every artboard (mockup context): pale ice field and faint seams. Keep it quiet so the window
   reads first.
Never put brand art *on* controls, rows or the titlebar. Never recolour traffic lights.

## 7. Native tells (must have)
- Real traffic lights (12px, exact colours, 8px gaps, correct centre for the titlebar type). Inactive windows show grey lights.
- **Regular buttons are 21px tall** at 13px text. Only onboarding uses 28px large buttons. One default (accent) button per
  window, always rightmost.
- Body text is 13px everywhere. Subtitles are 11–12. Window titles are 13/590.
- Grouped boxes have 6px radius, rows 38/52px, inset separators between rows only, and section headers outside the box.
- Sidebar under the titlebar with inset 6px-radius accent selection. The Settings window's title equals its tab.
- Hairline (1px @1x) separators at toolbar bottoms and footer tops. There are no heavy borders anywhere.
- Popover: translucent material, 10px radius, 0.5px border plus a soft shadow, no arrow, 5px under the menu bar,
  footer rows with ⌘ shortcuts.
- Status shown with SF-style filled symbols plus a word (never colour alone). Ellipsis "…" on buttons that open
  a dialog or flow.

## 8. Common mistakes (v2 made several)
- Buttons 32–36px tall with 8px radius (web style). Cards with 14px radius and big blue-tinted shadows.
- 14–15px body text. Monospace uppercase labels with letter-spacing used as section headers. These are not macOS.
- Grey dot placeholders as traffic lights. A missing titlebar title or a missing toolbar separator.
- The window filling the whole frame (no desktop, no shadow). Settings tabs drawn as web underlined text tabs.
- Accent-coloured link buttons used as the primary action. Red used as a button fill or as AccentColor.
- Separators under the last row or across the full width. Zebra stripes. Borders around every row.
- Secondary text at `.5` alpha on grey (fails AA). Use `.62`.
- Unicode/emoji icons. Every glyph is inline SVG with consistent 1.4–1.5 stroke.
