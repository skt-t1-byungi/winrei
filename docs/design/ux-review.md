# UX review — Style C · 플러그슈트 화이트 (three scenes)

Reviewer: UX lead. Inputs: fresh render of the Style-C board (also zoomed 2× crops), brand.md
(위계 규칙), `specs/ux-copy.md` (vocabulary, severity), `specs/the general-user audit`. No boards edited.
Contrast values are computed from the hex values in the source; hatch contrast is an estimate (blend of the stripe over white).

**Verdict.** C holds its hierarchy: each scene has exactly one level 1 (준비 완료 · 481 207 · lab-pc), red is
absent from calm scenes, there is one ink primary button, and all text is ≥ 11 px. The problems are not the concept itself.
They are **state vocabulary** and **status glyphs that look like controls**, plus a few ornaments placed where
they read as affordances. Fix the High items before rolling C out to 15 boards.

Counts: **3 High · 10 Medium · 7 Low.**

---

## High

**H1 — State words are wrong and contradict each other (scene 1, brand-c chips).**
Evidence: check cells read `명령 실행 ☑ 승인`, `파일 왕복 ☑ 승인`, `데스크톱 ☐ 보류`, stamp `판정 2/3 승인`.
"승인" is the pairing act (someone approves a Mac). Here it labels a test result. "판정 2/3" reads like a score
where 3/3 is required. That contradicts the title `준비 완료`, and per CON-02 / UI-01 the desktop is tracked separately and does not gate
readiness. A general user reads this as "1 of 3 failed".
Fix: cells `명령 실행 · 확인됨`, `파일 왕복 · 확인됨`, `데스크톱 · PC 잠김`. Delete the 판정 stamp (see M1).
In brand-c, rename the chip set from 승인/보류/멈춤/오프라인 to the ux-copy.md state labels:
`확인됨 / 준비됨` · `잠김` or `대기` · `멈춤` (STOP only) · `오프라인`. Keep `승인` for Win-2 approval only.

**H2 — Read-only status is drawn as checkboxes (scene 1 cells + sidebar steps, scene 3 status line).**
Evidence: ☑ 승인, ☑ 도구 연결… in the sidebar, ☑ 준비됨 in the popover, and an **empty** ☐ for 보류, which reads as
"not done, tick me". In a macOS menu a checkbox glyph means a toggle menu item. The hatched square next to
`데스크톱 잠김` looks like a disabled checkbox.
Fix: use the C icon set, not boxes. `check` (no frame) for done or confirmed, `lock` for 잠김, `offline` circle for
오프라인. Sidebar steps: plain check glyph for done, ink number badge for current, grey number for upcoming.
Boxes appear only on real checkboxes.

**H3 — Registration "+" marks read as Add buttons (scene 2, Windows pairing).**
Evidence: four `+` marks inside the code card corners, next to the code and the timer. On Windows (and in
Fluent), a lone `+` is the Add affordance. On a security screen, the code card must not look editable.
Fix: remove the marks from panels that hold content or sit near controls. If the motif must stay, use L-shaped corner
ticks at 45 % ink on brand-only surfaces (onboarding side panel, About), never on the code card.

## Medium

**M1 — Level 1 is stated twice (scene 1).** Title `준비 완료` and the bordered stamp `판정 2/3 승인` both give
the conclusion, and the stamp sits mid-screen with a border as strong as a button. Fix: drop the stamp. Move its evidence
into the header meta: `lab-pc · Windows 11 Pro · x64 · 계정 dev · 14:05 확인`. Keep the result stamp ornament for run
result cards (Menu-B, Cli boards), where there is no other title.

**M2 — `다시 확인` is detached from what it rechecks (scene 1).** It sits beside the stamp, so its target is unclear.
Fix: put it inside the 데스크톱 cell as `다시 확인`, the only incomplete check.

**M3 — The reason for the desktop state is missing (scene 1).** `보류 · 잠금 해제 후` never says the PC is locked.
Fix: `PC 잠김` (value) + `잠금 해제 후 확인` (meta). This matches scene 3 and Menu-States.

**M4 — Hatch lowers text contrast (scene 1 데스크톱 cell).** Grey `#5C6B7A` text over 18 % ink stripes measures about
3.8:1 where glyphs cross stripes (white alone: 5.5:1). Brand-c also says hatch is "only inside badges and cells".
A whole cell is too large. Fix: hatch only a 14 px badge or a 3 px left edge strip. Keep the text on clean white.

**M5 — Too many strong horizontal lines (scenes 1 and 3).** Scene 1 stacks the seam, an ink rule under `확인 결과` and
an ink rule above `설정`. Scene 3 puts the seam plus two ink section rules inside a native popover, where macOS uses
faint separators. The lines compete with the rows. Fix: ink rule = window level-2 boundaries only, one style
(rule above the section title, per brand-c). Popovers and menus use the system separator (`rgba(0,0,0,.1)`).
The seam stays once, under the header.

**M6 — `exit 1` uses the stop hexagon (scene 3, 최근).** The hexagon is the STOP shape (red) in brand-c. Using it in
ink for an ordinary test failure blurs the severity model and will clash when a real STOP row appears.
Fix: add a `failed` glyph (circle with ✕, ink) to the icon set. Hexagon = STOP only, always red.

**M7 — `열기` is ambiguous and duplicated (scene 3).** The card button `⧉ 열기` and the menu item
`Windows App에서 열기` do the same thing. "열기" alone could mean opening Settings or a log. Fix: card button
`화면 보기` with tooltip `Windows App에서 열기`, and remove the duplicate menu item. Or keep the menu item and remove the
card button. Do one, not both.

**M8 — `연결된 Mac` should be `페어링된 Mac` (scene 2).** Per the glossary, 연결 means a live link. This list shows
trust relationships, and work-mac's row says `마지막 연결 오늘 14:05`, so it is not connected now. Fix:
section `페어링된 Mac`, row meta unchanged.

**M9 — Scene 2 doesn't say what happens next or when the code expires.** The user enters the code on the Mac, then an
approval dialog appears here. Nothing prepares them for that. Fix: meta under the timer:
`입력되면 이 창에서 승인을 묻습니다.` Expired state: timer → `만료됨`, `새 코드` becomes the primary (accent) button.

**M10 — The same fact gets different words in each scene.** Desktop: `보류` (scene 1) vs `데스크톱 잠김` (scene 3).
Readiness: `승인` (scene 1) vs `준비됨` (scene 3). Fix: one table of state labels (ux-copy.md §4), used verbatim on all boards.

## Low

- **L1** Popover header uses the `settings` sliders glyph, which reads as filters. The menu also has `설정…`. Use a gear, or
  drop the header icon. (scene 3)
- **L2** Button styles differ within one list: `로그` is filled grey, `중지…` is bordered. Use one small push-button style. (scene 3)
- **L3** Windows `···` overflow is very light and 24 px. Fluent overflow buttons are 32 px with secondary-text contrast. (scene 2)
- **L4** Korean set in the mono face (`검사 3건`, `오늘 14:05`) falls back unevenly. Use mono only for ASCII IDs, times and code. (scenes 1 and 2)
- **L5** The pairing code is in condensed serif, and users read it from across a desk. Check 1/7 and 0/8 at 60 px, keep tabular
  spacing. Brand-c lists timers as 명조 숫자, but scene 2 uses mono for 4:12. Update brand-c to match the board
  (mono timer is right: it is level 3).
- **L6** Scene 1 puts `Windows App` (an optional capability) under `설정`. Rename the group `선택 사항`, or show it as a fourth,
  optional check.
- **L7** Eyebrow `4단계 · 준비 확인` repeats the sidebar's current step. It is acceptable, but drop it if vertical space is tight.

## What works (keep)
- One serif level 1 per scene, and the reading order matches the annotations under each scene.
- No red in calm scenes. Red is saved for STOP and the app icon.
- A single ink primary (`완료`). Scene 2 correctly has no primary, because the action happens on the Mac.
- The ruler under the timer carries real information. The pale-blue default-PC card is a clear level 1 for the menu.
- Meta grey `#5C6B7A` passes on white (5.5:1) and on `#E6F0FA` (≈ 4.7:1). Minimum text size is 11 px. Icons have visible labels.
- The plug diagram in the onboarding sidebar is a good brand-area ornament with meaning (this Mac → lab-pc).

---

## Rules to add before rolling C out to all 15 boards
1. **Product vocabulary beats brand vocabulary.** State labels come only from ux-copy.md §4 (준비됨 · 확인됨 · 잠김 ·
   일시 중지됨 · 오프라인 · 결과 불명 · 기기 ID 불일치 · 해제 대기). `승인` is used only for approving a Mac. No 판정, no scores.
2. **Status never looks like a control.** Read-only states use glyphs from the icon set (check, lock, offline, failed,
   stop). Boxes, `+` and button-like borders appear only on things you can click. The stop hexagon always means STOP and is always red.
3. **Ornament budget per screen:** one seam + at most one information ornament (a ruler under a live number, or a result
   stamp on a result card). Registration marks and hatch fields live only on brand surfaces or 14 px badges, never
   behind text or controls. Menus and popovers use system separators.
4. **State the conclusion once.** If a level-1 title gives the result, no stamp, band or second numeral repeats it.
   Evidence goes in the level-4 meta line.
5. **Actions sit with their object and name their effect.** A recheck button lives in the row it rechecks. No bare
   `열기`. No action duplicated between a card and the menu.
