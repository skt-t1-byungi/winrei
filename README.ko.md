# WinRei · 윈레이

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/direct-link-dark.svg">
  <img src="docs/images/direct-link.svg" width="836" alt="Mac과 Windows PC가 서로 바로 연결된 그림.">
</picture>

Mac의 Claude Code나 Codex가 실제 Windows PC에서 앱을 빌드하고 실행한 뒤, 열린
창까지 확인합니다.

[설치](#설치) · [문서](https://winrei.byungi.dev/ko/docs/) · [릴리스](https://github.com/skt-t1-byungi/winrei/releases) ·
[English](README.md) · **한국어** · [日本語](README.ja.md) · [简体中文](README.zh-Hans.md) · [繁體中文](README.zh-Hant.md)

```console
> 이 앱을 Windows에서 빌드하고 화면을 확인해 줘

$ winrei run -- dotnet build
winrei: UNIT-00 (x64) · succeeded · 2.3 s

$ winrei run --gui -- '.\bin\Debug\net8.0-windows\Notes.exe'
winrei: UNIT-00 (x64) · app started
  Capture it: winrei screenshot --out NEW.png 4WDUDQ

$ winrei screenshot --out window.png 4WDUDQ
winrei: Saved window.png · Export notes · 404 × 228
```

빌드는 성공했지만 버튼이 잘려 있습니다. 에이전트가 캡처를 보고 창 높이를 고친 뒤
다시 확인합니다.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/window-check-dark.png">
  <img src="docs/images/window-check.png" width="836" alt="같은 Windows 창을 두 번 캡처한 화면. 첫 번째는 Export와 Cancel 버튼이 잘려 있고, 두 번째는 온전히 보인다.">
</picture>

코드는 그대로 Mac에 둡니다. 커밋하지 않은 수정까지 WinRei가 PC로 보내고, 쓰던 빌드
명령을 그대로 실행합니다.

## 일곱 가지 준비가 두 단계로 줄어듭니다

```diff
- Windows에 OpenSSH 서버를 설치하고, 재부팅해도 켜지게 해 둔다
- SSH 키를 만들어 등록한다. 관리자 계정이면 다른 파일에 따로 넣는다
- 방화벽에서 22번 포트가 열렸는지 확인한다
- 커밋하지 않은 수정을 PC로 보낼 복사 스크립트를 짠다
- SSH로 앱을 띄운다. 실행은 되는데 PC 화면에 창이 안 보인다
- 바탕 화면에 창을 띄우고 캡처할 스크립트를 또 짠다
- 이 방법을 전부 CLAUDE.md에 적어 에이전트에게 알려 준다
+ Mac과 PC에 WinRei를 설치한다
+ PC에 뜬 여섯 자리 숫자를 Mac에 입력한다
```

연결은 PC마다 한 번만 하면 됩니다.

## 설치

Mac에서 Claude Code나 Codex로 프로젝트를 열고 아래 내용을 채팅에 붙여 넣으세요.

```text
WinRei를 설치해 줘. Windows 쪽은 내가 뭘 하면 되는지 알려 줘.
https://winrei.byungi.dev/install.md
```

Apple Silicon Mac(macOS 14 이상)과 Windows 11 x64 PC가 같은 네트워크에 있어야 합니다.
직접 설치하려면 [릴리스](https://github.com/skt-t1-byungi/winrei/releases)에서 같은
버전의 설치 파일 두 개를 받아 [그림으로 보는 설치 안내](https://winrei.byungi.dev/ko/docs/)를
따라 하세요.

## 명령어

Mac 앱이 설치하는 짧은 스킬 덕분에 에이전트가 알아서 씁니다. 터미널에서 직접 써도
됩니다.

| 명령 | 하는 일 |
|---|---|
| `winrei run -- dotnet test` | 수정한 코드를 보내고 명령을 실행합니다 |
| `winrei run --gui -- App.exe` | PC 바탕 화면에 앱을 엽니다 |
| `winrei run --gui --control -- App.exe` | 앱을 열고 에이전트가 버튼을 누르고 글자를 입력하게 합니다 |
| `winrei screenshot --out window.png ID` | 열린 창을 캡처합니다 |
| `winrei pull --out App.zip PATH` | 파일을 Mac으로 가져옵니다 |

[명령어 모두 보기](https://winrei.byungi.dev/ko/docs/commands/)

## 알아 두기

- 파일과 명령은 두 기기 사이에서 바로 오갑니다. 중간에 WinRei 서버가 없습니다.
- PC에서 바뀐 파일이 있으면 덮어쓰지 않고 멈춥니다. 남길 쪽을 고르면 됩니다.

## 참여하기

[빌드, 테스트, PR 보내기](CONTRIBUTING.md)(영어) ·
[동작 사양](docs/README.md)(영어) · [결정 기록](docs/decisions.md) ·
[보안](SECURITY.md)(영어) · [MIT 라이선스](LICENSE) ·
[글꼴 출처](docs/design/README.md#artwork-and-attribution)(영어)
