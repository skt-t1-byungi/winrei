# win:rei — C+ brand assets

최종 C+ 아이덴티티([brand.md](../brand.md) · [c-plus.md](../c-plus.md) · C+ 기준 보드)의 형상 그대로 내보낸 독립 파일입니다.
SVG는 모두 `xmlns` · `viewBox` · `width/height`가 있고 외부 글꼴을 불러오지 않습니다. 워드마크 SVG의 글자는 `<text>`(대체 글꼴 지정)이므로 정확한 모양이 필요하면 PNG를 쓰세요.


## logo

- `logo/app-icon-macos.svg` — macOS 앱 아이콘, 1024 격자: 흰 스퀘클(824, r185) + 옅은 먹 테두리 + 네 장의 판(×5.8).
- `logo/app-icon-windows.svg` — Windows 앱 아이콘, 1024 격자: 받침 없이 네 장의 판(Fluent식).
- `logo/mark-color.svg` — 브랜드 심볼: 먹 실선 판 세 장 + 붉은 네 번째 판 (100 격자).
- `logo/mark-inapp.svg` — 앱 안 심볼: 네 번째 판도 먹 실선(빨강 없음).
- `logo/glyph-16-normal.svg` — 메뉴 막대·트레이 16px 글리프 — 평소: 네 칸 실선(템플릿).
- `logo/glyph-16-running.svg` — 메뉴 막대·트레이 16px 글리프 — 실행 중: 네 번째 판이 열린 고리.
- `logo/glyph-16-attention.svg` — 메뉴 막대·트레이 16px 글리프 — 주의(사람이 한 단계 해야 함): 네 번째 판 안에 먹 점(템플릿).
- `logo/glyph-16-needs-you.svg` — 메뉴 막대·트레이 16px 글리프 — 멈춤(확인 필요): 네 번째 판이 붉게 참(템플릿 아님, 어두운 막대는 #FF5A68).
- `logo/glyph-16-paused.svg` — 메뉴 막대·트레이 16px 글리프 — 일시 중지됨: 네 번째 판이 일시 중지 막대.
- `logo/glyph-16-unpair-pending.svg` — 메뉴 막대·트레이 16px 글리프 — 해제 대기: 네 번째 판 없음.
- `logo/glyph-16-offline.svg` — 메뉴 막대·트레이 16px 글리프 — 오프라인 / Host 응답 없음: 전체 40%.
- `logo/wordmark-brand.svg` — 브랜드 워드마크: Noto Serif KR 900(가로 90%), 쌍점 = 하늘 + 붉은 아랫점. 글자는 <text>(대체 글꼴 지정) — 정확한 모양은 png/wordmark-brand.png.
- `logo/wordmark-inapp.svg` — 앱 머리 워드마크: Inter 650, 쌍점 아랫점만 붉게(C+ 머리 로크업). 정확한 모양은 png/wordmark-inapp.png.

## icons

- `icons/pc.svg` — 아이콘 PC — 16 격자, 1px 실선, 45° 깎기, 둥근 끝.
- `icons/mac.svg` — 아이콘 Mac — 16 격자, 1px 실선, 45° 깎기, 둥근 끝.
- `icons/link.svg` — 아이콘 연결 — 16 격자, 1px 실선, 45° 깎기, 둥근 끝.
- `icons/sync.svg` — 아이콘 동기화 — 16 격자, 1px 실선, 45° 깎기, 둥근 끝.
- `icons/transfer.svg` — 아이콘 전송 — 16 격자, 1px 실선, 45° 깎기, 둥근 끝.
- `icons/capture.svg` — 아이콘 캡처 — 16 격자, 1px 실선, 45° 깎기, 둥근 끝.
- `icons/lock.svg` — 아이콘 잠금 — 16 격자, 1px 실선, 45° 깎기, 둥근 끝.
- `icons/terminal.svg` — 아이콘 터미널 — 16 격자, 1px 실선, 45° 깎기, 둥근 끝.
- `icons/settings.svg` — 아이콘 설정 — 16 격자, 1px 실선, 45° 깎기, 둥근 끝.
- `icons/stop-hex.svg` — 아이콘 멈춤 — 16 격자, 1px 실선, 45° 깎기, 둥근 끝 (멈춤 전용, 항상 빨강).
- `icons/warning.svg` — 아이콘 주의 — 16 격자, 1px 실선, 45° 깎기, 둥근 끝.
- `icons/check.svg` — 아이콘 확인 — 16 격자, 1px 실선, 45° 깎기, 둥근 끝.
- `icons/failed.svg` — 아이콘 실패 — 16 격자, 1px 실선, 45° 깎기, 둥근 끝.
- `icons/pause.svg` — 아이콘 일시 중지 — 16 격자, 1px 실선, 45° 깎기, 둥근 끝.
- `icons/power-off.svg` — 아이콘 꺼짐 — 16 격자, 1px 실선, 45° 깎기, 둥근 끝.

## badges

- `badges/ready.svg` — 상태 글리프 준비됨 (16 격자).
- `badges/ready-chip.svg` — 상태 표시 준비됨: 글리프 + 글자(상자 없음). 글자는 <text>.
- `badges/confirmed.svg` — 상태 글리프 확인됨 (16 격자).
- `badges/confirmed-chip.svg` — 상태 표시 확인됨: 글리프 + 글자(상자 없음). 글자는 <text>.
- `badges/running.svg` — 상태 글리프 실행 중 (16 격자).
- `badges/running-chip.svg` — 상태 표시 실행 중: 글리프 + 글자(상자 없음). 글자는 <text>.
- `badges/locked.svg` — 상태 글리프 PC 잠김 (16 격자).
- `badges/locked-chip.svg` — 상태 표시 PC 잠김: 글리프 + 글자(상자 없음). 글자는 <text>.
- `badges/paused.svg` — 상태 글리프 일시 중지됨 (16 격자).
- `badges/paused-chip.svg` — 상태 표시 일시 중지됨: 글리프 + 글자(상자 없음). 글자는 <text>.
- `badges/unpair-pending.svg` — 상태 글리프 해제 대기 (16 격자).
- `badges/unpair-pending-chip.svg` — 상태 표시 해제 대기: 글리프 + 글자(상자 없음). 글자는 <text>.
- `badges/offline.svg` — 상태 글리프 오프라인 (16 격자).
- `badges/offline-chip.svg` — 상태 표시 오프라인: 글리프 + 글자(상자 없음). 글자는 <text>.
- `badges/stop.svg` — 상태 글리프 멈춤 (16 격자).
- `badges/stop-chip.svg` — 상태 표시 멈춤: 글리프 + 글자(상자 없음). 글자는 <text>.

## png

- `png/app-icon-macos-512.png` — macOS 앱 아이콘 PNG 512px (투명 배경).
- `png/app-icon-macos-128.png` — macOS 앱 아이콘 PNG 128px (투명 배경).
- `png/app-icon-windows-512.png` — Windows 앱 아이콘 PNG 512px (투명 배경).
- `png/app-icon-windows-128.png` — Windows 앱 아이콘 PNG 128px (투명 배경).
- `png/wordmark-brand.png` — 브랜드 워드마크 PNG(웹폰트로 렌더, 투명 배경).
- `png/wordmark-inapp.png` — 앱 머리 워드마크 PNG(Inter 650, 붉은 아랫점).

## (root)

- `assets-sheet.png` — 모든 에셋을 이름과 함께 한 장에 모은 접촉 시트.
