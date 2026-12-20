# C+ rollout — apply the final Style-C2 to all 15 boards (art director rulings)

Owner approved C+ (the "C+ · 플러그슈트 강화" board on the design canvas) and asked to roll it out to the 15 boards on the 시안 page. It supersedes the earlier C rollout notes wherever they differ; hierarchy and UX still come first.

## Reference
- Look, spacing, line weights and type: match Style-C2 exactly (three scenes = reference for Mac-4, Win-2, Menu-A).
- brand.md (logo A hairline, icon set, glyph+text status, 위계 규칙) and ux-review.md rules still apply.

## C+ device spec (final, after owner tuning)
1. **Lines:** straight 1px hairlines in #4A5666 on the window grid, only on major region boundaries (≤2 per screen). No 45° jogs, no offsets, no double lines, no chamfers. Minor boundaries = plain light hairlines / system separators.
2. **Level-1 plate:** the single primary state/result sits on a plain pale-blue rectangle with a 1.5px ink top edge. Exactly one per screen.
3. **Red point (Rei):** a 24×3px #E0394B bar on the top-left of the level-1 plate's ink edge — one per screen — plus the red lower dot of the wordmark colon in the header lockup. Nothing else red in calm screens. Needs-you / STOP states still use red with glyph + text.
4. **Gray diagonal hatch:** repeating 45° lines (1px #D5DCE4, 6px pitch) as ONE small accent per screen (narrow strip or small patch, ≤5% of the area) on a text-free zone (header end, a locked cell's edge, a corner). Never behind text, never in the same region as a ruler, never a large block.
5. **Serif:** the level-1 title/number in heavy serif; section indices (01, 02), step numbers and key numerals in the lighter serif (700, grey-ink, smaller).
6. **Rulers:** gray hairline tick rulers only under real quantities (countdown, transfer, steps).
7. **Markings / ports:** ≤2 small gray part-markings per screen (e.g. "PC · LAB"); plug glyph for Mac↔PC links.
8. White space dominates; nothing heavy except the level-1 title.

## Also apply (from state-wording.md)
All rulings and findings listed there (state words, Menu-States seven states, PC 잠김 wording, Win-1 single level-1 and "관리자 권한 1회", neutral glyphs, "파일 2개 충돌", "사용 가능" on the PC side, "일시 중지됨" label, etc.). If C+ makes serif section indices a rule, use them consistently on Main too.

## Technical
- Write the Google Fonts link with &amp; between families and never emit duplicate attributes (e.g. two stroke-width on one element) — the canvas editor normalises these, and matching avoids publish conflicts.
- Keep frame sizes, native chrome, synthetic names, copy from ux-copy.md (+ review changes). Remove any 위계 annotation strips on product boards.

## QA rulings (the final C+ QA)
- A STOP screen's level-1 plate uses the red STOP hexagon instead of the red bar (red appears once).
- Small part markings ("PC · LAB" etc.) and board references are 11px minimum (grey, still subtle).
- Dark #4A5666 lines ≤2 per screen; grid/table borders use the light hairline.
- Section numbering starts at 01 with the first section; the plate kicker for onboarding steps uses the plain step number without leading zero ("4단계 · 준비 확인"), so it never collides with section "01".
- Markings on plates are right-aligned everywhere.
- STOP in lists/cards = red hex glyph + text on white, never a pink card.

## Spacing system (owner: "전반적으로 간격 등이 정리가 안 된 느낌")
- 4/8 grid only: 4, 8, 12, 16, 24, 32, 48. No odd values (6, 10, 14, 18, 22…) for gaps or paddings.
- Card padding 16 (compact) or 24 (large); gap between sibling cards 12 (compact) or 16; section gap 24; label→content 8; title→subtitle 4.
- Equal heights for cards in the same row; text in sibling cards starts on the same baseline; actions aligned to the same edge.
- Caption/tag lines under cards sit at a fixed 8px below the card, same style everywhere.
- Window outer margins per platform spec (macOS 20, Windows 24/36) are the only exceptions.
- After the pass, check alignment by eye on a 2× crop: left edges, baselines, bottoms.
