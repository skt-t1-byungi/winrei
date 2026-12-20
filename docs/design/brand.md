# win:rei — Style C identity (plugsuit white). Logo, icon set, ornaments, hierarchy

The owner chose Style C: pure white, ink hairlines as structure, a seam with one 45° jog, condensed
serif headings and numerals, pale-blue panels, a diagonal hatch for 보류/잠김, ink control accent and
a single red point. The palette is unchanged. Board: `project/C-Identity.dc.html` (generator
the design workspace). The brand-v10 symbol stays; this file refines it for C and overrides v10/v11
where they differ.

## 1. Logo — pick: **A 네 장의 판 · 실선** (refined final mark)
Why: it keeps the confirmed four-pane symbol (continuity, recognition) and speaks C's language:
ink hairline panes on white, pale-blue fills, and the fourth pane as the only red.
B (lifted pane with a dashed slot) has more motion but is busy at 16px. C (a window crossed by
the seam) is C-native but strays from the confirmed symbol and reads like a card at 16px.

**Construction (100 grid):** panes 42, gap 8, radius 12; three panes stroked ink `#1E2A3A` 3u (inset
1.5u so the outer edge stays at 42) with fills white / `#E6F0FA` / `#A9CBEA`; the fourth pane is a
flat red `#E0394B` fill with no stroke. In-app (calm) the fourth pane is white with the same ink
stroke, so red appears only in the app icon and for "needs you".

```html
<!-- brand mark -->
<svg role="img" aria-label="win:rei" viewBox="0 0 100 100" width="64" height="64"><path d="M16 5.5H34A10.5 10.5 0 0 1 44.5 16V34A10.5 10.5 0 0 1 34 44.5H16A10.5 10.5 0 0 1 5.5 34V16A10.5 10.5 0 0 1 16 5.5Z" fill="#FFFFFF" stroke="#1E2A3A" stroke-width="3"/><path d="M66 5.5H84A10.5 10.5 0 0 1 94.5 16V34A10.5 10.5 0 0 1 84 44.5H66A10.5 10.5 0 0 1 55.5 34V16A10.5 10.5 0 0 1 66 5.5Z" fill="#E6F0FA" stroke="#1E2A3A" stroke-width="3"/><path d="M16 55.5H34A10.5 10.5 0 0 1 44.5 66V84A10.5 10.5 0 0 1 34 94.5H16A10.5 10.5 0 0 1 5.5 84V66A10.5 10.5 0 0 1 16 55.5Z" fill="#A9CBEA" stroke="#1E2A3A" stroke-width="3"/><path d="M66 54H84A12 12 0 0 1 96 66V84A12 12 0 0 1 84 96H66A12 12 0 0 1 54 84V66A12 12 0 0 1 66 54Z" fill="#E0394B"/></svg>
<!-- in-app calm mark (no red) -->
<svg aria-hidden="true" viewBox="0 0 100 100" width="20" height="20"><path d="M16 5.5H34A10.5 10.5 0 0 1 44.5 16V34A10.5 10.5 0 0 1 34 44.5H16A10.5 10.5 0 0 1 5.5 34V16A10.5 10.5 0 0 1 16 5.5Z" fill="#FFFFFF" stroke="#1E2A3A" stroke-width="3"/><path d="M66 5.5H84A10.5 10.5 0 0 1 94.5 16V34A10.5 10.5 0 0 1 84 44.5H66A10.5 10.5 0 0 1 55.5 34V16A10.5 10.5 0 0 1 66 5.5Z" fill="#E6F0FA" stroke="#1E2A3A" stroke-width="3"/><path d="M16 55.5H34A10.5 10.5 0 0 1 44.5 66V84A10.5 10.5 0 0 1 34 94.5H16A10.5 10.5 0 0 1 5.5 84V66A10.5 10.5 0 0 1 16 55.5Z" fill="#A9CBEA" stroke="#1E2A3A" stroke-width="3"/><path d="M66 55.5H84A10.5 10.5 0 0 1 94.5 66V84A10.5 10.5 0 0 1 84 94.5H66A10.5 10.5 0 0 1 55.5 84V66A10.5 10.5 0 0 1 66 55.5Z" fill="#FFFFFF" stroke="#1E2A3A" stroke-width="3"/></svg>
```
macOS app icon (white plate, 22 % ink hairline, soft ink shadow; 64px = same element):
```html
<svg role="img" aria-label="win:rei" viewBox="0 0 1024 1024" width="128" height="128"><defs><filter id="wrCS" x="-20%" y="-20%" width="140%" height="140%"><feDropShadow dx="0" dy="8" stdDeviation="12" flood-color="#1E2A3A" flood-opacity=".14"/></filter></defs><rect x="100" y="100" width="824" height="824" rx="185" fill="#FFFFFF" filter="url(#wrCS)"/><rect x="102" y="102" width="820" height="820" rx="183" fill="none" stroke="#1E2A3A" stroke-opacity=".22" stroke-width="4"/><g transform="translate(222 222) scale(5.8)"><path d="M16 5.5H34A10.5 10.5 0 0 1 44.5 16V34A10.5 10.5 0 0 1 34 44.5H16A10.5 10.5 0 0 1 5.5 34V16A10.5 10.5 0 0 1 16 5.5Z" fill="#FFFFFF" stroke="#1E2A3A" stroke-width="3"/><path d="M66 5.5H84A10.5 10.5 0 0 1 94.5 16V34A10.5 10.5 0 0 1 84 44.5H66A10.5 10.5 0 0 1 55.5 34V16A10.5 10.5 0 0 1 66 5.5Z" fill="#E6F0FA" stroke="#1E2A3A" stroke-width="3"/><path d="M16 55.5H34A10.5 10.5 0 0 1 44.5 66V84A10.5 10.5 0 0 1 34 94.5H16A10.5 10.5 0 0 1 5.5 84V66A10.5 10.5 0 0 1 16 55.5Z" fill="#A9CBEA" stroke="#1E2A3A" stroke-width="3"/><path d="M66 54H84A12 12 0 0 1 96 66V84A12 12 0 0 1 84 96H66A12 12 0 0 1 54 84V66A12 12 0 0 1 66 54Z" fill="#E0394B"/></g></svg>
```
Windows app icon (plateless, Fluent-style):
```html
<svg role="img" aria-label="win:rei" viewBox="0 0 100 100" width="64" height="64"><path d="M16 5.5H34A10.5 10.5 0 0 1 44.5 16V34A10.5 10.5 0 0 1 34 44.5H16A10.5 10.5 0 0 1 5.5 34V16A10.5 10.5 0 0 1 16 5.5Z" fill="#FFFFFF" stroke="#1E2A3A" stroke-width="3"/><path d="M66 5.5H84A10.5 10.5 0 0 1 94.5 16V34A10.5 10.5 0 0 1 84 44.5H66A10.5 10.5 0 0 1 55.5 34V16A10.5 10.5 0 0 1 66 5.5Z" fill="#E6F0FA" stroke="#1E2A3A" stroke-width="3"/><path d="M16 55.5H34A10.5 10.5 0 0 1 44.5 66V84A10.5 10.5 0 0 1 34 94.5H16A10.5 10.5 0 0 1 5.5 84V66A10.5 10.5 0 0 1 16 55.5Z" fill="#A9CBEA" stroke="#1E2A3A" stroke-width="3"/><path d="M66 54H84A12 12 0 0 1 96 66V84A12 12 0 0 1 84 96H66A12 12 0 0 1 54 84V66A12 12 0 0 1 66 54Z" fill="#E0394B"/></svg>
```

**16px template glyph** (16 grid, 1px hairline on .5 coordinates; `currentColor`, black or white bar):
four hairline panes; only the fourth changes.
| State | SVG |
|---|---|
| 평소 | `<svg aria-hidden="true" viewBox="0 0 16 16" width="16" height="16"><path d="M2.9 1.5H5.1A1.4 1.4 0 0 1 6.5 2.9V5.1A1.4 1.4 0 0 1 5.1 6.5H2.9A1.4 1.4 0 0 1 1.5 5.1V2.9A1.4 1.4 0 0 1 2.9 1.5Z" fill="none" stroke="currentColor" stroke-width="1"/><path d="M10.9 1.5H13.1A1.4 1.4 0 0 1 14.5 2.9V5.1A1.4 1.4 0 0 1 13.1 6.5H10.9A1.4 1.4 0 0 1 9.5 5.1V2.9A1.4 1.4 0 0 1 10.9 1.5Z" fill="none" stroke="currentColor" stroke-width="1"/><path d="M2.9 9.5H5.1A1.4 1.4 0 0 1 6.5 10.9V13.1A1.4 1.4 0 0 1 5.1 14.5H2.9A1.4 1.4 0 0 1 1.5 13.1V10.9A1.4 1.4 0 0 1 2.9 9.5Z" fill="none" stroke="currentColor" stroke-width="1"/><path d="M10.9 9.5H13.1A1.4 1.4 0 0 1 14.5 10.9V13.1A1.4 1.4 0 0 1 13.1 14.5H10.9A1.4 1.4 0 0 1 9.5 13.1V10.9A1.4 1.4 0 0 1 10.9 9.5Z" fill="none" stroke="currentColor" stroke-width="1"/></svg>` |
| 실행 중 | `<svg aria-hidden="true" viewBox="0 0 16 16" width="16" height="16"><path d="M2.9 1.5H5.1A1.4 1.4 0 0 1 6.5 2.9V5.1A1.4 1.4 0 0 1 5.1 6.5H2.9A1.4 1.4 0 0 1 1.5 5.1V2.9A1.4 1.4 0 0 1 2.9 1.5Z" fill="none" stroke="currentColor" stroke-width="1"/><path d="M10.9 1.5H13.1A1.4 1.4 0 0 1 14.5 2.9V5.1A1.4 1.4 0 0 1 13.1 6.5H10.9A1.4 1.4 0 0 1 9.5 5.1V2.9A1.4 1.4 0 0 1 10.9 1.5Z" fill="none" stroke="currentColor" stroke-width="1"/><path d="M2.9 9.5H5.1A1.4 1.4 0 0 1 6.5 10.9V13.1A1.4 1.4 0 0 1 5.1 14.5H2.9A1.4 1.4 0 0 1 1.5 13.1V10.9A1.4 1.4 0 0 1 2.9 9.5Z" fill="none" stroke="currentColor" stroke-width="1"/><path d="M12 9.75A2.25 2.25 0 1 1 9.75 12" fill="none" stroke="currentColor" stroke-width="1.25" stroke-linecap="round"/></svg>` |
| 주의 (ATTN: needs a human step, ink dot) | `<svg aria-hidden="true" viewBox="0 0 16 16" width="16" height="16"><path d="M2.9 1.5H5.1A1.4 1.4 0 0 1 6.5 2.9V5.1A1.4 1.4 0 0 1 5.1 6.5H2.9A1.4 1.4 0 0 1 1.5 5.1V2.9A1.4 1.4 0 0 1 2.9 1.5Z" fill="none" stroke="currentColor" stroke-width="1"/><path d="M10.9 1.5H13.1A1.4 1.4 0 0 1 14.5 2.9V5.1A1.4 1.4 0 0 1 13.1 6.5H10.9A1.4 1.4 0 0 1 9.5 5.1V2.9A1.4 1.4 0 0 1 10.9 1.5Z" fill="none" stroke="currentColor" stroke-width="1"/><path d="M2.9 9.5H5.1A1.4 1.4 0 0 1 6.5 10.9V13.1A1.4 1.4 0 0 1 5.1 14.5H2.9A1.4 1.4 0 0 1 1.5 13.1V10.9A1.4 1.4 0 0 1 2.9 9.5Z" fill="none" stroke="currentColor" stroke-width="1"/><path d="M10.9 9.5H13.1A1.4 1.4 0 0 1 14.5 10.9V13.1A1.4 1.4 0 0 1 13.1 14.5H10.9A1.4 1.4 0 0 1 9.5 13.1V10.9A1.4 1.4 0 0 1 10.9 9.5Z" fill="none" stroke="currentColor" stroke-width="1"/><circle cx="12" cy="12" r="1.25" fill="currentColor"/></svg>` |
| 멈춤 (STOP only; non-template; dark bar `#FF5A68`) | `<svg aria-hidden="true" viewBox="0 0 16 16" width="16" height="16"><path d="M2.9 1.5H5.1A1.4 1.4 0 0 1 6.5 2.9V5.1A1.4 1.4 0 0 1 5.1 6.5H2.9A1.4 1.4 0 0 1 1.5 5.1V2.9A1.4 1.4 0 0 1 2.9 1.5Z" fill="none" stroke="currentColor" stroke-width="1"/><path d="M10.9 1.5H13.1A1.4 1.4 0 0 1 14.5 2.9V5.1A1.4 1.4 0 0 1 13.1 6.5H10.9A1.4 1.4 0 0 1 9.5 5.1V2.9A1.4 1.4 0 0 1 10.9 1.5Z" fill="none" stroke="currentColor" stroke-width="1"/><path d="M2.9 9.5H5.1A1.4 1.4 0 0 1 6.5 10.9V13.1A1.4 1.4 0 0 1 5.1 14.5H2.9A1.4 1.4 0 0 1 1.5 13.1V10.9A1.4 1.4 0 0 1 2.9 9.5Z" fill="none" stroke="currentColor" stroke-width="1"/><path d="M10.6 9H13.4A1.6 1.6 0 0 1 15 10.6V13.4A1.6 1.6 0 0 1 13.4 15H10.6A1.6 1.6 0 0 1 9 13.4V10.6A1.6 1.6 0 0 1 10.6 9Z" fill="#E0394B"/></svg>` |
| 일시 중지 | `<svg aria-hidden="true" viewBox="0 0 16 16" width="16" height="16"><path d="M2.9 1.5H5.1A1.4 1.4 0 0 1 6.5 2.9V5.1A1.4 1.4 0 0 1 5.1 6.5H2.9A1.4 1.4 0 0 1 1.5 5.1V2.9A1.4 1.4 0 0 1 2.9 1.5Z" fill="none" stroke="currentColor" stroke-width="1"/><path d="M10.9 1.5H13.1A1.4 1.4 0 0 1 14.5 2.9V5.1A1.4 1.4 0 0 1 13.1 6.5H10.9A1.4 1.4 0 0 1 9.5 5.1V2.9A1.4 1.4 0 0 1 10.9 1.5Z" fill="none" stroke="currentColor" stroke-width="1"/><path d="M2.9 9.5H5.1A1.4 1.4 0 0 1 6.5 10.9V13.1A1.4 1.4 0 0 1 5.1 14.5H2.9A1.4 1.4 0 0 1 1.5 13.1V10.9A1.4 1.4 0 0 1 2.9 9.5Z" fill="none" stroke="currentColor" stroke-width="1"/><path d="M10.5 9.5V14.5M13.5 9.5V14.5" stroke="currentColor" stroke-width="1.25" stroke-linecap="round"/></svg>` |
Unpair pending = fourth pane omitted. Offline = calm at `opacity=".4"`.

**Wordmark.** Both faces are used, by level.
- **Serif (brand, level 1):** Noto Serif KR 900, `scaleX(.9)`, for the onboarding hero, the about
  window and Main. Colon = two flat rounded squares, `#6FA3D6` over red. At 20px and up only.
- **Sans (UI chrome, levels 2–4):** Inter 650, for menu/popover headers and title bars (13–17px).
  The colon is `#6FA3D6` over ink (no red).
```html
<span role="img" aria-label="win:rei" style="display:inline-flex;align-items:baseline;white-space:nowrap;font-family:'Noto Serif KR',serif;font-weight:900;font-size:30px;line-height:1;letter-spacing:-.01em;color:#1E2A3A;transform:scaleX(.9);transform-origin:0 50%">win<svg aria-hidden="true" viewBox="0 0 9 22" style="width:.2em;height:.52em;margin:0 .08em 0 .1em;overflow:visible"><rect x=".6" y=".5" width="7.8" height="7.8" rx="2" fill="#6FA3D6"/><rect x=".6" y="13.9" width="7.8" height="7.8" rx="2" fill="#E0394B"/></svg>rei</span>
<span role="img" aria-label="win:rei" style="display:inline-flex;align-items:baseline;white-space:nowrap;font:650 15px/1 Inter,sans-serif;letter-spacing:-.025em;color:#1E2A3A">win<svg aria-hidden="true" viewBox="0 0 9 22" style="width:.2em;height:.52em;margin:0 .08em 0 .1em;overflow:visible"><rect x=".6" y=".5" width="7.8" height="7.8" rx="2" fill="#6FA3D6"/><rect x=".6" y="13.9" width="7.8" height="7.8" rx="2" fill="#1E2A3A"/></svg>rei</span>
```

## 2. Icon set (C style)
A 16 grid, 1px stroke, every straight line on a .5 coordinate (pixel-snapped), 45° chamfered corners,
round caps and joins. The same drawing is used at 16 / 20 / 24px (stroke becomes 1 / 1.25 / 1.5px).
Template:
`<svg viewBox="0 0 16 16" width="16" height="16"><path d="…" fill="none" stroke="currentColor" stroke-width="1" stroke-linecap="round" stroke-linejoin="round"/></svg>`
| id | Label | d |
|---|---|---|
| pc | PC | `M3 2.5H13L14.5 4V10L13 11.5H3L1.5 10V4Z M8 11.5V13.5 M5.5 13.5H10.5` |
| mac | Mac | `M4 3.5H12L12.5 4V10.5H3.5V4Z M1.5 12.5H14.5` |
| link | 연결 | `M2 6.5H5.5L6.5 7.5V9.5L5.5 10.5H2L1.5 10V7Z M14 6.5H10.5L9.5 7.5V9.5L10.5 10.5H14L14.5 10V7Z M6.5 8.5H9.5` |
| sync | 동기화 | `M2.5 8A5.5 5.5 0 0 1 12.3 4.6 M13.5 8A5.5 5.5 0 0 1 3.7 11.4 M12.5 1.5V4.7H9.3 M3.5 14.5V11.3H6.7` |
| transfer | 전송 | `M2.5 5.5H13 M10.5 3L13 5.5L10.5 8 M13.5 10.5H3 M5.5 8L3 10.5L5.5 13` |
| capture | 캡처 | `M1.5 5V2.5H4 M12 2.5H14.5V5 M14.5 11V13.5H12 M4 13.5H1.5V11 M6.5 6.5H9.5V9.5H6.5Z` |
| lock | 잠금 | `M4 7.5H12L12.5 8V14L12 14.5H4L3.5 14V8Z M5.5 7.5V5A2.5 2.5 0 0 1 10.5 5V7.5 M8 10.5V11.5` |
| terminal | 터미널 | `M3 2.5H13L14.5 4V12L13 13.5H3L1.5 12V4Z M4.5 6L6.5 8L4.5 10 M8.5 10.5H11.5` |
| settings | 설정 | `M13.05 6.74L14.54 7.08L14.54 8.92L13.05 9.26L12.46 10.68L13.27 11.97L11.97 13.27L10.68 12.46L9.26 13.05L8.92 14.54L7.08 14.54L6.74 13.05L5.32 12.46L4.03 13.27L2.73 11.97L3.54 10.68L2.95 9.26L1.46 8.92L1.46 7.08L2.95 6.74L3.54 5.32L2.73 4.03L4.03 2.73L5.32 3.54L6.74 2.95L7.08 1.46L8.92 1.46L9.26 2.95L10.68 3.54L11.97 2.73L13.27 4.03L12.46 5.32Z M8 6A2 2 0 1 0 8 10A2 2 0 1 0 8 6Z` |
| stop | 멈춤 | `M5 1.5H11L14.5 8L11 14.5H5L1.5 8Z M8 5V8.5 M8 11V11.01` |
| warning | 주의 | `M8 1.5L14.5 13.5H1.5Z M8 6V9 M8 11.2V11.21` |
| check | 확인 | `M3 8.5L6.5 12L13 4.5` |
| failed | 실패 | `M8 1.5A6.5 6.5 0 1 0 8 14.5A6.5 6.5 0 1 0 8 1.5Z M5.8 5.8L10.2 10.2 M10.2 5.8L5.8 10.2` |
| pause | 일시 중지 | `M5.5 3.5V12.5 M10.5 3.5V12.5` |
| offline | 꺼짐 | `M4.9 3.9A5.5 5.5 0 1 0 11.1 3.9 M8 1.5V7.5` |
`stop` is always drawn in red `#E0394B` and only for STOP. `failed` (circle with ✕, ink) is an ordinary failure such as exit 1.

**Status marks (glyph + text, never a control shape).** Labels come verbatim from ux-copy.md §4. Icon 14px,
text 12.5/500. No boxes, checkbox squares or button-like borders: only clickable things get a box.
| Label | Glyph | Colour |
|---|---|---|
| 준비됨 | `check` 1.5px | ink |
| 확인됨 | `check` 1.5px (a verified result) | ink |
| 실행 중 | ¾ ring arc on an ice track | ink |
| PC 잠김 | `lock` | ink, plus an optional 3px hatched left edge on its row/cell |
| 일시 중지 | `pause` | ink |
| 오프라인 | hollow circle | grey `#5C6B7A` |
| 해제 대기 | split link (two pills, gap) | grey `#5C6B7A` |
| 멈춤 (STOP) | filled red hexagon with white "!" | red, text `#A10F26` 700 |
"승인" is used only for approving a Mac (Win-2 dialog), never as a check result. There is no 판정 and no scores.

## 3. Ornaments kept (each only when it carries information)
| Ornament | Geometry | Where |
|---|---|---|
| 이음선 꺾임 | ink 1px at y1.5 + pale `#A9CBEA` 2px at y5.5; one 45° jog of 4px at a column boundary | under the header / primary block, once per screen |
| 모서리 표시 | L-shaped 10px corner tick, ink 1px at 45 % (no "+" crosses) | brand surfaces only (onboarding side panel, About); never next to content or controls |
| 눈금자 | 1px baseline, 3px ticks every 8px, 7px ticks every 40px | under a real time or % numeral only |
| 명조 숫자 | Noto Serif KR 900, `scaleX(.86)`, tabular | level-1 numbers only (pairing code, 100 %). Timers and counts use mono (level 3) |
| 플러그 연결선 | 1.5px ink line; plug 10×9 with 45° chamfer + open socket; apart and dashed when unpairing | Mac↔PC link header only |
| 결과 도장 | 1px ink border r4; bold conclusion + mono evidence (when, where, exit code) | result cards, one per card |
Not used in C: hex texture, title-card blocks, colour-blocked panels, caution tape, glow.

## 4. 위계 규칙 — reading order before concept
| Level | What | Type | Icon | Ornaments allowed |
|---|---|---|---|---|
| 1 주 상태·결과 | one per screen: the result or state ("준비 완료", "Mac 연결", the code) | serif 28–56, or one status band | 24 or the mark | ruler under its numeral, result stamp, red point only if it is a stop |
| 2 구역 제목 | section headers | sans 13–14/700, ink 1px rule above (windows only) | 20 | seam jog at one boundary; corner ticks only on brand surfaces |
| 3 행·내용 | rows, controls, values, timers | sans 13/400; native controls; mono timers | 16; status marks 14 | 3px hatch edge for 잠김 only |
| 4 메타·마이크로 | IDs, times, hints | 11–12 `#5C6B7A`; mono for IDs and times | 12 or none | none |
- **One primary emphasis per screen.** If a serif heading is present, no status band and no second
  big numeral compete with it. A big numeral (code or timer) is level 1 only when it is the screen's purpose (Win-2).
- **Red** is for STOP only and sits next to the stopped item (stop banner, the 4th pane). The primary button stays ink, an ordinary failure uses the ink `failed` glyph, and there is at most one red element per screen.
- **Hatch** is only a 3px edge strip or a 14px mark for 잠김. It never sits behind text, buttons, large panels or primary results.
- **Seam** appears once, under the header/primary block, and never between a result and its action button.
- **Icons are UI first:** every icon has a visible label or tooltip and keeps its meaning without
  colour. Ornaments are second and are removed first when space is tight.

## 5. Rollout rules (from UX review, apply to all 15 boards)
1. **Product vocabulary beats brand vocabulary.** State labels are exactly: 준비됨 · 확인됨 · 실행 중 · PC 잠김 ·
   일시 중지 · 오프라인 · 해제 대기 · 멈춤 (plus ux-copy.md §4 one-liners). "승인" only for approving a Mac. No 판정 and no scores.
2. **Status never looks like a control.** Glyph + text from the icon set. Boxes, "+" and bordered chips appear only on
   clickable things. The stop hexagon always means STOP and is always red. An ordinary failure uses `failed`.
3. **Ornament budget per screen:** one seam + at most one information ornament (a ruler under a live number, or one
   result stamp on a result card). Corner ticks only on brand surfaces. Hatch never behind text.
4. **Menus and popovers use system separators** (`rgba(0,0,0,.1)`). Ink rules mark level-2 boundaries in windows only.
5. **State the conclusion once.** A level-1 title is not repeated by a stamp, band or second numeral. Evidence goes in
   the level-4 meta line.
6. **Actions sit with their object and name their effect.** A recheck goes in the row it rechecks. No bare "열기". No
   action is duplicated between a card and its menu.
