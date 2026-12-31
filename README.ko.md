# WinRei · 윈레이

[English](README.md) · **한국어** · [日本語](README.ja.md) · [简体中文](README.zh-Hans.md) · [繁體中文](README.zh-Hant.md)

[설치와 연결](https://winrei.byungi.dev/ko/docs/) · [명령어](https://winrei.byungi.dev/ko/docs/commands/) ·
[문제 해결](https://winrei.byungi.dev/ko/docs/troubleshooting/) · [보안](https://winrei.byungi.dev/ko/docs/security/)

**Claude Code나 Codex로 Windows 원격 개발을 할 때, WinRei를 설치하고
숫자 여섯 자리만 입력하면 준비가 끝납니다.**

WinRei를 쓰면 Mac의 에이전트가 같은 네트워크에 있는 내 Windows PC에서 앱을
빌드하고 실행합니다. 코드는 그대로 Mac에서 고칩니다. SSH로 직접 연결하려면
준비할 것이 한둘이 아닌데, 이렇게 줄어듭니다.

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

연결은 PC마다 한 번만 하면 됩니다. 그다음부터는 쓰던 Claude Code나 Codex에
이렇게 말하세요.

> 이 앱을 Windows에서 실행하고 화면을 보여 줘

에이전트가 방금 고친 코드를 PC에서 빌드하고, 실제로 뜬 창을 캡처해 확인합니다.
버튼이 잘려 있으면 코드를 고치고 다시 띄워 봅니다.

[AI로 설치하기](#ai로-설치하기) · [직접 설치하기](#직접-설치하기)

## 이제 하지 않아도 되는 일

**SSH 서버 켜고 키 등록하기.** 필요한 서비스 설치와 방화벽 설정은 WinRei가
합니다. SSH 키나 포트를 만질 일이 없습니다.

**코드를 옮기려고 커밋하기.** 커밋하지 않은 수정까지 WinRei가 PC로 보냅니다.
Windows에서만 빌드되는 프로젝트도 코드는 Mac에 두고 작업할 수 있습니다.

**앱 창을 찍어 올 방법 찾기.** WinRei가 앱을 PC의 실제 바탕 화면에 띄우고, 그
창을 캡처해 Mac으로 가져옵니다. 창 안을 클릭하거나 글자를 입력하는 기능은 아직
없습니다.

**에이전트에게 접속 방법 적어 주기.** Mac 앱이 Claude Code와 Codex에 짧은 스킬을
설치합니다. CLAUDE.md에는 아무것도 적지 않아도 됩니다.

## AI로 설치하기

Mac에서 Claude Code나 Codex로 프로젝트를 열고 아래 내용을 채팅에 붙여 넣으세요.

```text
WinRei를 설치해 줘. Windows 쪽은 내가 뭘 하면 되는지 알려 줘.
https://winrei.byungi.dev/install.md
```

Mac은 에이전트가 설치하고, PC에서 할 일은 채팅으로 알려 줍니다.

## 직접 설치하기

Apple Silicon Mac(macOS 14 이상)과 Windows 11 x64 PC를 같은 네트워크에 연결해
두세요.

1. [릴리스](https://github.com/skt-t1-byungi/winrei/releases)에서 같은 버전의
   `WinRei.dmg`와 `WinRei-Setup.exe`를 받으세요.
2. PC에서는 `WinRei-Setup.exe`를 더블클릭하세요. Mac에서는 `WinRei.dmg`를 열어
   WinRei를 응용 프로그램 폴더로 옮긴 뒤 실행하고, **선택 항목 설치**를 누르세요.
3. PC에서 **Mac 연결**을 누르세요. Mac에서 그 PC를 고르고, PC 화면에 나온 숫자
   여섯 자리를 입력하세요.

[설치 안내](https://winrei.byungi.dev/ko/docs/)에서 단계마다 화면을 보며 따라 할 수 있습니다.

## 참여하기

[빌드, 테스트, PR 보내기](CONTRIBUTING.md)(영어) ·
[동작 사양](docs/README.md)(영어) · [결정 기록](docs/decisions.md) ·
[MIT 라이선스](LICENSE) ·
[글꼴 출처](docs/design/README.md#artwork-and-attribution)(영어)
