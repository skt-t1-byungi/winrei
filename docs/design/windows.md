# win:rei Host — Windows 11 / WinUI 3 native spec (v3)

Owner: Windows native designer. Scope: Win-1-Install, Win-2-Pair, Win-3-Tray.
Rule: every control is a stock WinUI 3 / Fluent 2 control in light theme at 1x.
Identity enters only through the slots in §6. v2 failed because it used a white
window, 36px title bar, text glyphs for caption buttons, 8px-radius dark buttons,
uppercase mono labels and a red status dot. None of that survives.

## 1. Tokens (light theme, paste into each Win-*.dc.html)

```css
:root{
  --font:'Open Sans','Noto Sans KR',sans-serif;      /* Segoe UI Variable stand-in */
  --mono:'JetBrains Mono','Noto Sans KR',monospace;   /* Cascadia stand-in */
  /* text */
  --t1:rgba(0,0,0,.8956);   /* #1A1A1A primary */
  --t2:rgba(0,0,0,.6063);   /* #5D5D5D secondary, 5.9:1 on Mica */
  --t3:rgba(0,0,0,.4458);   /* placeholder only (fails 4.5:1, never for content) */
  --tdis:rgba(0,0,0,.3614);
  /* surfaces */
  --wall:linear-gradient(160deg,#EEF4F9 0%,#DCE8F1 55%,#CCDCE8 100%); /* desktop, brand may replace */
  --mica:#F0F3F6;           /* Mica #F3F3F3 picking up the ice wallpaper; keep this subtle */
  --layer:rgba(255,255,255,.5);
  --card:rgba(255,255,255,.7);          /* reads #FBFBFB on Mica */
  --card-2:rgba(246,246,246,.5);        /* secondary card / informational InfoBar */
  --card-stroke:rgba(0,0,0,.0578);      /* #E5E5E5 equivalent */
  --divider:rgba(0,0,0,.0803);
  --subtle-hover:rgba(0,0,0,.0373);
  --subtle-press:rgba(0,0,0,.0241);
  /* controls */
  --ctl:rgba(255,255,255,.7);  --ctl-hover:rgba(249,249,249,.5);  --ctl-press:rgba(249,249,249,.3);
  --ctl-stroke:rgba(0,0,0,.0578);  --ctl-stroke-bottom:rgba(0,0,0,.1622);
  --ctl-strong:rgba(0,0,0,.6063);   /* toggle/checkbox off outline, TextBox focus-less bottom */
  /* accent (brand-owned; must keep >=4.5:1 with white and stay blue-family) */
  --acc-light3:#D9E8F3; --acc-light2:#B3D0E6; --acc-light1:#6E9DC2;
  --acc:#2A5C82;            /* AccentFillColorDefault (= Dark1 in light theme), 7.1:1 vs white */
  --acc-hover:rgba(42,92,130,.9); --acc-press:rgba(42,92,130,.8);
  --acc-text:#1E4767;       /* AccentTextFillColorPrimary (= Dark2), links */
  /* status (Fluent system colours, untouched) */
  --ok:#0F7B0F;   --ok-bg:#DFF6DD;
  --warn:#9D5D00; --warn-bg:#FFF4CE;
  --err:#C42B1C;  --err-bg:#FDE7E9;
  --info-bg:#F6F6F6;        /* informational InfoBar uses accent glyph */
  /* identity only (never status, never on a control) */
  --brand-red:#C8313B;      /* brand designer may tune; keep out of status contexts */
  /* radii & elevation */
  --r-ctl:4px; --r-ovl:8px;
  --sh-flyout:0 0 2px rgba(0,0,0,.12),0 8px 16px rgba(0,0,0,.14);
  --sh-dialog:0 2px 21px rgba(0,0,0,.1474),0 32px 64px rgba(0,0,0,.1876);
  --sh-window:0 0 0 1px rgba(0,0,0,.10),0 2px 21px rgba(0,0,0,.12),0 32px 64px rgba(0,0,0,.18);
  --smoke:rgba(0,0,0,.30);
}
```
Google Fonts link: `Open+Sans:wght@400;600` + `Noto+Sans+KR:wght@400;600` + `JetBrains+Mono:wght@400;500`.
Weights: 400 and 600 only. No 300, no 700. No letter-spacing on Hangul.

## 2. Type ramp (Fluent 2 WinUI)

| Style | Size/line | Weight | Use |
|---|---|---|---|
| Caption | 12/16 | 400 | title bar text, card descriptions, timestamps, clock |
| Body | 14/20 | 400 | default text, buttons, list rows |
| Body Strong | 14/20 | 600 | section headers, card headers that need emphasis, InfoBar title |
| Body Large | 18/24 | 400 | rarely; tray flyout big status only if needed |
| Subtitle | 20/28 | 600 | ContentDialog title, installer side-panel wordmark |
| Title | 28/36 | 600 | page title in windows |
| Title Large | 40/52 | 600 | pairing code (with `font-variant-numeric:tabular-nums; letter-spacing:.06em`) |
| Display | 68/92 | 600 | not used in these screens; reserved for brand art (e.g. "00") |

Card header = Body (400); card description = Caption in `--t2`. Section headers are
sentence case Body Strong in `--t1`, never uppercase, never mono.

## 3. Spacing

- Page margins: 36px horizontal in windows ≥ 640px wide; 24px in narrower windows, dialogs, flyouts.
- Top: 20–24px from title bar bottom to page title.
- SettingsCard stack gap: 4px. Section header: 24px above, 8px below (first one: 20 above).
- Button groups: 8px gap. Icon→text in list rows: 12px. Icon→text in SettingsCard: 20px (icon 20).
- Text block rhythm: title→description 4px; paragraph→control 12–16px.
- Everything snaps to a 4px grid.

## 4. Components (CSS-ready)

**Window frame.** `border-radius:8px; box-shadow:var(--sh-window); background:var(--mica); overflow:hidden`.
Content is extended into the title bar (single Mica surface, no separate bar colour).

**Title bar.** Height 32. App icon 16×16 at x=16, vertically centred. Title text Caption
12/16 `--t1`, x=48. Inactive window: text and glyphs `--t2`. Drag region is empty space.
Caption buttons at top-right, each 46×32, no radius (close button's top-right follows
the window's 8px radius via the window clip). Glyph 10×10, 1px stroke, `--t1`.
Hover: `--subtle-hover`. Press: `--subtle-press`. Close hover: `#C42B1C` fill, glyph `#FFF`;
close press `rgba(196,43,28,.9)`. Fixed-size windows (installer, Host window) show
maximize **disabled**: glyph at opacity .3614, no hover.
```html
<svg width="10" height="10" viewBox="0 0 10 10" aria-hidden="true"><path d="M0 5.5h10" stroke="currentColor"/></svg><!-- minimize -->
<svg width="10" height="10" viewBox="0 0 10 10" aria-hidden="true"><rect x=".5" y=".5" width="9" height="9" rx="1.5" fill="none" stroke="currentColor"/></svg><!-- maximize -->
<svg width="10" height="10" viewBox="0 0 10 10" aria-hidden="true"><path d="M2.5.5h5a2 2 0 0 1 2 2v5M.5 2.5h7v7h-7z" fill="none" stroke="currentColor"/></svg><!-- restore -->
<svg width="10" height="10" viewBox="0 0 10 10" aria-hidden="true"><path d="M.5.5l9 9M9.5.5l-9 9" stroke="currentColor"/></svg><!-- close -->
```

**NavigationView.** Not used in these three screens (fixed small windows, one page each).
For a later Settings window: Left pane 320px expanded / 48px compact on Mica; item 36h,
radius 4, margin 4px 4px; selected item fill `--subtle-hover` + 3×16 accent pill at x=0
(radius 1.5); content area is a `--layer` panel with 1px `--card-stroke` and top-left radius 8.

**SettingsCard.** `min-height:68px; padding:16px; border-radius:4px; background:var(--card);
border:1px solid var(--card-stroke)`; no shadow. Row: icon 20px (`--t1`, 1px-stroke line icon)
→ 20px → header (Body) over description (Caption `--t2`) flex:1 → 24px → action, right
aligned, vertically centred. Hover `--ctl-hover`. Clickable cards end with a 12px chevron
(`--t2`). Compact variant allowed: min-height 56, padding 10px 16px (only when §5 says so).
**SettingsExpander.** Same header as a card + 12px chevron-down in a 32×32 subtle button;
expanded children are 48h rows indented to x=58, separated by 1px `--divider`, background
`--card-2`; outer radius 4 continues around the group.

**Button (standard).** `height:32px; min-width:120px` in dialogs/footers (auto elsewhere);
`padding:5px 11px 6px; border-radius:4px; font:400 14px/20px var(--font); color:var(--t1);
background:var(--ctl); border:1px solid var(--ctl-stroke); border-bottom-color:var(--ctl-stroke-bottom)`.
Hover `--ctl-hover`; pressed `--ctl-press` with text `--t2`. Icon buttons: 16px glyph, 8px gap.
**Button (accent).** Same metrics; `background:var(--acc); color:#FFF; border:1px solid
rgba(255,255,255,.08); border-bottom-color:rgba(0,0,0,.40)`. Hover `--acc-hover`, pressed
`--acc-press` with text `rgba(255,255,255,.7)`. **One accent button per surface.**
**Subtle button** (footer gear, ⋯ more): 32×32 or text, transparent, hover `--subtle-hover`, radius 4.
**HyperlinkButton.** Text `--acc-text`, no underline, padding 5px 11px, radius 4, hover
`--subtle-hover`. Inline hyperlinks (within text) are underlined.

**UAC shield on accent button.** 16px glyph left of label, 8px gap. Unique clip id per use.
```html
<svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true"><defs><clipPath id="uac1"><path d="M8 1.2 2.6 3.1v4.1c0 3.3 2.2 6.2 5.4 7.6 3.2-1.4 5.4-4.3 5.4-7.6V3.1z"/></clipPath></defs><g clip-path="url(#uac1)"><path d="M0 0h8v8H0z" fill="#3B8EEA"/><path d="M8 0h8v8H8zM0 8h8v8H0z" fill="#FFC83D"/><path d="M8 8h8v8H8z" fill="#3B8EEA"/></g><path d="M8 1.2 2.6 3.1v4.1c0 3.3 2.2 6.2 5.4 7.6 3.2-1.4 5.4-4.3 5.4-7.6V3.1z" fill="none" stroke="#FFF" stroke-opacity=".9"/></svg>
```

**ToggleSwitch.** Track 40×20, radius 10. Off: `background:rgba(0,0,0,.0241); border:1px
solid var(--ctl-strong)`; knob 12×12 `--t2` at left 4px. On: `background:var(--acc)`, no
border; knob 12×12 #FFF at right 4px. Hover: knob 14×14. Disabled: outline/knob `--tdis`.
State text ("켬"/"끔", Body `--t1`) sits **left** of the track, 12px gap (Windows Settings layout).

**CheckBox.** Box 20×20, radius 4. Off: `background:rgba(0,0,0,.0241); border:1px solid
var(--ctl-strong)`. Checked: `--acc` fill, no border, white check `M4.5 10.5l3.5 3.5 7.5-7.5`
(stroke 1.5, in 20-box coordinates). Label Body, 8px gap, row min-height 32. Never use the
browser's native checkbox or `accent-color`.

**TextBox.** `height:32px; padding:5px 11px 6px; border-radius:4px; background:var(--ctl);
border:1px solid var(--ctl-stroke); border-bottom:1px solid var(--ctl-strong)`. Focused:
background #FFF, bottom border 2px `--acc` (inner, so height stays 32). Header label above:
Body, 8px gap. Placeholder `--t3`.

**ProgressRing.** Indeterminate: 32px (16px small), arc stroke 4 (2 small) `--acc`, round
caps, no track; draw as a 270° arc SVG. Determinate adds track `rgba(0,0,0,.0803)`.
**ProgressBar.** Track 1px line `--ctl-strong` centred; indicator 3px tall, radius 1.5, `--acc`.
Paused indicator `--warn`, error `--err`.

**InfoBar.** `border-radius:4px; border:1px solid var(--card-stroke); min-height:48px;
padding:14px 16px; display:flex; gap:12px`. Severity glyph: 16px filled circle with white
mark (info "i" on `--acc`, success check on `--ok`, caution "!" on `--warn`, critical "×"
on `--err`), aligned to the first text line. Title Body Strong then message Body on the same
line (wraps under title when long). Optional action: standard Button 32h after the message.
Optional close: 32×32 subtle button with 10px close glyph, top-right. Backgrounds:
informational `--info-bg`, success `--ok-bg`, warning `--warn-bg`, error `--err-bg`.

**ContentDialog.** Width 448 here (min 320, max 548), `border-radius:8px; box-shadow:var(--sh-dialog);
border:1px solid rgba(117,117,117,.4)`. Content area: background #FFF, padding 24.
Title Subtitle 20/28 600, 12px below it. Footer: background #F3F3F3, `border-top:1px solid
var(--card-stroke)`, padding 24, buttons fill the width in equal columns with 8px gaps, order
**Primary | Secondary | Close** left→right; the DefaultButton (here Primary) is accent.
Smoke layer `--smoke` covers the client area below the title bar; caption buttons stay
undimmed. Dialog centred in the client area.

**Taskbar (Windows 11).** Height 48, full width, `background:rgba(238,238,238,.86);
backdrop-filter:blur(40px) saturate(150%); border-top:1px solid rgba(0,0,0,.0578)`.
Centre group: cells 40×40, radius 4, 24px icons, 4px gap: Start (generic 4-pane glyph in
#0067C0), Search, Task view, File Explorer (generic folder), Terminal (generic `>_`).
Running indicator: 6×3 pill `#8A8A8A`; active app: 16×3 `--acc`, cell fill `rgba(255,255,255,.7)`
with 1px `rgba(0,0,0,.06)`. No third-party logos. Right group (right→left): show-desktop
sliver 8px; bell 32×40; clock two lines Caption right-aligned ("오후 3:42", "2026-12-20"),
padding 0 8; quick-settings cluster (Wi-Fi, volume, battery, 16px) as one 84×40 hover pill;
pinned tray icons 28×40 each; overflow chevron-up 28×40. Tray icon of the open flyout gets
`--subtle-hover`-like fill `rgba(255,255,255,.7)` radius 4.

**Tray flyout.** Width 360, radius 8, `background:rgba(252,252,252,.85);
backdrop-filter:blur(30px) saturate(125%); border:1px solid rgba(0,0,0,.0578);
box-shadow:var(--sh-flyout)`. Anchored 12px above the taskbar, right edge 12px from screen
edge. Body padding 16; footer strip 48h, `background:rgba(0,0,0,.0241); border-top:1px
solid var(--card-stroke)`, padding 0 8 0 16, bottom radii 8. Rows inside use `--card`
cards (radius 4) or 40h list rows (radius 4 hover).

**Icons.** Inline SVG line icons on a 16px grid (20px in SettingsCards), stroke 1px
(1.25 at 20px), round caps/joins, `currentColor` = `--t1`. Geometric, Segoe Fluent-like.
Status glyphs are the only filled icons. Never emoji, never text characters (✕ — ✓).

## 5. Screens

All three frames use `--wall` as the desktop. Copy is Korean, Body text unless noted.

### Win-1-Install (frame 860×640)
Window 844×624 at (8,8): wallpaper shows only as an 8px edge. Fixed size.
Title bar 32: icon + "win:rei Host 설치"; minimize, maximize (disabled), close.

| Region | Rect (window coords) | Content |
|---|---|---|
| Brand panel | x0–264, y32–624 | Identity slot A (§6). Bottom-anchored at padding 24: "이 PC" Caption `--t2`, "lab-pc" Body Strong, then 4 rows Caption with 12px `--ok` check glyphs: Windows 11 Pro · x64 / PowerShell 7.4 / Git 2.47 / 원격 데스크톱 사용 가능. Right edge 1px `--card-stroke`. Bottom-left radius 8. |
| Content | x264–844, y32–560, padding 24 top, 36 sides | Title 28 "lab-pc 준비" (y56). Section header "변경 4개" Body Strong at +20, then 4 SettingsCards (width 508, min-height 68, gap 4). Section header "선택" (+24), then the RDP card. |
| Footer | x264–844, y560–624 | No band colour, 1px `--divider` top. Left: Caption `--t2` "관리자 승인 1회 · 제거하면 모두 되돌립니다". Right: "취소" (standard, 120w) + "설치" (accent, 120w, UAC shield). 8px gap, 36px right padding, vertically centred. **설치 = accent + default.** |

Cards (icon · header · description · right-side status in Body `--t2`):
1. server · OpenSSH 서버 · Windows 선택적 기능 · "설치"
2. arrows-swap · SFTP · 파일 전송 · "켜기"
3. shield-outline · 방화벽 규칙 · 개인 네트워크에서만 허용 · "추가"
4. window · 데스크톱 도우미 · 로그인할 때 시작, 창 캡처용 · "등록"
5. (선택) remote-desktop · 원격 데스크톱 (RDP 호스트) · Mac의 Windows App으로 보기 · ToggleSwitch "끔".
   Home edition: card disabled (`--tdis`), description "Windows Home에서는 사용할 수 없음", toggle disabled.

Run states for the same cards (for later frames, not this artboard): status text replaced by
ProgressRing 16 + "진행 중", success glyph + "완료", critical glyph + "실패" with a
HyperlinkButton "자세히"; footer becomes ProgressBar + "취소". Never show a check before the step is verified.

Vertical budget: 56 title → 92; header 112–132; cards 140–424; header 448–468; RDP 476–544; footer 560.

### Win-2-Pair (frame 1160×640)
Two instances of the same fixed Host window, 556×600, at (16,20) and (588,20): left = state
"코드 표시", right = state "승인 요청" with ContentDialog. Both rendered active. No annotations
on the wallpaper; the content makes the sequence obvious.
Title bar 32: icon + "win:rei"; minimize, maximize (disabled), close. Page margins 24.

| Region | Rect (window coords) | Content |
|---|---|---|
| Page header | y52–108 | Title 28 "lab-pc". Under it (4px) Caption `--t2`: 12px `--ok` dot glyph + "사용 가능 · Windows 11 Pro · x64". Right-aligned at title baseline row: standard Button with pause glyph "일시 중지". |
| Pairing card | x24–532, y128–360 | Card, radius 8 (hero card), padding 24. Left column (flex): Body Strong "페어링 코드"; Title Large "481 207" (tabular); ProgressBar 200w at 70% + Caption `--t2` "4:12 남음" (8px gap); Body `--t2` "Mac에서 lab-pc를 고르고 이 코드를 입력하세요." Right column 148w full card height: identity slot B, separated by nothing but the art's own seam. |
| Card actions | y372–404, right-aligned | HyperlinkButton "새 코드" + standard Button "취소". |
| Paired Macs | y428–524 | Section header "연결된 Mac"; SettingsCard: laptop icon · "work-mac" · "마지막 연결 오늘 14:05" · subtle ⋯ button (menu: 이름 보기, 연결 해제). |

Right instance: identical, except the pairing card left column shows ProgressRing 32 + Body
Strong "studio-mac 확인 중" + Caption `--t2` "이 PC에서 승인하세요"; card actions show only "취소".
Smoke over y32–600. ContentDialog 448×~440 centred (x54, y≈96):
- Title: "studio-mac을 연결할까요?"
- Body `--t2`: "Mac에 표시된 문구와 같은지 확인하세요." (8px)
- Phrase box: 56h, `--card-2` + 1px `--card-stroke`, radius 4, centred `--mono` 20/28 500 "BLUE-FERN-42", letter-spacing .04em. (16px)
- Body Strong "허용되는 권한" (8px), then three 20h rows, 16px icons, 12px gap, 8px apart:
  terminal · "dev 계정 권한으로 모든 명령 실행" / folder-arrow · "파일 전송과 창 캡처" / shield-slash · "관리자 권한 없음". (16px)
- InfoBar warning, no close: title "샌드박스가 아닙니다", message "작업 폴더 밖에서도 명령이 실행될 수 있습니다."
- Footer: **"연결 허용" Primary, accent, default** | "거절" Close (standard). Equal halves.

### Win-3-Tray (frame 900×640)
Wallpaper y0–592, taskbar y592–640 (§4). win:rei tray icon at x676–704 shown in its open
state. Two flyouts, bottoms aligned at y580: **normal** x528–888 (anchored to the icon),
**paused** x144–504. Flyouts carry their own state; no labels on the wallpaper.

Normal flyout (top→bottom, padding 16):
- Header 40: app icon 24 · "win:rei" Body Strong over Caption `--t2` "lab-pc"; right: 12px `--ok` glyph + Caption "사용 가능". Identity slot C.
- Section "실행 중" (Body Strong, 16 above / 8 below): Card 60h: "dotnet test" Body over Caption `--t2` "studio-mac · winrei-demo · 0:42"; right ProgressRing 16.
- Section "연결된 Mac": two 40h rows, laptop 16 + name, right Caption `--t2`: studio-mac "작업 1" / work-mac "대기".
- 16px, then full-width standard Button, pause glyph, "일시 중지".
- Footer 48: left subtle text button "창 열기"; right subtle 32×32 gear (설정).

Paused flyout:
- Header: same, right: 12px `--warn` pause-circle glyph + Caption "일시 중지됨 · 15:20부터".
- InfoBar warning (no close): title "새 작업 차단", message "명령·전송·캡처를 받지 않습니다."
- Two 32h fact rows, 16px icons, Body: play-circle · "실행 중인 앱과 빌드는 계속됩니다" / lock · "다시 시작은 이 PC에서만 가능".
- Section "실행 중": the same dotnet test card, Caption reads "studio-mac · 계속 실행 중 · 3:10".
- Full-width **accent** Button, play glyph, "다시 시작" (the only accent; Pause in normal state is standard).
- Footer identical.
Tray icon variants (spec for brand): normal = monochrome `--t1` glyph with brand red point; paused =
same glyph, red point removed, 7px `--warn` pause badge bottom-right; not-responding = glyph at `--t2` with critical badge.

## 6. Identity slots (where the brand designer's Rei work goes)

| Slot | Size | Rules |
|---|---|---|
| App icon | 16 (title bar, tray), 24 (flyout), 48 (installer panel) | Win11-style icon: soft plate, light top light, 1px inner stroke. The 零/00 mark with the red "eye" point lives here and is the most repeated tell. Tray 16px variant monochrome + red point. |
| A · Installer brand panel | 264×592 | Most freedom: white plug-suit-like panels, ice-blue and dark seams, large "00"/零, condensed serif title card ("win:rei Host"), one red point. Text in the panel still ≥4.5:1. Fluent controls never sit on it. |
| B · Pairing card art | 148×232 inside the hero card | Monogram/seam composition; quieter than A; no text needed. |
| C · Flyout header | 360×40 | App icon + wordmark only; optional hairline ice seam under the header. |
| Accent colour | `--acc*` ramp | Ice-steel blue family drives toggles, checkbox, accent button, links, progress. Red never becomes the accent. |
| Desktop wallpaper | full frame | Pale ice gradient or brand art at low contrast; windows must stay dominant. |
| Empty / ready states | inside cards | e.g. "연결된 Mac 없음" card with a small 00 mark. |

Red rule: `--brand-red` appears only inside drawn identity art (icon, panels) as a point ≤ 8px
(icon) or one accent stroke (panels). Never as a status dot, never in text, never on buttons,
never next to an error InfoBar.

## 7. Native tells checklist (all must be true)

- [ ] Window background is Mica grey (`--mica`), cards are lighter than it, cards have a 1px stroke and **no shadow**.
- [ ] Title bar 32px, 16px icon at x16, 12px title, three 46×32 caption buttons with 10px SVG glyphs; disabled maximize on fixed windows; red close hover.
- [ ] Controls are 32px tall, radius 4; overlays (window, dialog, flyout, hero card) radius 8.
- [ ] Standard buttons show the darker bottom stroke; accent button uses the accent fill with white text; exactly one accent per surface.
- [ ] ToggleSwitch 40×20 with "켬/끔" text on its left; CheckBox 20×20 radius 4; both custom-drawn.
- [ ] Section headers sentence case Body Strong; descriptions Caption `--t2`; weights only 400/600.
- [ ] ContentDialog: white content, #F3F3F3 footer with top stroke, equal-width buttons, primary on the left, smoke behind.
- [ ] InfoBar uses Fluent severity colours and filled circle glyphs.
- [ ] Tray flyout is acrylic, 360 wide, 12px above a 48px taskbar, with a darker footer strip.
- [ ] UAC shield on the elevating button.
- [ ] Icons are thin geometric line SVGs, consistent 16/20px grid.

## 8. Common mistakes (seen in v1/v2 or typical of web mockups)

- White window body, or ice-blue tinted so strongly it reads as a website. Tint Mica by ≤ 4%.
- 36–40px buttons, 8px+ radius, pill shapes, dark near-black primary buttons (macOS/web look).
- Uppercase letter-spaced mono labels ("SETUP · LAB-PC"); Windows never does this.
- Caption buttons made from "—" / "✕" characters, 44px wide, 36px tall; no maximize button.
- Card lists drawn as bare rows with bottom borders (iOS/macOS list) instead of SettingsCards.
- Drop shadows on cards; heavy shadows on buttons; inner glows.
- macOS dialog habits: right-aligned compact buttons, cancel left of OK, sheets from the top.
- Using `--brand-red` for warnings or live dots (clashes with Fluent critical red and v2 confusion).
- Fluent icons replaced by emoji, Material icons (filled, 24px) or text glyphs.
- 700 weight, Inter (too geometric/narrow for Segoe), negative tracking on Korean.
- Several accent buttons, or accent used for links and fills of non-interactive decoration.
- Status shown only by colour; always pair glyph + text (pause, ready, not responding).
- Showing "완료"/check before verification (CON-02, PKG-02 require evidence first).
