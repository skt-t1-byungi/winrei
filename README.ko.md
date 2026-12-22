# WinRei · 윈레이

[English](README.md) · [결정 색인](docs/decisions.md) · [사양 지도](docs/README.md) · [출시 검증표](docs/acceptance.md)

맥에서 코드를 편집하고, 내 Windows PC에서 빌드와 실행 결과를 확인하는 도구입니다.
Claude Code, Codex, 터미널 사용자가 같은 CLI를 사용합니다.

> **비공개 통합 빌드**에 Mac 클라이언트와 Windows Host가 포함돼 있습니다.
> `go run ./cmd/winrei preview`로 전송 대상을 확인하거나 [Mac 앱과 DMG](docs/development.md#mac-preview)를 빌드할 수 있습니다.
> 이 빌드로 실제 Mac과 PC를 페어링하고 명령 실행과 파일 왕복을 확인했습니다. 페어링의 보안은 AI만 검토했으며 비공개 사용에 한해 인정한 상태입니다.
> [현재 상태와 다음 작업](docs/first-pair.md), [공동 이슈 #14](https://github.com/skt-t1-byungi/winrei/issues/14)에서 이어서 진행합니다.

## 한 번 연결한 뒤의 개발 흐름

맥과 Windows에 각각 설치하면 주변 PC가 나타납니다. Windows에 표시된 여섯 자리 코드를
맥에 입력하고 연결을 승인합니다. 명령 실행과 파일 전송이 실제로 성공하면 개발 준비가 끝납니다.

이후 맥에서 AI에게 “이 변경을 Windows에서 빌드하고 설정 창을 보여줘”라고 요청하면 다음 순서로 진행합니다.

1. AI가 프로젝트의 기존 빌드 명령을 선택합니다.
2. WinRei가 커밋하지 않은 변경분까지 전송하고 Windows에서 명령을 실행합니다.
3. AI가 결과와 필요한 로그를 읽고 앱을 실행합니다.
4. WinRei가 대상 창을 캡처합니다. 직접 조작하려면 맥의 Windows App을 엽니다.

화면이 잠겨 캡처할 수 없다면 빌드 결과는 보존하고 화면 검증을 보류합니다.
Windows Home에서도 명령 실행과 파일 전송은 사용할 수 있도록 설계합니다.

## Mac과 Windows에서 WinRei 병렬 개발하기

두 컴퓨터에서 각각 저장소를 받아 작업별로 짧은 브랜치를 만듭니다.
Claude Code와 Codex 어느 쪽을 쓰든 담당 범위는 같습니다.

- **Mac**에서 공통 인터페이스와 예시 데이터를 정하고 CLI, Mac 앱과 스킬을 개발합니다.
- **Windows**에서 Host와 프로세스 관리, 창 캡처, 설치 프로그램을 개발하고 실기기 검증 결과를 PR에 남깁니다.
- **Mac 통합 담당자**가 두 변경을 함께 검증하고 단계마다 `main`에 병합합니다. Windows에서는 `main`을 직접 변경하지 않습니다.

[단계별 작업과 첫 두 과제](docs/roadmap.md) · [작업 인수인계](docs/development.md) · [공통 인터페이스 변경 절차](docs/contracts.md)

## 사양을 관리하는 방법

- **결정을 찾을 때** [한국어 결정 색인](docs/decisions.md)에서 질문 번호나 기능으로 검색하고 해당 영문 사양으로 이동합니다.
- **작업을 맡길 때** [AGENTS.md](AGENTS.md)와 관련 사양 ID를 지정합니다. 예를 들어 `RUN-03`을 기준으로 실행 중 연결이 끊긴 경우를 검토합니다.
- **동작을 바꿀 때** [변경 절차](CONTRIBUTING.md)에 따라 관련 사양, 검증 기준, 결정 이력을 같은 PR에서 수정합니다.
- **출시를 판단할 때** [로드맵](docs/roadmap.md)과 [검증표](docs/acceptance.md)에서 목표와 실제 검증 결과를 구분합니다.

내부 검증 뒤 공개 알파로 전환하는 것이 목표입니다. 현재 저장소는 비공개입니다.
