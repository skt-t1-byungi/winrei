# 설계 결정 색인 · Q1–Q105

[사양 지도](README.md) · [출시 범위](roadmap.md) · [변경 절차](../CONTRIBUTING.md)

최종 답변을 기준으로 재구성한 한국어 색인입니다. 같은 질문 번호의 초기 제안과 수정안이 다르면 **마지막으로 승인한 답변**을 반영했습니다. 특히 Q60~72는 재설계본입니다. 아이디어와 실제 출시 범위를 구분하려면 연결된 영문 사양과 로드맵을 확인하세요.

**라운드 전체에 적용되는 결정** — 사용자 경험을 최우선으로 하고 안전과 데이터 보존을 지킵니다. 개발 방법은 AI와 기존 프로젝트가 정합니다. 같은 사용 경험을 제공할 수 있다면 CLI, 공통 코어, Host, GUI 모두 Go를 우선합니다. 기존 도구의 재사용이 사용자의 수동 설정 부담으로 이어지지 않게 합니다. [기술 설계](architecture.md)

**후속 결정 [D-001](changes.md#subsequent-decisions)** — Mac 앱과 Windows Host의 화면은 [MyGo Native UI](architecture.md#mygo-native-ui)로 구현합니다. 사용자가 빌드하는 프로젝트의 기술 선택은 그대로 유지합니다.

**후속 결정 [D-002](changes.md#subsequent-decisions)** — 사용성을 위해 Windows에서 [현재 로그인한 계정](wire-v1.md#account-selection)을 기본으로 사용합니다. 관리자 계정도 별도 동의 없이 허용하되 설치와 승인 화면에서 위험을 알립니다. 관리자 계정에서는 승인한 Mac이 PC 전체를 제어할 수 있습니다.

**후속 결정 [D-003](changes.md#subsequent-decisions)** — Windows 네트워크 설정을 "개인"으로 바꾸게 하지 않습니다. 설치할 때 [승인한 네트워크](wire-v1.md#approved-network)에서만 연결을 받습니다.

**후속 결정 [D-004](changes.md#subsequent-decisions)** — 페어링 승인 때 긴 키 지문 대신 양쪽 화면의 [여섯 글자 확인 문자](wire-v1.md#check-value)를 비교하고 양쪽에서 각각 확인합니다. 여섯 자리 코드와 헷갈리지 않게 숫자를 쓰지 않습니다. 고정한 키와 접속 권한은 계속 전체 키로 확인합니다.

**후속 결정 [D-005](changes.md#subsequent-decisions)** — 정상 종료 요청으로 멈추지 않는 작업은 `cancel --force`로 그 작업과 자식 프로세스만 강제로 끝냅니다. 페어링이 끝난 뒤 Mac의 실제 이름을 승인한 PC에만 보내며, [표시용](wire-v1.md#mac-name)으로만 씁니다.

**후속 결정 [D-006](changes.md#subsequent-decisions)** — 비공개로 쓰는 동안은 AI 보안 검토를 인정하고 `main`에서 새 기기 페어링을 켭니다. 페어링에 쓰는 암호 라이브러리는 외부 감사를 받은 적이 없습니다. 공개 배포 전에는 [사람의 보안 검토](wire-v1.md#review-status)를 반드시 받습니다.

**후속 결정 [D-008](changes.md#subsequent-decisions)** — PC에 뜬 여섯 자리 코드를 Mac에 입력하면 [바로 연결합니다](spec/connection.md#con-02). 글자 비교(D-004)와 PC의 승인은 없앱니다. 허용되는 권한과 바뀔 PC는 코드를 쓰기 전에 보여 주고, 연결된 Mac은 PC에서 바로 끊을 수 있습니다. 같은 네트워크에서 2분 안에 코드를 본 사람이 끼어들 수 있다는 위험은 받아들였습니다. 코드를 모르고 찍어서 맞힐 확률은 코드 하나에 100만분의 5입니다. 통신 형식은 그대로입니다.

**후속 결정 [D-009](changes.md#subsequent-decisions)** — PC 이름은 개인 네트워크에서는 Windows 컴퓨터 이름, 공용 네트워크에서는 `Windows PC 7K2M`처럼 [구분되는 이름](wire-v1.md#pc-name)으로 알립니다. 연결한 Mac에는 컴퓨터 이름을 알려 주고, Mac에서 다른 이름으로 바꿀 수 있습니다.

**후속 결정 [D-010](changes.md#subsequent-decisions)** — 등록된 Mac이 없으면 일시 중지 상태에서도 [‘Mac 연결’](spec/connection.md#con-02) 하나로 접근을 재개하고 코드를 엽니다. 앱에서는 페어링 대신 연결 코드, 연결, 연결 해제라고 씁니다. 키 지문은 화면에서 없앱니다.

**후속 결정 [D-011](changes.md#subsequent-decisions)** — 충돌한 파일마다 [Mac 버전이나 PC 버전](spec/workspace.md#ws-05)을 골라 한 번에 적용합니다. 바뀌는 파일의 이전 버전은 먼저 Mac의 휴지통에 넣고, 넣지 못하면 아무것도 바꾸지 않습니다. WinRei가 보내지 않은 파일은 그 파일을 직접 골랐을 때만 바꿉니다.

**후속 결정 [D-012](changes.md#subsequent-decisions)** — Windows 설치는 [Windows 승인 한 번](spec/distribution.md#pkg-02)으로 끝나고, 창은 문제가 있을 때만 뜹니다. 관리자 계정과 공용 네트워크 주의는 코드 화면에서 알립니다. Host는 Windows 언어를 따르고, 로그인하거나 잠금을 풀면 트레이 아이콘만 돌아옵니다.

**후속 결정 [D-013](changes.md#subsequent-decisions)** — 원격 데스크톱은 PC에서 켜져 있고 이 Mac에서 응답할 때만 [사용 가능](spec/desktop.md#ui-03)으로 봅니다. WinRei가 대신 켜지 않습니다.

**후속 결정 [D-014](changes.md#subsequent-decisions)** — CLI는 사람에게 [짧은 글](spec/execution.md#run-05)로, `--json`을 붙이면 JSON으로 답합니다. 긴 출력은 끝부분을 남기고, 비밀은 값만 가립니다. 결과에 PC 이름과 다음에 할 일을 적습니다.

**후속 결정 [D-015](changes.md#subsequent-decisions)** — [첫 PC가 기본 PC](spec/connection.md#con-04)가 됩니다. 기본 PC의 연결을 해제해도 다른 PC로 저절로 바뀌지 않고, 다음 명령이 멈춰서 고르게 합니다.

**후속 결정 [D-020](changes.md#subsequent-decisions)** — 사람의 보안 검토 없이 소스와 첫 알파를 공개합니다. D-006에서 공개 전에 받기로 한 조건을 바꾼 것입니다. 연결과 설치 코드를 AI만 검토했다는 사실은 [보안 문서](../SECURITY.md#known-limits)와 홈페이지에 밝힙니다. 사람의 검토는 남은 일로 둡니다.

**후속 결정 [D-021](changes.md#subsequent-decisions)** — .NET의 빌드 서버는 [명령마다 끕니다](spec/execution.md#run-02). 끝난 명령의 빌드 서버가 프로젝트를 몇 분씩 붙잡았기 때문입니다. 다른 빌드도 함께 쓰는 서버라서 찾아서 끝내지는 않습니다. PC나 프로젝트에서 켜 두면 그 설정을 따릅니다. 이 변경의 PR을 병합하면 승인한 것으로 봅니다.

**후속 결정 [D-022](changes.md#subsequent-decisions)** — 잠기지 않은 PC의 화면이 꺼져 있으면 [캡처하기 전에 켭니다](spec/desktop.md#ui-02). 화면이 꺼진 동안에는 WPF 같은 앱이 창을 그리지 않아 캡처가 거절되거나 옛 그림이 나왔습니다. 잠긴 PC는 깨우지 않습니다. 이 변경의 PR을 병합하면 승인한 것으로 봅니다.

**후속 결정 [D-023](changes.md#subsequent-decisions)** — Q98에서 미룬 [Windows 앱 QA](roadmap.md#next-release-after-v010-alpha4)를 다음 출시에 포함합니다. 실행할 때 UI 요소 조작을 허용하고 마우스와 키보드 입력은 따로 허용합니다. 요소나 캡처 이미지의 좌표로 대상을 지정합니다. 브라우저 자동화는 제외합니다.

**검토 중 [D-024](changes.md#subsequent-decisions)** — Q67의 [실시간 전송](cli.md#live-sync)은 Mac 원본으로 실행한 작업에서만 선택합니다. 실행할 때 허용하고 같은 작업 ID로 한 번 보내거나 감시합니다. 감시를 끝내도 앱은 계속 실행합니다. 이미 확인한 파일을 바꿀 때는 그 파일만 다시 읽고 확인한 경로를 표시합니다. 감시가 끊기거나 주기 검사 시점이 되면 전체를 다시 확인합니다. 파일을 확인한 뒤 앱이 바뀐 내용을 읽었는지 따로 확인합니다. Windows 원본과 출시 시점은 별도입니다.

## 1. 제품의 목적과 원칙

| 번호 | 결정 | 관련 사양 |
|---|---|---|
| Q1 | Windows 개발 지식이 적은 맥 사용자도 자기 PC를 활용한다. | [PRD-01](spec/product.md#prd-01) |
| Q2 | 맥과 Windows PC를 보유한 개인 개발자를 우선한다. | [PRD-01](spec/product.md#prd-01) |
| Q3 | AI와 사람이 같은 CLI를 쓰며 AI 없이도 핵심 기능이 작동한다. | [PRD-02](spec/product.md#prd-02) |
| Q4 | Windows 전용, 크로스플랫폼, 호환성 검증을 동등하게 지원한다. | [PRD-01](spec/product.md#prd-01) |
| Q5 | 첫 연결 방향은 Mac에서 Windows로 한정한다. | [PRD-01](spec/product.md#prd-01) |
| Q6 | 언어, IDE, 프레임워크, 빌드 시스템에 종속되지 않는다. | [PRD-02](spec/product.md#prd-02) |
| Q7 | 기본 원본은 맥에 두고 Windows에서는 실행용 사본을 쓴다. | [WS-01](spec/workspace.md#ws-01) |
| Q8 | 소유한 실물 Windows PC에서 먼저 검증한다. | [PRD-01](spec/product.md#prd-01) |
| Q9 | 자체 계정이나 중계 서버가 없어도 LAN에서 작동한다. | [PRD-05](spec/product.md#prd-05) |
| Q10 | Windows 전용 경량 구성 요소를 둔다. 설치 필수는 Q63에서 확정했다. | [PKG-02](spec/distribution.md#pkg-02) |
| Q11 | 장기적으로 AI가 코드를 수정하고 실행과 시각 검증을 반복한다. | [UI-04](spec/desktop.md#ui-04) · [RUN-05](spec/execution.md#run-05) |
| Q12 | 데이터 손실, 무단 실행, 잘못된 성공 판정을 허용하지 않는다. | [PRD-03](spec/product.md#prd-03) |
| Q13 | 기존 검증된 기술을 활용하고 기능 중복을 줄인다. | [PRD-02](spec/product.md#prd-02) |
| Q14 | 설치, 복구, 제거, 문서화가 가능한 독립 제품을 만든다. 받은 파일을 지운 뒤에도 Windows 설정의 설치된 앱에서 제거할 수 있게 한다. | [PKG-02](spec/distribution.md#pkg-02) · [PKG-05](spec/distribution.md#pkg-05) |
| Q15 | 무료 오픈소스로 공개하는 것을 목표로 한다. | [PKG-05](spec/distribution.md#pkg-05) |

## 2. 제품 구성과 사용 경험

| 번호 | 결정 | 관련 사양 |
|---|---|---|
| Q16 | Mac CLI·GUI, Windows Host, 공통 스킬을 한 제품으로 제공한다. | [PKG-01](spec/distribution.md#pkg-01) · [PKG-02](spec/distribution.md#pkg-02) · [PKG-03](spec/distribution.md#pkg-03) |
| Q17 | 설정이 끝나면 일상적인 개발은 AI 또는 터미널에서 진행한다. | [PRD-02](spec/product.md#prd-02) |
| Q18 | SSH 키나 포트를 직접 다루지 않는 연결 경험을 제공한다. | [CON-02](spec/connection.md#con-02) |
| Q19 | Windows EXE 하나로 설치하고 명령행 설치도 고려한다. | [PKG-02](spec/distribution.md#pkg-02) |
| Q20 | Mac은 DMG만 배포한다. Homebrew와 별도 CLI 설치는 제외한다. | [PKG-01](spec/distribution.md#pkg-01) |
| Q21 | 기존 환경을 진단하고 승인된 필수 항목만 변경한다. | [PKG-02](spec/distribution.md#pkg-02) |
| Q22 | 프로젝트 SDK는 필요한 시점에 AI가 선택하고 기존 도구로 설치한다. | [PRD-02](spec/product.md#prd-02) |
| Q23 | 자체 변경 내역을 기록하고 선택적으로 원상복구한다. | [PKG-02](spec/distribution.md#pkg-02) |
| Q24 | 주변 PC를 자동 탐색하고 호스트명이나 IP 입력을 지원한다. | [CON-01](spec/connection.md#con-01) |
| Q25 | 외부에서는 기존 VPN과 Tailscale 경로를 활용한다. | [PRD-05](spec/product.md#prd-05) |
| Q26 | 여러 PC를 등록하고 OS와 아키텍처를 구분한다. | [CON-04](spec/connection.md#con-04) |
| Q27 | 한 PC에 연결한 여러 맥의 인증과 해제를 분리한다. | [CON-03](spec/connection.md#con-03) |
| Q28 | 사람이 화면을 직접 확인할 때 Microsoft Windows App을 활용한다. | [UI-03](spec/desktop.md#ui-03) |
| Q29 | 선택적 프로젝트 설정과 로컬 기기·인증 설정을 구분한다. | [WS-01](spec/workspace.md#ws-01) |
| Q30 | 설정 파일이 없어도 즉시 사용할 수 있다. | [WS-01](spec/workspace.md#ws-01) |
| Q31 | AI가 프로젝트 요구사항과 빌드 방법을 판단한다. | [PRD-02](spec/product.md#prd-02) |
| Q32 | Git 저장소가 아닌 디렉터리도 지원한다. | [WS-01](spec/workspace.md#ws-01) |
| Q33 | Windows 원본 직접 개발은 후속 지원하며 맥 사본 동기화를 적용하지 않는다. | [WS-07](spec/workspace.md#ws-07) |
| Q34 | Claude Code와 Codex를 동등하게 지원한다. | [PKG-03](spec/distribution.md#pkg-03) |
| Q35 | 사용자별 공통 스킬을 한 번 설치한다. | [PKG-03](spec/distribution.md#pkg-03) |
| Q36 | MCP와 전용 확장 계층은 제외한다. | [PRD-02](spec/product.md#prd-02) |
| Q37 | 자연어 요청과 명시적인 스킬 호출을 모두 안내한다. | [PKG-03](spec/distribution.md#pkg-03) |
| Q38 | 도구 호출과 LLM 컨텍스트 사용량을 최소화한다. | [RUN-05](spec/execution.md#run-05) |

## 3. 책임 분리

| 번호 | 결정 | 관련 사양 |
|---|---|---|
| Q39 | 연결, 동기화, 실행, 결과 회수, 환경 조회에 집중한다. | [PRD-02](spec/product.md#prd-02) |
| Q40 | 빌드·테스트·배포 전용 명령 대신 범용 run을 제공한다. | [RUN-01](spec/execution.md#run-01) |
| Q41 | 맥 앱과 CLI는 같은 코어와 설치본을 공유한다. | [PKG-01](spec/distribution.md#pkg-01) |
| Q42 | Mac GUI를 닫아도 CLI를 사용할 수 있다. | [PKG-01](spec/distribution.md#pkg-01) |
| Q43 | Host는 설정, 승인, 실행 관리와 데스크톱 기능을 맡고 OS 기능을 활용한다. | [PKG-02](spec/distribution.md#pkg-02) · [CON-03](spec/connection.md#con-03) |
| Q44 | 설정 창 종료나 장애와 명시적 접근 중지를 구분한다. 중지 상태의 우회는 금지한다. | [CON-05](spec/connection.md#con-05) |
| Q45 | WinRei는 환경 정보를 제공하고 AI가 필요한 조치를 선택한다. | [PRD-02](spec/product.md#prd-02) |
| Q46 | 자체 SDK 목록이나 패키지 관리자를 만들지 않는다. | [PRD-02](spec/product.md#prd-02) |
| Q47 | 공통 스킬 디렉터리를 두 클라이언트에 연결한다. 고객 프로젝트 지침은 수정하지 않는다. | [PKG-03](spec/distribution.md#pkg-03) |
| Q48 | 스킬을 짧게 유지하고 특수 옵션은 필요할 때만 조회한다. | [PKG-03](spec/distribution.md#pkg-03) |
| Q49 | 전송부터 결과까지 한 번의 CLI 호출로 처리한다. | [RUN-01](spec/execution.md#run-01) |
| Q50 | 오류와 실행 결과를 간결하게 반환하고 필요하면 원문을 조회한다. | [RUN-05](spec/execution.md#run-05) |
| Q51 | 프로젝트 설정에서 build, test, run 정의를 제외한다. | [WS-01](spec/workspace.md#ws-01) |
| Q52 | 별도 init 없이 시작한다. | [WS-01](spec/workspace.md#ws-01) |
| Q53 | 원본 위치에 따라 전송만 달라지고 실행과 결과 회수 경로는 공유한다. | [WS-07](spec/workspace.md#ws-07) |
| Q54 | 원격 작업 공간과 프로젝트 자체 캐시를 재사용한다. | [WS-05](spec/workspace.md#ws-05) |
| Q55 | 동일 작업 공간의 충돌을 막고 독립 작업은 병행한다. | [WS-06](spec/workspace.md#ws-06) |
| Q56 | 기본 최소 권한을 유지하고 필요한 권한 상승은 별도로 승인한다. | [CON-03](spec/connection.md#con-03) |
| Q57 | 기존 Windows 계정을 우선한다. 자체 계정 생성·관리를 강제하지 않는다. | [CON-03](spec/connection.md#con-03) |
| Q58 | 저장소는 임의 실행, 대상 변경, 인증이나 경로 권한을 결정할 수 없다. | [WS-01](spec/workspace.md#ws-01) · [CON-04](spec/connection.md#con-04) |
| Q59 | 텔레메트리와 필수 가입을 제외한다. 진단 정보는 명시적으로만 내보낸다. | [PRD-05](spec/product.md#prd-05) |

## 4. 첫 연결과 개발 흐름

| 번호 | 결정 | 관련 사양 |
|---|---|---|
| Q60 | WinRei가 여섯 자리 코드로 페어링한다. 양쪽 승인은 [D-008](changes.md#subsequent-decisions)로 없앴다. | [CON-02](spec/connection.md#con-02) |
| Q61 | 시스템 변경사항을 보여주고 가능한 범위에서 한 번의 승인으로 설치한다. | [PKG-02](spec/distribution.md#pkg-02) |
| Q62 | 기존 사용자 계정을 우선하고 관리자 권한 문제는 안전하게 처리한다. | [CON-03](spec/connection.md#con-03) |
| Q63 | Windows Host 설치는 필수다. IP 입력과 기존 SSH 재사용은 Host 없는 연결을 허용하지 않는다. | [CON-01](spec/connection.md#con-01) |
| Q64 | 재부팅이나 주소 변경 후 등록된 신원을 확인하고 재연결한다. | [CON-04](spec/connection.md#con-04) |
| Q65 | 지원하는 환경의 절전 해제는 후속 기능으로 제공한다. | [CON-06](spec/connection.md#con-06) |
| Q66 | 일반 프로젝트는 별도 등록 없이 실행 공간을 준비한다. 전송 범위가 불분명할 때만 확인한다. | [WS-01](spec/workspace.md#ws-01) · [WS-02](spec/workspace.md#ws-02) |
| Q67 | 실행 전 동기화가 기본이다. 실시간 감시는 후속 선택 기능이다. | [WS-04](spec/workspace.md#ws-04) · [WS-07](spec/workspace.md#ws-07) |
| Q68 | 민감 파일은 기본 제외하고 전송 허용 범위를 사용자가 선택한다. | [WS-03](spec/workspace.md#ws-03) |
| Q69 | Windows 생성물은 요청한 결과만 가져온다. | [RUN-05](spec/execution.md#run-05) |
| Q70 | Windows 쪽 소스 변경을 감지하고 비교, 회수, 덮어쓰기 선택을 제공한다. | [WS-05](spec/workspace.md#ws-05) |
| Q71 | 맥의 연결이 끊겨도 원격 작업을 유지하고 결과를 회수한다. | [RUN-03](spec/execution.md#run-03) |
| Q72 | 안전한 복구는 자동화하고 실행 여부가 불명확한 작업을 중복 실행하지 않는다. | [CON-06](spec/connection.md#con-06) · [RUN-03](spec/execution.md#run-03) |

## 5. 프로세스와 데스크톱

| 번호 | 결정 | 관련 사양 |
|---|---|---|
| Q73 | Host 설정 창을 닫아도 필요한 백그라운드 기능은 유지한다. | [PKG-02](spec/distribution.md#pkg-02) |
| Q74 | 로그인 전과 잠금 상태에도 가능한 작업을 진행하고 화면 검증만 보류한다. | [UI-01](spec/desktop.md#ui-01) |
| Q75 | 일시 중지는 새 작업과 화면 조작을 차단한다. 진행 중인 앱·빌드, 개인 SSH와 RDP는 유지한다. | [CON-05](spec/connection.md#con-05) |
| Q76 | 장기 프로세스에 실행 ID를 부여하고 상태를 조회한다. | [RUN-02](spec/execution.md#run-02) |
| Q77 | 별도 restart 없이 run --gui --replace로 관리 중인 동일 작업 공간의 인스턴스만 교체한다. | [RUN-04](spec/execution.md#run-04) |
| Q78 | 사용자의 취소와 네트워크 단절을 구분한다. | [RUN-04](spec/execution.md#run-04) |
| Q79 | 장기 목표는 UI 요소 기반 조작까지다. 시나리오와 판정은 AI가 담당한다. | [UI-04](spec/desktop.md#ui-04) |
| Q80 | 대상 창과 관련 대화상자만 기본 접근 범위에 포함한다. | [UI-02](spec/desktop.md#ui-02) |
| Q81 | 실제 사용자의 입력을 보호하고 충돌하면 조작을 멈춘다. | [UI-04](spec/desktop.md#ui-04) |
| Q82 | 접근 불가 시 완료된 결과를 보존하고 미검증 단계만 이어간다. | [UI-01](spec/desktop.md#ui-01) |
| Q83 | 요소 상태, 영역, 창 순으로 필요한 정보만 요청할 수 있게 한다. | [UI-04](spec/desktop.md#ui-04) |
| Q84 | 명시적 대상, 로컬 프로젝트 지정, 사용자 기본값 순으로 적용한다. | [CON-04](spec/connection.md#con-04) |
| Q85 | 후속 병렬 테스트에서는 기기별 실행 결과를 분리한다. | [CON-07](spec/connection.md#con-07) |

## 6. 플랫폼과 배포

| 번호 | 결정 | 관련 사양 |
|---|---|---|
| Q86 | Apple Silicon macOS 14 이상이 기본이고 15 이상에서 전체 경험을 검증한다. | [PRD-04](spec/product.md#prd-04) |
| Q87 | Windows 11 x64 우선, Home은 RDP 제외, ARM64는 실기기 확인 후 지원한다. | [PRD-04](spec/product.md#prd-04) |
| Q88 | 제품용 런타임은 설치본에 포함한다. | [PKG-04](spec/distribution.md#pkg-04) |
| Q89 | 맥에서 첫 실행 시 CLI와 감지한 AI 클라이언트의 스킬을 설정한다. | [PKG-01](spec/distribution.md#pkg-01) · [PKG-03](spec/distribution.md#pkg-03) |
| Q90 | Mac은 메뉴 막대와 필요할 때 여는 설정 창 중심으로 설계한다. | [PKG-01](spec/distribution.md#pkg-01) |
| Q91 | 맥에서 Windows Host까지 조율하는 업데이트는 후속 제공한다. | [PKG-06](spec/distribution.md#pkg-06) |
| Q92 | 업데이트를 안내하고 승인 후 적용한다. 진행 작업과 복구 가능성을 보호한다. | [PKG-06](spec/distribution.md#pkg-06) |
| Q93 | 기존 Apple 계정으로 서명·공증한다. Windows 유료 서명은 제외하며 업데이트 검증은 독립적으로 유지한다. | [PKG-05](spec/distribution.md#pkg-05) · [PKG-06](spec/distribution.md#pkg-06) |
| Q94 | 외부 서버 없이 설치된 제품의 연결과 개발이 가능해야 한다. | [PRD-05](spec/product.md#prd-05) |
| Q95 | 영어·한국어 GUI와 README, 영어 기반 CLI와 공통 스킬을 제공한다. 일본어와 중국어 간체·번체는 [D-019](changes.md)에서 더했다. | [PKG-04](spec/distribution.md#pkg-04) |

## 7. 출시와 검증

| 번호 | 결정 | 관련 사양 |
|---|---|---|
| Q96 | 공개 알파는 설치부터 Windows 앱 빌드와 대상 창 캡처까지 완결한다. | [출시](roadmap.md) |
| Q97 | 기반 검증, 온보딩, 실행 안정화, GUI와 AI, 출시 준비, 후속 확장 순으로 개발한다. | [출시](roadmap.md) |
| Q98 | 첫 버전은 창 관리와 캡처까지다. 입력과 요소 조작은 후속이다. | [UI-02](spec/desktop.md#ui-02) · [UI-04](spec/desktop.md#ui-04) |
| Q99 | 상시 동기화, Windows 원본, 깨우기, 병렬 실행, 통합 업데이트는 후속이다. | [출시](roadmap.md) |
| Q100 | 자체 개발에 WinRei를 사용하고 테스트 Host는 기존 연결에서 분리한다. | [출시](roadmap.md) |
| Q101 | 여러 기술 스택으로 검증하고 테스트 전용 로직을 제품에 넣지 않는다. | [검증](acceptance.md) |
| Q102 | 온보딩과 반복 속도, 호출 수, 정확성 목표를 실측한다. | [검증](acceptance.md) |
| Q103 | 비공개 개발과 내부 검증 뒤 공개 알파로 전환한다. 실제 공개는 별도 승인한다. | [PKG-05](spec/distribution.md#pkg-05) |
| Q104 | MIT 라이선스를 적용하고 포함된 의존성은 별도 점검한다. | [PKG-05](spec/distribution.md#pkg-05) |
| Q105 | 제품명은 WinRei(윈레이), CLI와 스킬은 winrei로 확정한다. | [제품](../README.md) |
