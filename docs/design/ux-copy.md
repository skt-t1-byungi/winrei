# win:rei — UX & copy spec (v3)

Owner: UX lead / UX writer. Platform and brand designers own look and layout; this file owns words,
hierarchy, states and interaction logic. Density target: between v1 (paragraphs) and v2 (bare labels):
**one title, one line of context, labelled rows with short secondary text, verb buttons.**

---

## 1. Voice, tone, terminology

### Voice
- Quiet, exact, unhurried. No exclamation marks, emoji, praise ("완벽해요"), or anthropomorphism ("제가 확인할게요").
  The laconic register is itself part of the 零 identity: say only what is true and needed.
- Always state what did **not** happen when something stops: "아무것도 보내지 않았습니다." This is the product's trust signature.
- Facts before advice. Advice is one action, phrased as the button label, not a paragraph.

### Korean grammar rules
| Element | Form | Limit | Example |
|---|---|---|---|
| Window / screen title | 명사구, or 짧은 평서 | ≤ 16자 | 페어링할 PC 선택 |
| Confirmation title | ~할까요? | ≤ 16자 | 이 Mac을 승인할까요? |
| Description / subtitle | 합쇼체 (~합니다, ~하세요) | 1줄 (≈ 38자) | PC 화면의 여섯 자리 숫자입니다. |
| Row label | 명사 | ≤ 8자 | 데스크톱 |
| Row secondary | 명사구, 마침표 없음, `·` 구분 | ≤ 24자 | PC 잠김 · 창 확인 대기 |
| State label | 명사형 / ~됨 | ≤ 8자 | 일시 중지됨 |
| Button | 동사 어간 / 명사 2–6자, "…" if a dialog follows | ≤ 8자 | 승인, 재개, 페어링 해제… |
| Error line (GUI) | 사실 한 문장 + 안 한 일 한 문장 | 2줄 | 코드가 맞지 않습니다. 남은 시도 2회 |

- **No particles after variables** (device, account, file names) that change with 받침: avoid 을/를, 이/가, 은/는, 와/과, 로/으로.
  Allowed after variables: 에, 에서, 의, 도, 만, 까지. Otherwise restructure: "PC: lab-pc", "lab-pc 코드 입력".
- Numbers as digits; units glued: 3분 전, 1.2 GB, 41초. Times in CLI use `41.2s`.
- Product name always `win:rei` (lowercase, colon) in GUI and CLI prose; command is `winrei`.
- Do not name the character, the anime, its organisations or its emblems anywhere in product text.

### Glossary (KO ↔ EN UI strings)
| Concept | KO | EN | Rule |
|---|---|---|---|
| Windows machine | PC | PC | Never "서버", "원격", "타겟" in GUI. CLI uses `pc`. |
| Windows app/service | win:rei Host / Host | win:rei Host / Host | Only when the software (not the machine) is meant: "Host 응답 없음". |
| Mac app | win:rei | win:rei | |
| Pairing (trust created once) | 페어링 | Pair / Pairing | Creating or removing trust. |
| Live link | 연결됨 · 연결 끊김 | Connected · Disconnected | Network state only. Never means trust. Win-2 window title "Mac 연결" is the one entry-point exception (user intent). |
| Revoke pairing | 페어링 해제 | Unpair | Not "연결 해제" (reads as temporary). Pending form: 해제 대기 / Unpair pending. |
| Pause / resume | 일시 중지 / 재개 | Pause / Resume | Never "다시 시작" for resume: on Windows that means Restart. |
| Workspace (Windows execution copy) | 작업 공간 | Workspace | Not "폴더", not "동기화 폴더". |
| Run / job | 실행 | Run | "실행 중 2", "최근 실행". Avoid "작업" (clashes with 작업 공간). |
| Run ID | 실행 ID | Run ID | Shown mono: r-81c0e |
| Interactive session capability | 데스크톱 | Desktop | States: 사용 가능 / 잠김 / 로그인 안 됨 |
| Microsoft client on Mac | Windows App | Windows App | Proper noun, never translated. |
| RDP host on Windows | 원격 데스크톱(RDP) | Remote Desktop (RDP host) | Windows side only. |
| Verification phrase | 확인 문구 | Verification phrase | |
| Default PC | 기본 PC | Default PC | |
| Dev readiness | 개발 준비됨 | Ready for development | Only after real command + file round trip. |
| Sensitive-file exception | 민감 파일 허용 | Sensitive file exception | Revoke = 허용 취소 / Remove exception |
| Conflict | 충돌 | Conflict | |
| Result unknown | 결과 불명 | Result unknown | Never "실패" or "완료" for this. |

---

## 2. Per-artboard content

Notation: **T** title · **S** subtitle · **G** group (header) · **R** row `label — secondary — trailing` · **P** primary · **2** secondary action.

### Main.dc.html — identity + journey
Purpose: one board that shows what win:rei is, the six-step journey, and open decisions.
- Wordmark `win:rei` + 零 mark. Kicker (mono): `UI/UX 시안 v3 · 2026-12-20`
- Tagline KO: **Mac에서 편집하고, 내 Windows PC에서 빌드하고 확인합니다.** EN (small): Edit on Mac. Prove it on your own PC.
- Facts strip (3 chips): `같은 네트워크 · 계정 없음` · `원본은 Mac에` · `PC는 PC에서 멈춤` (PRD-05, WS-05, CON-05)
- Journey (numbered 1–6, current step in red; each links to its boards):
  | # | Label | One line | Boards |
  |---|---|---|---|
  | 1 | 설치 | Mac 앱과 PC 앱을 설치합니다 | Mac-1, Win-1 |
  | 2 | 페어링 | PC 코드를 입력하고 PC에서 승인합니다 | Mac-2, Mac-3, Win-2 |
  | 3 | 확인 | 실제 명령과 파일 왕복으로 준비를 증명합니다 | Mac-4 |
  | 4 | 실행 | `winrei run` 한 번에 전송·실행·결과 | Cli-A, Cli-B |
  | 5 | 보기 | 메뉴 막대와 트레이에서 상태를 봅니다 | Menu-A/B, Menu-States, Win-3 |
  | 6 | 관리 | 충돌·권한·기기를 사람이 정리합니다 | Ex-Conflict, Ex-Settings |
- G "열린 결정":
  - 메뉴 막대 — A 기기 중심 / B 실행 중심. **권장 A**: GUI는 설정·확인·복구용, 실행 상세는 CLI. A에 "실행 중" 한 섹션만 둡니다.
  - CLI 결과 — A 한 줄 / B 키-값. **권장 A**: 성공 1줄, 에이전트 컨텍스트 최소. `--json`은 공통.
  - 충돌 해결 — **결정됨**: 사람만 고릅니다. 에이전트는 멈추고 알립니다.
- Legend: state dots (§4 severities) + "레드는 화면당 한 곳: 지금 단계, 또는 사람이 멈춰서 봐야 하는 것."
- Don't show: feature lists, roadmap, later features (Wake-on-LAN, multi-PC runs, input control).

### Mac-1-Setup.dc.html — 1 도구 연결
Purpose: make `winrei` resolve in Terminal and link one skill into each detected agent without overwriting. PKG-01, PKG-03.
- Sidebar steps (all four boards): `1 도구 연결` · `2 PC 선택` · `3 코드 입력` · `4 준비 확인` (no 0-based numbers; see the general-user audit)
- T **터미널과 에이전트 연결** · S 셸 설정과 프로젝트 파일은 바꾸지 않습니다.
- G 명령줄
  - R `winrei 명령` — `터미널에서 실행 확인 · v0.1.0` — ✓ 연결됨
- G 에이전트 스킬 (footer: 스킬 하나를 각 에이전트 폴더에 링크합니다.)
  - R `Claude Code` — `~/.claude/skills/winrei` — ✓ 연결됨
  - R `Codex` — `~/.agents/skills/winrei에 다른 폴더가 있음` — **2** 건너뛰기 · button **보관 후 연결**
    - Under row (attention, not red): 기존 폴더는 지우지 않고 `winrei.old`로 옮깁니다.
- P **계속** · 2 (left) 나중에 — both leave the CLI usable.
- Don't show: shell rc paths, PATH edits, Homebrew, skill file contents, "agent not found" rows for clients that aren't installed.

### Mac-2-FindPC.dc.html — 01 PC 선택
Purpose: pick the intended PC; discovery never grants access. CON-01.
- T **페어링할 PC 선택** · S PC의 win:rei에서 [Mac 연결]을 누르면 코드가 표시됩니다.
- List header: `주변 PC` + small spinner `찾는 중`
  - R `lab-pc` — `Windows 11 Pro · x64` — badge **코드 표시 중** (selected)
  - R `test-arm` — `Windows 11 Home · ARM64` — `PC에서 연결 시작 전` (selectable, P disabled until code shown)
  - R `media-pc` — `Windows 11 Pro · x64` — `페어링됨` (dimmed, not selectable)
- G 주소로 찾기: field placeholder `lab-pc.local 또는 100.64.0.7` + button **찾기** · footer: VPN 주소도 됩니다. PC에 win:rei가 설치돼 있어야 합니다.
- Footer help (plain link, no warning colour): PC가 보이지 않으면 **로컬 네트워크 권한 확인**
- P **계속** · 2 이전
- Don't show: IP/port in list rows, host-key fingerprints, "SSH", any option to connect without Host.

### Mac-3-Code.dc.html — 02 코드 입력
Purpose: enter the single-use code, compare the phrase, understand the authority. CON-02, CON-03.
- T **lab-pc 코드 입력** · S PC 화면의 여섯 자리 숫자입니다.
- Code field (6 cells, 3+3): `481 207`
- Status line (spinner): **PC에서 승인 대기 중** · secondary `lab-pc 화면에서 [승인]을 누르세요`
- G 확인 문구: `BLUE-FERN-42` (large mono) · footer: PC 화면의 문구와 같을 때만 승인하세요.
- G 승인하면 이 Mac은
  - R `명령 실행` — `Windows 계정 dev 권한의 모든 명령`
  - R `파일` — `작업 공간에 보내고 결과를 가져옴`
  - R `창 캡처` — `요청한 앱 창만`
  - footer: 샌드박스가 아닙니다. 관리자 권한은 받지 않습니다.
- P **계속** (disabled until approved; label while waiting: 승인 대기 중…) · 2 취소
- Error lines (replace status line): `코드가 맞지 않습니다. 남은 시도 2회` · `코드가 만료됐습니다. PC에서 새 코드를 받으세요.` · `PC에서 거절했습니다. 아무 권한도 생기지 않았습니다.`
- Don't show: keys, ports, protocol names, "trust this fingerprint" prompts.

### Mac-4-Ready.dc.html — 03 준비 확인
Purpose: prove readiness with a real command + file round trip; desktop and RDP tracked separately. CON-02, UI-01, UI-03, CON-04.
- T **lab-pc 준비됨** · S `Windows 11 Pro · x64 · 계정 dev`
- G 확인 결과
  - R `개발` — `명령 실행 · 파일 왕복 확인 · 검사 파일 삭제됨` — ✓
  - R `데스크톱` — `PC 잠김 · 창 확인은 잠금 해제 후` — button 다시 확인
  - R `Windows App` — `선택 사항 · 이 Mac에 없음` — button 받기
- Toggle **기본 PC로 사용** (on) · secondary: PC를 지정하지 않은 프로젝트는 lab-pc에서 실행합니다.
- G 써 보기: code `winrei run -- dotnet build` + button 복사 · footer: 에이전트에게는 "Windows에서 빌드해 줘"라고 하면 됩니다.
- P **완료**
- Failure variant (row turns ✕, one line + action): `파일 왕복 실패 — 작업 공간에 쓸 수 없음` → button 다시 확인. Title becomes **lab-pc 확인 실패**.
- Don't show: "connected" as readiness, RDP as a requirement, ping/latency.

### Win-1-Install.dc.html — Host 설치
Purpose: show detected state and the exact four changes, one admin approval, all reversible. PKG-02, UI-03.
- Title bar: `win:rei Host 설치`
- T **이 PC에 적용할 변경** · S 관리자 승인 한 번으로 적용합니다. 제거하면 모두 되돌립니다.
- Detected strip (✓ items, inline): `Windows 11 Pro x64` · `PowerShell 7.4` · `Git 2.47` · `OpenSSH 클라이언트`
- SettingsCards (header "변경 4개"):
  1. `OpenSSH 서버` — `설치 후 자동 시작`
  2. `SFTP` — `파일 전송용으로 켜기`
  3. `방화벽 규칙` — `개인 네트워크에서만 허용`
  4. `데스크톱 도우미` — `로그인할 때 시작 · 앱 실행과 창 캡처`
- SettingsCard + ToggleSwitch (off): `원격 데스크톱(RDP)` — `선택 · Mac의 Windows App으로 화면 보기` (Home edition: disabled, `Windows 11 Home은 지원하지 않습니다`)
- InfoBar (informational): 기존 SSH 설정과 개인 키는 그대로 둡니다.
- Hyperlink (left of footer): 명령줄로 설치
- P **설치** (shield glyph) · 2 취소
- Don't show: SDK installs, port numbers, registry paths, account creation.

### Win-2-Pair.dc.html — 페어링 창 + 승인 대화상자
Purpose: show the code; approve one specific Mac with the authority stated plainly. CON-02, CON-03.
- Left window, title bar `win:rei Host`:
  - T **Mac 연결** · code `481 207` (display) · countdown `4:12 후 만료`
  - S Mac의 win:rei에서 lab-pc를 고르고 이 코드를 입력하세요.
  - Footer meta: `이 PC: lab-pc · 계정 dev` · button 새 코드 · button 닫기
- ContentDialog:
  - T **이 Mac을 승인할까요?**
  - Device row: `studio-mac` — `macOS 15 · Apple 실리콘`
  - G 확인 문구 `BLUE-FERN-42` · secondary: Mac 화면의 문구와 같은지 확인하세요.
  - G 승인하면 studio-mac은
    - `계정 dev 권한으로 어떤 명령이든 실행`
    - `작업 공간에 파일 전송 · 앱 창 캡처`
  - InfoBar (warning severity, native yellow, not brand red): 샌드박스가 아닙니다. 작업 공간 밖에도 명령이 닿습니다. 관리자 권한은 없습니다.
  - Footnote: 트레이에서 일시 중지하고, 설정에서 해제할 수 있습니다.
  - P **승인** · Close **거절**. Default focus on **거절**; Enter must not approve.
- Don't show: the Mac's key, IP address, "remember forever" checkbox.

### Win-3-Tray.dc.html — 트레이 플라이아웃 (평소 / 일시 중지)
Purpose: glance at who is connected and what runs; pause and resume here only. CON-05, RUN-02.
- Normal:
  - Header: `win:rei` · status **사용 가능**
  - G 연결된 Mac: R `studio-mac` — `실행 중 1` · R `work-mac` — `대기`
  - G 실행 중: R `build.ps1` — `studio-mac · 1:42`
  - Footer: P **일시 중지** · icon button 설정
  - Pause is immediate (no confirm). Tooltip: 새 요청을 막습니다. 실행 중인 것은 계속됩니다.
- Paused:
  - Header status **일시 중지됨** (pause glyph)
  - Two compact rows:
    - `막음` — `새 명령 · 파일 전송 · 캡처`
    - `유지` — `실행 중인 앱과 빌드 · 페어링 · 개인 SSH · RDP`
  - Line: 재부팅해도 유지됩니다. 재개는 이 PC에서만 할 수 있습니다.
  - P **재개**
- Don't show: per-command kill buttons on Windows (cancellation is the Mac's explicit action), "모든 프로세스 중지".

### Menu-A.dc.html — 메뉴 막대 A (기기 중심, 권장)
Purpose: devices + readiness first; one running section; handoffs. PKG-01, UI-03, CON-04.
- Header: `win:rei` · gear menu
- G PC
  - R `lab-pc` `기본` — `준비됨 · 데스크톱 잠김` — icon button `Windows App에서 열기`
  - R `test-arm` — `오프라인 · 2시간 전` — (no action)
- G 실행 중
  - R `build.ps1` — `lab-pc · 1:42` — 로그
  - R `Example.exe` — `lab-pc · 창 1개` — 중지…
- G 최근 (1 row max): `dotnet test` — `exit 1 · 3분 전`
- Native menu items: `Windows App에서 열기` · `PC 추가…` · `설정…  ⌘,` · `win:rei 종료  ⌘Q`
- 중지… opens alert: **실행을 중지할까요?** / `r-6d4 · Example.exe` / 먼저 정상 종료를 요청합니다. / P 중지 · 2 취소.
- Don't show: progress bars, log text, pause/resume controls (Windows-only).

### Menu-B.dc.html — 메뉴 막대 B (실행 중심)
Purpose: current run live, recent results with their distinct outcomes. RUN-02, RUN-03, UI-01.
- Header: device popup `lab-pc ● 준비됨 ⌄`
- G 지금: `build.ps1` · `1:42` · indeterminate bar (no %, length unknown) · last output line mono `Restoring packages…` · buttons 로그 · 취소…
- G 최근
  - `dotnet test` — `exit 1 · 214줄` (✕ ink, not red)
  - `창 캡처` — `PC 잠김 · 앱은 실행 중`
  - `migrate.ps1` — **결과 불명 · 연결 끊김** (red dot) — button 확인…
  - `build.ps1` — `✓ 41초`
- 확인… opens: **실행 결과 불명** / `migrate.ps1 · r-93b1e` / 실행됐는지 확인할 수 없습니다. 자동으로 다시 실행하지 않습니다. / buttons 로그 열기 · 확인함으로 표시. (No "다시 실행" button.)
- Don't show: percent complete, ETA, "성공" for started GUI apps.

### Menu-States.dc.html — 아이콘 + 상태 목록
- Icon variants (label under each): `평소` · `실행 중 (숫자)` · `일시 중지` · `확인 필요` (red point) · `오프라인/권한 없음` (dimmed)
- State rows: exactly the §4 matrix (label · one line · action). Red only on the STOP rows.

### Cli-A.dc.html / Cli-B.dc.html
Text in §3. Side notes (KO, 3 rows each):
- A: `첫 줄이 판정` — 성공이면 1줄 · `프로그램 실패와 win:rei 차단은 다른 기호` — ✕ exit N / ! id / ? id · `기계용` — `--json` (임시)
- B: `항목 위치가 늘 같음` — 사람이 훑기 쉬움 · `대신 길다` — 성공도 5줄

### Ex-Conflict.dc.html — 충돌 검토
Purpose: agent stops; a person decides per file. WS-05, WS-06.
- Left: agent terminal with the `workspace-conflict` receipt (§3) + caption: 에이전트는 어느 쪽도 고르지 않습니다.
- Mac window title `충돌 검토 — winrei-demo`
  - T **Windows에서 바뀐 파일 2개** · S lab-pc · 덮어쓰기 전에 멈췄습니다. 아무것도 실행하지 않았습니다.
  - File list: R `src/App/Settings.cs` — `양쪽 수정` · R `appsettings.json` — `Windows만 수정`
  - Diff (header `Mac ↔ lab-pc`, 3–6 lines)
  - Per-file choice (popup button, per selected file):
    - **Windows 사본 옆에 저장** — `Settings.cs.lab-pc로 Mac에 저장 · 직접 합치기` (extension kept non-compiling)
    - **Mac 버전 사용** — `lab-pc의 수정을 덮어씀`
    - **나중에** — `이 파일 때문에 실행은 계속 막힘`
  - Footer: 고른 뒤 에이전트가 다시 실행할 수 있습니다.
  - P **적용** · 2 닫기. If any file is "Mac 버전 사용", P label becomes **적용 (1개 덮어씀)**.
- Entry points: notification `lab-pc 충돌 2개 · 검토`, menu bar row, `winrei conflicts --open` (임시).
- Don't show: auto-merge, "모두 Mac으로" default, agent-side resolve.

### Ex-Settings.dc.html — 설정 › 기기
Purpose: everything about one PC, including revocation honesty. CON-03, CON-04, WS-01, WS-03, UI-03.
- Toolbar tabs: `기기` · `프로젝트` · `에이전트` · `로그` · `일반`
- Sidebar: `lab-pc  기본` · `test-arm  오프라인` · `media-pc  해제 대기` · `+` `−`
- Detail (grouped form, lab-pc):
  - R `이름` — field `lab-pc` · R `기본 PC` — toggle on
  - G 기기: R `시스템` — `Windows 11 Pro · x64` · R `ID` — `wr-3f9c…e21` (copy) · R `계정` — `dev`
  - G 상태 (footer: 3분 전 확인 · button 다시 확인):
    R `개발` — `준비됨` · R `데스크톱` — `잠김` · R `원격 데스크톱` — `꺼짐 · Windows App 없음`
  - G 프로젝트: R `~/src/winrei-demo` — `작업 공간 1.2 GB` — 정리…
    - 정리… alert: **작업 공간 정리** / lab-pc에서 이 프로젝트 사본과 빌드 캐시를 지웁니다. 다음 실행 때 다시 보냅니다. / P 정리 · 2 취소
  - G 민감 파일 허용 (footer: 다른 PC로는 넓어지지 않습니다.): R `.env.test` — `winrei-demo · lab-pc만` — 허용 취소
  - Bottom-left destructive: **페어링 해제…** → alert **페어링 해제** / lab-pc에서 이 Mac의 키를 삭제합니다. 다른 Mac은 영향 없습니다. / P 해제 · 2 취소
- media-pc selected (pending variant), top banner: **해제 대기** · PC에 닿지 않아 키가 아직 남아 있습니다. 이 Mac은 이미 사용하지 않습니다. · button 다시 시도
- Don't show: SSH config paths, key material, "해제됨" before remote confirmation.

---

## 3. CLI receipts (English)

Fixed per spec: command `winrei`, single synchronized `run`, `--gui --replace`. **Everything else (flags, field names,
exit numbers, paths, glyphs) is provisional.** Error ids are stable and language-independent.

Outcome glyphs (TTY only; plain mode prints the word): `✓` done · `✕` program exited non-zero · `!` win:rei refused/blocked, program not run · `?` unknown.
Red is used only on `✕`, `workspace-conflict`, `identity-changed` and `result-unknown` glyphs. Everything else is ink/steel.
Exit status (provisional): program code passed through; win:rei-level outcomes exit `125`, distinguished by id in stderr and `--json`.

### Option A — one line (recommended)
Shape: `<glyph> <outcome> · <pc> <arch> · <facts> · <run-id>` then at most 8 indented lines.
```
$ winrei run -- powershell -File build.ps1
✓ exit 0 · lab-pc x64 · 12 files synced · 41.2s · r-7f3a2

$ winrei run -- dotnet test
✕ exit 1 · lab-pc x64 · 2 files synced · 18.4s · r-81c0e
    Failed SettingsTests.SavesTheme [42 ms]
    Assert.Equal() Failure: Expected "dark", Actual "light"
    at SettingsTests.cs:line 42
  … truncated: last 3 of 214 lines · full log: winrei logs r-81c0e

$ winrei run --gui --replace -- '.\out\Example.exe'
✓ started · lab-pc x64 · 3 files synced · r-6d4 · replaced r-6d1 (closed gracefully)
  started is not ready: capture or inspect to verify

$ winrei screenshot r-6d4
✓ captured · lab-pc · window "Example" 1280×800 · r-6d4
  ~/Library/Caches/winrei/shots/r-6d4-1.png

$ winrei screenshot r-6d4
! desktop-locked · lab-pc · no image taken · r-6d4 still running
  unlock lab-pc, or open it: winrei desktop

$ winrei run -- go test ./...
! paused · lab-pc · nothing sent or started · not retried
  resume on lab-pc (tray › Resume)

$ winrei run -- dotnet build
! transfer-failed · lab-pc · nothing started
  names collide on Windows: docs/README.md, docs/Readme.md
  rename one on the Mac, then run again

$ winrei run -- dotnet test
! target-ambiguous · nothing sent
  2 paired PCs, no default: lab-pc (x64), test-arm (arm64)
  choose one: winrei run --pc lab-pc -- dotnet test

$ winrei run -- dotnet build
✕ workspace-conflict · lab-pc · nothing sent or started
  2 managed files changed on Windows: src/App/Settings.cs, appsettings.json
  a person must choose in win:rei: winrei conflicts --open
  agents: do not overwrite; ask the user

$ winrei run -- powershell -File migrate.ps1
? result-unknown · lab-pc · r-93b1e · link lost at 0:37
  the command may have run; not retried
  check later: winrei status r-93b1e

$ winrei status r-93b1e
✓ exit 0 · lab-pc x64 · 1m12s · r-93b1e · recovered after reconnect
```
Rules: success = exactly one line (two for `--gui`). Stdout that *is* the requested result prints above the receipt, unchanged.
Excerpt = tail of combined output, no framework parsing; always say `truncated` and how many lines. Missing log prints `log: none (not retained)`, never an empty excerpt.

### Option B — key-value (alternative)
Fields, fixed order: `result` `pc` `source` `time` `output` `run` `next` (empty fields omitted).
```
$ winrei run -- powershell -File build.ps1
result  passed · exit 0
pc      lab-pc · x64
source  12 files synced · verified
time    41.2s
run     r-7f3a2

$ winrei run -- dotnet test
result  failed · exit 1
pc      lab-pc · x64
source  2 files synced · verified
time    18.4s
output  last 3 of 214 lines (truncated)
          Failed SettingsTests.SavesTheme [42 ms]
          Assert.Equal() Failure: Expected "dark", Actual "light"
          at SettingsTests.cs:line 42
run     r-81c0e · winrei logs r-81c0e

$ winrei screenshot r-6d4
result  blocked · desktop-locked
pc      lab-pc
output  no image taken · r-6d4 still running
next    unlock lab-pc, or: winrei desktop
```
Other cases map 1:1: `result blocked · paused` / `result blocked · transfer-failed` / `result blocked · target-ambiguous` /
`result stopped · workspace-conflict` / `result unknown · result-unknown`; `next` carries the A-option hint line.

### Stable error ids (names provisional until frozen; meaning fixed)
`paused` · `desktop-locked` · `desktop-unavailable` · `window-unavailable` · `transfer-failed` · `target-ambiguous` ·
`pc-offline` · `host-unresponsive` · `identity-changed` · `workspace-conflict` · `replace-ambiguous` · `result-unknown` · `auth-unknown`.

---

## 4. Device state matrix

Severity: **OK** (steel) · **INFO** (neutral, animated only for running) · **ATTN** (needs a human step, native yellow/ink, never red) · **STOP** (brand red; safety stop, human decision). Red appears only for STOP and the current journey step.

| State | Label KO / EN | One line (KO) | Action | Sev | CLI id |
|---|---|---|---|---|---|
| Ready | 준비됨 / Ready | 명령과 파일 왕복이 확인됐습니다. | — | OK | — |
| Running | 실행 중 2 / 2 running | lab-pc에서 2개가 실행 중입니다. | 로그 | INFO | — |
| Desktop locked | 데스크톱 잠김 / Desktop locked | 빌드는 됩니다. 창 확인만 기다립니다. | Windows App에서 열기 | ATTN | desktop-locked |
| Paused | 일시 중지됨 / Paused | PC에서 멈췄습니다. 재개도 PC에서 합니다. | (none on Mac) | ATTN | paused |
| Host not responding | Host 응답 없음 / Host not responding | 일시 중지가 아닙니다. 새 실행은 시작하지 않습니다. | 다시 확인 | ATTN | host-unresponsive |
| Identity changed | 기기 ID 불일치 / Identity changed | 페어링한 lab-pc가 아닙니다. 아무것도 보내지 않았습니다. | 다시 페어링… | STOP | identity-changed |
| Unpair pending | 해제 대기 / Unpair pending | 키가 아직 PC에 남아 있습니다. 이 Mac은 쓰지 않습니다. | 다시 시도 | ATTN | — |
| Offline | 오프라인 / Offline | 마지막 연결 2시간 전. 다른 PC로 보내지 않습니다. | 다시 확인 | INFO | pc-offline |
| Local network permission | 네트워크 권한 필요 / Local Network access needed | macOS가 주변 PC 검색을 막고 있습니다. | 시스템 설정 열기 | ATTN | — |

Menu bar icon: OK = plain mark; INFO running = mark + count; ATTN = mark + small dot (ink); STOP = red point; paused = pause bars;
offline/permission = dimmed. If several states apply, icon shows the most severe; the menu lists all.

---

## 5. Edge rules (as UI copy)

| Rule | Spec | Where | Copy (KO) | CLI |
|---|---|---|---|---|
| Never redirect to another PC | CON-04 | offline/ambiguous rows, receipts | 다른 PC로 보내지 않았습니다. | `nothing sent` |
| Never auto-retry uncertain commands | CON-06, RUN-03 | result-unknown dialog | 자동으로 다시 실행하지 않습니다. | `not retried` |
| Unknown is never pass | RUN-03 | Menu-B, status | 결과 불명 (never 완료/실패) | `?` glyph |
| Pause/resume only on the PC | CON-05 | Mac paused state, tray | 재개는 lab-pc에서만 할 수 있습니다. | `resume on lab-pc` |
| Paused ≠ Host trouble ≠ closed settings | CON-05 | Menu-States | 일시 중지가 아닙니다. | distinct ids |
| Discovery ≠ access | CON-01 | Mac-2 | PC에 win:rei가 설치돼 있어야 합니다. | — |
| Ready only after round trip | CON-02 | Mac-4, Settings | 개발 준비됨 (only then) | — |
| Authority is stated before approval | CON-03 | Mac-3, Win-2 | 샌드박스가 아닙니다. | — |
| Unpair is not done until the PC confirms | CON-03 | Settings | 해제 대기 | — |
| Identity change stops everything | CON-04 | menu, receipts | 아무것도 보내지 않았습니다. | `identity-changed` |
| Conflicts are human-only | WS-05 | Ex-Conflict | 에이전트는 어느 쪽도 고르지 않습니다. | `agents: do not overwrite` |
| Replace only the owned instance | RUN-04 | receipts | — | `replace-ambiguous · nothing stopped` |
| Started ≠ ready; exit code ≠ visual pass | RUN-02, UI-01 | receipts, Menu-B | 시작됨 (never 성공 for GUI) | `started is not ready` |
| No old or whole-screen image fallback | UI-02 | screenshot | 이미지를 찍지 않았습니다. | `no image taken` |
| Disconnect ≠ cancel | RUN-04 | Menu, CLI | 연결이 끊겨도 실행은 계속됩니다. | — |
| Sensitive exceptions never widen | WS-03 | Settings | 다른 PC로는 넓어지지 않습니다. | — |
| Truncation is explicit | RUN-05 | receipts | — | `truncated: last N of M lines` |
| Quitting the menu app leaves CLI working | PKG-01 | quit menu tooltip | 종료해도 winrei 명령은 작동합니다. | — |

Untested: copy lengths are estimated, not measured in rendered macOS/WinUI controls; verify ≤ 1 line at 13 px in each board.
