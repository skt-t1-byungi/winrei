# Rulings on the C rollout QA (apply in the next rollout pass, together with C+ if approved)

Spec conflicts:
1. Paused: state label "일시 중지됨" (ux-copy.md); the glyph/legend name may be "일시 중지".
2. CLI exit 1: the Terminal keeps the red ✕ glyph (CLI convention, earlier ruling). The C "exit 1 neutral" rule applies to GUI rows only.
3. PC-side availability word: "사용 가능" (Win-3 panel and tray tooltip). "준비됨" is only for a verified Mac↔PC pair.

Apply all the C rollout QA findings, notably:
- Menu-States: seven brand-c states 평소 · 실행 중 · 주의 · 멈춤 · 일시 중지 · 해제 대기 · 오프라인; red only for 기기 ID 불일치 (STOP); 네트워크 권한 필요 = 주의 (triangle), not red; 해제 대기 gets the cut-cable/missing-pane glyph, not a dash.
- Lock wording rule: "PC 잠김" for the PC's desktop session everywhere (Menu-A too).
- Win-1: one level-1 (serif "win:rei 설치"); right-side heading becomes a level-2 section header; "관리자 승인" → "관리자 권한 1회"; remove the stray double rule.
- Win-3 paused "유지" rows use a neutral glyph, not ✓.
- Ex-Settings: RDP 꺼짐 uses a neutral off glyph, not the 오프라인 circle; sidebar 해제 대기 gets its glyph.
- Ex-Conflict title "파일 2개 충돌".
- Menu-B "41초"; Mac-2 selected-row style = Settings/Conflict sidebars; Symbol-Options captions ≥11px; Main section numbers in sans (serif reserved for level-1 numerals) — unless C+ makes serif section indices a rule, then apply consistently; Eva-Kit timer "4:12" and lab-pc drawn as the four-pane mark; Cli-A note without "판정".
