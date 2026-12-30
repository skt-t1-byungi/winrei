# WinRei · 윈레이

[English](README.md) · 영어 문서: [설치](docs/install.md) ·
[명령어](docs/cli.md) · [문제 해결](docs/troubleshooting.md) · [보안](SECURITY.md)

**Claude Code나 Codex로 Windows 원격 개발을 할 때, 설치하고 숫자 여섯 자리만
입력하면 준비가 끝납니다.**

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

지금은 초기 알파입니다. [AI에게 설치를 맡기거나](#ai에게-설치-맡기기)
[직접 빌드](#직접-설치하기)할 수 있습니다.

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

## 시작하기

첫 버전은 사람이 직접 하는 [보안 검토](SECURITY.md#known-limits)(영어)를 마친 뒤에
내놓습니다. 아직 내려받을 설치 파일이 없어 새로 설치하려면 소스에서 빌드해야
합니다. WinRei 저장소 접근 권한이 필요할 수 있습니다.

macOS 14 이상을 쓰는 Apple Silicon Mac과 같은 네트워크에 있는 Windows 11 x64 PC가
필요합니다. 프로젝트에 따라 PC에 개발 도구를 추가로 설치해야 할 수 있습니다.

### AI에게 설치 맡기기

Mac에서 프로젝트를 열고 Claude Code나 Codex에 아래 요청문을 붙여 넣으세요.
에이전트가 [공식 설치 안내](docs/agent-setup.md)(영어)를 따라 진행합니다.

```text
이 Mac에서 지금 쓰는 에이전트에 맞게 WinRei를 설정해 줘. 기존 설치는 유지해 줘.
WinRei 소스의 docs/agent-setup.md 또는 아래 공식 안내를 따라 줘.
https://github.com/skt-t1-byungi/winrei/blob/main/docs/agent-setup.md
Windows에서 내가 할 일을 알려 줘. 설치는 내가 승인하고 연결 코드는 Mac에 직접 입력할게.
코드는 채팅으로 받지 마.
이어서 이 프로젝트를 내 Windows PC에서 빌드하고 실행해 줘.
실제로 뜬 창을 캡처해서 이 대화에 보여 줘.
```

### 직접 설치하기

[같은 커밋에서 두 앱을 빌드](CONTRIBUTING.md#build)(영어)하세요.

1. **PC에서** `WinRei-Setup.exe`를 열고 Windows의 관리자 확인 창을 승인합니다.
2. **Mac에서** `WinRei.dmg`를 열고 WinRei를 응용 프로그램 폴더로 옮깁니다.
   그 폴더에서 WinRei를 열고 `winrei` 명령과 에이전트용 스킬을 설치합니다.
3. **PC에서** **Mac 연결**을 누릅니다. Developer ID로 서명한 경우 Mac 앱에 여섯 자리
   숫자를 입력합니다. 기본 임시 서명 빌드는 앱과 CLI가 키를 공유할 수 없습니다.
   에이전트로 쓰려면 처음부터 [터미널에서 연결](docs/install.md#3-connect-them)하세요.

Windows 설치 파일은 아직 서명되지 않아 경고가 뜨거나 차단될 수 있습니다. 자세한
순서와 제거 방법은 [설치 안내](docs/install.md)(영어)에 있습니다.

## 참여하기

[빌드, 테스트, PR 보내기](CONTRIBUTING.md)(영어) ·
[동작 사양](docs/README.md)(영어) · [결정 기록](docs/decisions.md) ·
[MIT 라이선스](LICENSE) ·
[글꼴 출처](docs/design/README.md#artwork-and-attribution)(영어)
