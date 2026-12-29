# WinRei · 윈레이

[English](README.md) · [결정 색인](docs/decisions.md) · [사양 지도](docs/README.md) · [출시 검증표](docs/acceptance.md)

맥에서 코드를 편집하고, 내 Windows PC에서 빌드와 실행 결과를 확인하는 도구입니다.
Claude Code, Codex, 터미널 사용자가 같은 CLI를 사용합니다.

> **비공개 미리보기** 단계입니다. [실제 Mac과 Windows PC](docs/first-pair.md)에서
> 여섯 자리 코드로 연결하고 Go 앱을 빌드해 수정 전후의 창을 캡처했습니다.
> 페어링 보안은 AI만 검토했습니다. 사람의 보안 검토와 [출시 검증](docs/acceptance.md)이 남아 있습니다.

## 처음 연결하기

초기 대상은 macOS 14 이상을 쓰는 Apple Silicon Mac과 Windows 11 x64 PC입니다.
두 기기에서 같은 버전의 WinRei를 사용하고, 프로젝트에 필요한 개발 도구는 PC에 설치하세요.

1. **Windows**에서 처음 [PC용 Host를 설치](packaging/windows/README.md)할 때는
   설치 파일이 있는 폴더에서 PowerShell을 열고 `.\WinRei-Setup.exe --machine-install`을 실행하세요.
   서비스와 로그인 시작 항목, 방화벽 변경 내용을 확인하고 승인하세요.
   **서명되지 않은 EXE**이므로 Windows에서 차단하면 기기의 보안 정책을 따르세요.
   기존 Host가 있다면 설치 안내에서 업데이트 절차를 확인하세요.
2. **Mac**에서 [WinRei.dmg](docs/development.md#mac-preview)를 열고 WinRei를
   응용 프로그램 폴더에 복사해 실행하세요. CLI와 사용할 에이전트를 선택해 설치하세요.
   재빌드 후에도 연결을 유지하려면 [Developer ID로 서명한 앱과 CLI](packaging/macos/README.md)를 사용하세요.
   비공개 DMG 자체는 서명과 공증을 거치지 않았습니다.
3. **페어링**하려면 Mac 앱에서 PC를 선택하세요. Windows에서 접근이 일시 중지된 경우 **접근 재개**를 누르세요.
   Windows에서 **새 Mac 연결**을 누르고 창을 열어 둔 채 2분 안에 Mac 앱에 코드를 입력하세요.
   코드만으로 접근 권한이 생깁니다. 채팅에 코드를 남기지 말고 Windows에 표시된 Mac 이름을 확인하세요.
4. **연결 확인**은 PC 한 대를 연결한 뒤 Mac 터미널에서 `winrei inspect`를 실행하세요.
   Windows에서 명령을 실행하고 임시 파일을 주고받을 수 있는지 점검합니다.

## 한 번 연결한 뒤의 개발 흐름

이후 맥에서 AI에게 “이 변경을 Windows에서 빌드하고 설정 창을 보여줘”라고 요청하면 다음 순서로 진행합니다.

1. AI가 프로젝트의 기존 빌드 명령을 선택합니다.
2. WinRei가 커밋 전 변경분을 포함해 전송할 파일을 골라 보내고 Windows에서 명령을 실행합니다.
3. AI가 결과와 필요한 로그를 읽고 앱을 실행합니다.
4. WinRei가 대상 창을 캡처합니다. 원격 데스크톱을 사용할 수 있다면 맥의 Windows App에서 직접 조작할 수 있습니다.

화면이 잠겨 캡처할 수 없다면 빌드 결과는 보존하고 화면 검증을 보류합니다.
[CLI 안내](docs/cli.md)와 [예제 프로젝트](testdata/projects/README.md)에서 실행과 캡처 절차를 확인하세요.
Windows Home에서의 명령 실행과 파일 전송은 아직 검증하지 않았습니다.

## Mac과 Windows에서 WinRei 병렬 개발하기

두 컴퓨터에서 각각 저장소를 받아 작업별로 짧은 브랜치를 만듭니다.
Claude Code와 Codex 어느 쪽을 쓰든 담당 범위는 같습니다.

- **Mac**에서 공통 인터페이스와 예시 데이터를 정하고 CLI, Mac 앱과 스킬을 개발합니다.
- **Windows**에서 Host와 프로세스 관리, 창 캡처, 설치 프로그램을 개발하고 자동 테스트 결과를 PR에 남깁니다.
- **Mac 통합 담당자**만 코드 리뷰와 관련 자동 검사를 통과한 변경을 비공개 `main`에 병합합니다.

병합 후 실제 Mac과 Windows PC에서 필요한 항목을 검증하고 결과를 해당 이슈에 기록합니다.
문제가 발견되면 수정 PR을 병합한 뒤 해당 항목을 다시 확인합니다. 공개 배포에는 별도 승인이 필요합니다.

[단계별 작업과 첫 두 과제](docs/roadmap.md) · [작업 인수인계](docs/development.md) · [공통 인터페이스 변경 절차](docs/contracts.md)

## 사양을 관리하는 방법

- **결정을 찾을 때** [한국어 결정 색인](docs/decisions.md)에서 질문 번호나 기능으로 검색하고 해당 영문 사양으로 이동합니다.
- **작업을 맡길 때** [AGENTS.md](AGENTS.md)와 관련 사양 ID를 지정합니다. 예를 들어 `RUN-03`을 기준으로 실행 중 연결이 끊긴 경우를 검토합니다.
- **동작을 바꿀 때** [변경 절차](CONTRIBUTING.md)에 따라 관련 사양, 검증 기준, 결정 이력을 같은 PR에서 수정합니다.
- **출시를 판단할 때** [로드맵](docs/roadmap.md)과 [검증표](docs/acceptance.md)에서 목표와 실제 검증 결과를 구분합니다.

내부 검증 뒤 공개 알파로 전환하는 것이 목표입니다. 현재 저장소는 비공개입니다.

[MIT 라이선스](LICENSE) · [글꼴 출처](docs/design/README.md#artwork-and-attribution)

포함된 구성 요소의 라이선스는 WinRei.app 안의 `Contents/Resources/Notices.txt`와
Windows 설치 파일 옆의 `NOTICES.txt`에서 확인할 수 있습니다.
