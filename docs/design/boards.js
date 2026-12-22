/* Board templates shared by screens.html and playground.html.
   Each board takes a state key; the first state of each board is the one
   screens.html renders and captures. data-go switches state and
   data-story opens another story in the playground. Synthetic data only. */
const ic = n => `<span class="ic i-${n}" aria-hidden="true"></span>`;
const stopImg = `<img src="../../internal/design/assets/stop.svg" width="28" alt="멈춤">`;
const steps = ['도구 연결', 'PC 선택', '코드 입력', '준비 확인'];
const macAside = (cur, pc = 'PC', paired = false) => `
    <aside>
      <header><img src="../../internal/design/assets/wordmark-inapp.png" alt="win:rei"></header>
      <ol>${steps.map((s, i) => `<li${i === cur ? ' aria-current="step"' : ''}>${s}</li>`).join('')}</ol>
      <small class="link${paired ? ' paired' : ''}"><span>이 Mac</span><span>${pc}</span></small>
    </aside>`;
const winHeader = `<header><img src="../../internal/design/assets/wordmark-inapp.png" alt="win:rei"></header>`;
const popHead = os => `<header><img src="../../internal/design/assets/wordmark-inapp.png" alt="win:rei"><small>${os}</small></header>`;

function menuMac(s = 'ready') {
  const plate = {
    ready: `<div class="plate"><small data-id="X64">기본 PC</small><h1>lab-pc</h1>
      <div class="chips"><b class="st">개발 준비됨</b><b class="lock">PC 잠김</b></div></div>`,
    offline: `<div class="plate hold"><small data-id="X64">기본 PC</small><h1>lab-pc</h1>
      <div class="chips"><b class="st off">응답 없음 · 2분 전</b></div>다른 PC로 대신 보내지 않습니다.</div>`,
    mismatch: `<div class="plate stop"><small data-id="X64">기본 PC</small><h1>${stopImg} lab-pc</h1>
      <div class="chips"><b class="st stop">다른 기기가 응답함</b></div>아무것도 보내지 않았습니다. PC에서 기기를 확인하세요.</div>`,
  }[s];
  const others = `
    <div class="row">${ic('display')}<div>test-arm<small>ARM64 · 2시간 전</small></div><b class="st off">오프라인</b></div>
    ${s === 'ready' ? '' : `<div class="row">${ic('display')}<div>media-pc<small>x64</small></div><b class="st">준비됨</b></div>`}`;
  const jobs = {
    ready: `<h2>실행 중</h2>
    <div class="row">${ic('terminal')}<div><code>build.ps1</code><small>1분 42초째</small></div><button data-story="US-09">로그</button></div>
    <div class="row">${ic('window')}<div><code>Example.exe</code><small>창 1개</small></div><button>중지…</button></div>`,
    offline: `<h2>연결이 끊기기 전</h2>
    <div class="row">${ic('terminal')}<div><code>build.ps1</code><small>다시 연결되면 결과를 확인합니다</small></div><b class="st run">확인 대기</b></div>`,
    mismatch: `<h2>멈춘 요청</h2>
    <div class="row">${ic('block')}<div>명령 · 파일 전송 · 캡처<small>기기를 확인할 때까지</small></div></div>`,
  }[s];
  return `
  <article class="popover">
    ${popHead('Mac')}
    ${plate}
    <h2>다른 PC</h2>${others}
    ${jobs}
    <h2>최근</h2>
    <div class="row">${ic('log')}<div><code>dotnet test</code><small>3분 전</small></div><b class="fail">실패</b></div>
    <nav>
      ${s === 'ready' ? `<div>${ic('window')}Windows App에서 열기</div>` : `<div data-go="ready">${ic('refresh')}다시 확인</div>`}
      <div data-story="US-03">${ic('plus')}PC 추가…</div>
      <div data-story="US-10">${ic('gear')}설정…<kbd>⌘,</kbd></div>
      <div>${ic('power')}win:rei 종료<kbd>⌘Q</kbd></div>
    </nav>
  </article>`;
}

function trayWin(s = 'available') {
  return s === 'available' ? `
  <article class="popover win">
    ${popHead('Windows')}
    <div class="plate"><small data-id="X64">이 PC · 계정 dev</small><h1>lab-pc</h1><b class="st">사용 가능</b></div>
    <h2>실행 중</h2>
    <div class="row">${ic('terminal')}<div><code>build.ps1</code><small>studio-mac에서 · 1분 42초째</small></div></div>
    <h2>연결된 Mac</h2>
    <div class="row">${ic('mac')}<div>studio-mac<small>작업 1개</small></div><b class="st run">사용 중</b></div>
    <div class="row">${ic('mac')}<div>work-mac<small>오늘 14:05</small></div><b class="st off">대기</b></div>
    <small>일시 중지해도 실행 중인 작업은 계속됩니다.</small>
    <footer><button data-go="paused">${ic('pause')}일시 중지</button><button data-story="US-04">Mac 연결</button></footer>
  </article>` : `
  <article class="popover win">
    ${popHead('Windows')}
    <div class="plate hold"><small data-id="X64">이 PC · 계정 dev</small><h1>lab-pc</h1><b class="st hold">일시 중지됨</b></div>
    <h2>멈춘 것</h2>
    <div class="tiles">
      <div>${ic('terminal')}새 명령</div><div>${ic('transfer')}파일 전송</div>
      <div>${ic('window')}화면 캡처</div><div>${ic('input')}원격 입력</div>
    </div>
    <h2>계속되는 것</h2>
    <div class="tiles">
      <div>${ic('window')}실행 중인 작업</div><div>${ic('key')}페어링</div>
      <div>${ic('terminal')}개인 SSH</div><div>${ic('display')}원격 데스크톱</div>
    </div>
    <small>다시 시작해도 일시 중지는 유지됩니다. 재개는 이 PC에서만 할 수 있습니다.</small>
    <footer><button class="primary" data-go="available">재개</button></footer>
  </article>`;
}

const boards = {
identity: (s = 'd') => {
  const mark = { d: '../../internal/design/assets/mark-color.svg', a: 'assets/logo/candidates/mark-a-grid.svg', b: 'assets/logo/candidates/mark-b-line.svg', c: 'assets/logo/candidates/mark-c-colon.svg' }[s];
  return `
<section id="identity">
  <article class="lockup">
    <img src="${mark}" width="96" alt="">
    <img src="assets/logo/wordmark-brand.png" width="242" alt="win:rei">
  </article>
  <article class="specimens">
    <div>${s === 'd' ? `<img src="assets/logo/app-icon-macos.svg" width="80" alt="">`
      : `<span style="display:grid;place-items:center;width:64px;height:64px;margin:8px auto;border:1px solid #d7dfe6;border-radius:15px"><img src="${mark}" width="40" alt=""></span>`}macOS</div>
    <div><img src="${mark}" width="48" alt="">Windows</div>
    <div><img src="${mark}" width="24" alt="">앱 안</div>
    <div><img src="../../internal/design/assets/wordmark-inapp.png" width="64" alt="win:rei">제목 표시줄</div>
  </article>
  ${s !== 'd' ? `<article class="states"><div>비교용 후보입니다. 메뉴 막대와 트레이 아이콘은 D안으로 그렸습니다.</div></article>` : `
  <article class="states">
    <div><img src="assets/logo/glyph-16-normal.svg" alt="">평소</div>
    <div><img src="assets/logo/glyph-16-running.svg" alt="">실행 중</div>
    <div><img src="assets/logo/glyph-16-attention.svg" alt="">확인 필요</div>
    <div><img src="assets/logo/glyph-16-needs-you.svg" alt="">멈춤</div>
    <div><img src="assets/logo/glyph-16-paused.svg" alt="">일시 중지됨</div>
    <div><img src="assets/logo/glyph-16-unpair-pending.svg" alt="">해제 대기</div>
    <div><img src="assets/logo/glyph-16-offline.svg" alt="">오프라인</div>
  </article>`}
</section>`;
},

setup: (s = 'conflict') => `
<section id="setup">
  <article class="mac">${macAside(0)}
    <div class="content">
      <div class="plate">
        <small data-id="01 / 04">도구 연결</small>
        <h1>터미널과 에이전트</h1>
        셸 설정과 프로젝트 파일은 그대로 둡니다.
      </div>
      <hr>
      <h2>명령줄</h2>
      ${s === 'fail'
        ? `<div class="row">${ic('terminal')}<div><code>winrei</code> 명령<small>새 터미널에서 찾지 못했습니다</small></div><b class="fail">실패</b><button data-go="all">복구</button></div>`
        : `<div class="row">${ic('terminal')}<div><code>winrei</code> 명령<small>터미널에서 실행됩니다</small></div><b class="check">연결됨</b></div>`}
      <h2>에이전트 스킬</h2>
      <div class="row">${ic('folder')}<div>Claude Code<small>~/.claude/skills/winrei</small></div><b class="check">연결됨</b></div>
      ${s === 'all'
        ? `<div class="row">${ic('folder')}<div>Codex<small>~/.agents/skills/winrei</small></div><b class="check">연결됨</b></div>`
        : `<div class="row">${ic('folder')}<div>Codex<small>~/.agents/skills/winrei · 이미 폴더가 있습니다</small></div><u data-go="all">건너뛰기</u><button data-go="all">보관 후 연결</button></div>`}
      <small>${s === 'fail' ? '복구는 설치 위치의 링크만 다시 만듭니다.' : s === 'all' ? '기존 Codex 폴더는 winrei.old로 옮겼습니다.' : '기존 폴더는 winrei.old로 옮긴 뒤 연결합니다.'}</small>
      <footer><button>나중에</button><button class="primary" data-story="US-03"${s === 'fail' ? ' disabled' : ''}>계속</button></footer>
    </div>
  </article>
</section>`,

pick: (s = 'found') => `
<section id="pick">
  <article class="mac">${macAside(1, s === 'empty' ? 'PC' : 'lab-pc')}
    <div class="content">
      <div class="plate">
        <small data-id="02 / 04">PC 선택</small>
        <h1>페어링할 PC 선택</h1>
        PC에서 ‘Mac 연결’을 누르면 코드가 나타납니다.
      </div>
      <hr>
      <h2>주변 PC</h2>
      ${s === 'empty'
        ? `<div class="row">${ic('shield')}<div><b class="attn">로컬 네트워크 권한이 필요합니다</b><small>권한이 없어 주변 PC를 찾지 못했습니다.</small></div><button data-go="found">시스템 설정 열기</button></div>`
        : s === 'manual'
        ? `<div class="row"><small>주변에서 찾은 PC가 없습니다.</small></div>`
        : `<div class="row selected">${ic('display')}<div>lab-pc<small>Windows 11 Pro · x64</small></div>코드 표시 중</div>
      <div class="row">${ic('display')}<div>test-arm<small>Windows 11 Home · ARM64</small></div><small>코드 없음</small></div>
      <div class="row">${ic('display')}<div>media-pc<small>Windows 11 Pro · x64</small></div><b class="st">페어링됨</b></div>`}
      <h2>주소로 찾기</h2>
      <div class="row"><code class="field">${s === 'manual' ? '100.88.12.4' : 'lab-pc.local'}</code><button data-go="manual">찾기</button></div>
      ${s === 'manual' ? `<div class="row selected">${ic('display')}<div>lab-pc<small>Windows 11 Pro · x64 · 100.88.12.4</small></div>코드 표시 중</div>` : ''}
      <small>${s === 'manual' ? '주소로 찾아도 PC의 코드와 승인이 있어야 연결됩니다.' : 'PC에 win:rei가 설치되어 있어야 합니다. 목록이 비어 있으면 <u data-go="empty">로컬 네트워크 권한 확인</u>'}</small>
      <footer><button data-story="US-01">이전</button><button class="primary" data-story="US-05"${s === 'empty' ? ' disabled' : ''}>계속</button></footer>
    </div>
  </article>
</section>`,

code: (s = 'waiting') => `
<section id="code">
  <article class="mac">${macAside(2, 'lab-pc')}
    <div class="content">
      <div class="plate${s === 'rejected' ? ' stop' : ''}">
        <small data-id="03 / 04">코드 입력</small>
        <h1>${s === 'rejected' ? `${stopImg} 승인되지 않음` : 'lab-pc 코드 입력'}</h1>
        ${s === 'rejected' ? 'lab-pc에서 거절했습니다. 이 Mac은 등록되지 않았습니다.' : 'PC 화면에 보이는 여섯 자리 숫자입니다.'}
      </div>
      <hr>
      <h2>코드</h2>
      ${s === 'wrong'
        ? `<div class="row"><code class="digits">481 270</code><b class="attn">코드가 맞지 않습니다 · 2번 남음</b></div>`
        : s === 'rejected'
        ? `<div class="row"><code class="digits" style="color:var(--faint)">481 207</code><small>PC에서 새 코드를 받아 다시 시작하세요.</small></div>`
        : `<div class="row"><code class="digits">481 207</code><b class="st run">PC에서 승인을 기다리는 중</b></div>`}
      <div class="row">${ic('shield')}<div>확인 문구<small>PC 화면과 같을 때만 승인하세요.</small></div><code>BLUE-FERN-42</code></div>
      <h2>승인하면 이 Mac은</h2>
      <div class="row">${ic('terminal')}<div>명령 실행</div>계정 dev로 할 수 있는 모든 명령</div>
      <div class="row">${ic('transfer')}<div>파일 전송</div>프로젝트를 보내고 결과 받기</div>
      <div class="row">${ic('window')}<div>화면 캡처</div>요청한 앱 창만</div>
      <footer><button data-story="US-03">취소</button>${s === 'waiting'
        ? `<button disabled data-story="US-06">승인 대기 중…</button>`
        : s === 'wrong' ? `<button class="primary" data-go="waiting">다시 입력</button>`
        : `<button class="primary" data-story="US-04" data-state="code">처음부터</button>`}</footer>
    </div>
  </article>
</section>`,

ready: (s = 'locked') => `
<section id="ready">
  <article class="mac">${macAside(3, 'lab-pc', s !== 'fail')}
    <div class="content">
      <div class="plate">
        <small data-id="04 / 04">준비 확인</small>
        <h1>${s === 'fail' ? '아직 준비되지 않음' : '개발 준비 완료'}</h1>
        lab-pc · Windows 11 Pro · x64 · 계정 dev
      </div>
      <hr>
      <h2>확인 결과</h2>
      <div class="checks">
        <div><small>${ic('terminal')}명령 실행</small><b class="check">확인됨</b></div>
        ${s === 'fail'
          ? `<div><small>${ic('transfer')}파일 전송</small><b class="fail">실패</b><small>돌려받은 파일이 보낸 파일과 다릅니다</small><button data-go="locked">다시 확인</button></div>`
          : `<div><small>${ic('transfer')}파일 전송</small><b class="check">확인됨</b><small>보낸 파일과 같음</small></div>`}
        ${s === 'all'
          ? `<div><small>${ic('display')}데스크톱</small><b class="check">확인됨</b><small>로그인된 화면</small></div>`
          : `<div class="held"><small>${ic('display')}데스크톱</small><b class="lock">PC 잠김</b><small>잠금을 풀면 앱 화면을 볼 수 있습니다</small><button data-go="all">다시 확인</button></div>`}
      </div>
      <h2>설정</h2>
      <div class="row">${ic('window')}<div>Windows App<small>선택 사항 · PC 화면을 Mac에서 봅니다</small></div><button>받기</button></div>
      <div class="row">${ic('display')}<div>기본 PC로 사용<small>PC를 지정하지 않은 프로젝트에 씁니다</small></div><i class="toggle on"></i></div>
      ${s === 'fail' ? `<small>명령은 실행됩니다. 파일 전송을 다시 확인하거나 PC의 저장 공간을 확인하세요.</small>` : ''}
      <footer><button class="primary" data-story="US-07"${s === 'fail' ? ' disabled' : ''}>완료</button></footer>
    </div>
  </article>
</section>`,

install: (s = 'pro') => `
<section id="install">
  <article class="win">
    ${winHeader}
    <div class="content">
      <div class="plate${s === 'denied' ? ' stop' : ''}">
        <small data-id="X64">Windows 11 ${s === 'home' ? 'Home' : 'Pro'}</small>
        <h1>${s === 'denied' ? `${stopImg} 설치하지 않음` : 'win:rei 설치'}</h1>
        ${s === 'denied' ? '관리자 승인을 취소해서 아무것도 바꾸지 않았습니다.' : 'lab-pc · 계정 dev'}
      </div>
      <h2>설치 조건</h2>
      <div class="row">${ic('terminal')}<div>PowerShell 7.4 · Git 2.47 · OpenSSH 클라이언트</div><b class="check">확인됨</b></div>
      <h2>${s === 'denied' ? '관리자 승인이 필요한 변경' : '이 PC에 적용할 변경 · 관리자 승인 1번'}</h2>
      <div class="row">${ic('terminal')}<div>원격 명령<small>OpenSSH 서버</small></div>설치 후 자동 시작</div>
      <div class="row">${ic('transfer')}<div>파일 전송<small>SFTP</small></div>켜기</div>
      <div class="row">${ic('shield')}<div>방화벽</div>개인 네트워크에서만 허용</div>
      <div class="row">${ic('display')}<div>화면 도우미</div>로그인하면 시작</div>
      ${s === 'home'
        ? `<div class="row">${ic('window')}<div>원격 데스크톱<small>Windows 11 Home에서는 켤 수 없습니다 · 개발에는 없어도 됩니다</small></div><small>해당 없음</small></div>`
        : `<div class="row">${ic('window')}<div>원격 데스크톱<small>선택 사항 · Mac에서 PC 화면 보기</small></div><small>끔</small><i class="toggle"></i></div>`}
      <p>${s === 'denied' ? '다시 시도하면 같은 목록으로 승인을 요청합니다.' : '기존 SSH 설정과 개인 키는 그대로 둡니다.'}</p>
    </div>
    <footer><u>명령줄로 설치</u><button>취소</button><button class="primary" data-go="${s === 'denied' ? 'pro' : 'denied'}">${s === 'denied' ? '다시 시도' : '설치'}</button></footer>
  </article>
</section>`,

pair: (s = 'code') => `
<section id="pair">
  <article class="win">
    ${winHeader}
    <div class="content">
      <strong>Mac 연결</strong>
      <p>${s === 'approved' ? 'studio-mac을 승인했습니다. Mac에서 준비 확인이 이어집니다.' : 'Mac에서 lab-pc를 고르고 이 코드를 입력하세요.'}</p>
      <div class="plate">
        <small>일회용 코드</small>
        ${s === 'expired'
          ? `<h1 style="color:var(--faint)">481 207</h1><time><b>0:00</b> 만료됨 · 새 코드를 받으세요</time>`
          : s === 'approved'
          ? `<h1 style="color:var(--faint)">––– –––</h1><time><b>사용됨</b> 코드는 한 번만 쓸 수 있습니다</time>`
          : `<h1>481 207</h1><time><b>4:12</b> 남음</time>`}
      </div>
      <h2>페어링된 Mac</h2>
      ${s === 'approved' ? `<div class="row">${ic('mac')}<div>studio-mac<small>방금 승인</small></div>···</div>` : ''}
      <div class="row">${ic('mac')}<div>work-mac<small>마지막 연결 오늘 14:05</small></div>···</div>
    </div>
    <footer><small>lab-pc · 계정 dev</small><button data-go="code">새 코드</button><button>닫기</button></footer>
  </article>
  ${s === 'code' ? `
  <article class="win dialog">
    <div class="content">
      <strong>이 Mac을 승인할까요?</strong>
      <p>${ic('mac')}studio-mac · macOS 15 · Apple 실리콘</p>
      <b>확인 문구</b>
      <code class="phrase">BLUE-FERN-42</code>
      <small>Mac 화면과 같을 때만 승인하세요.</small>
      <h2>승인하면 이 Mac은</h2>
      <div class="row">${ic('terminal')}<div>명령 실행</div><small>계정 dev로 할 수 있는 모든 명령</small></div>
      <div class="row">${ic('transfer')}<div>파일 전송</div><small>작업 폴더</small></div>
      <div class="row">${ic('window')}<div>화면 캡처</div><small>요청한 앱 창만</small></div>
    </div>
    <footer><button class="primary" data-go="approved">승인</button><button class="focus" data-story="US-05" data-state="rejected">거절</button></footer>
  </article>` : ''}
</section>`,

menu: (s = 'ready') => `<section id="menu">${menuMac(s)}</section>`,
tray: (s = 'available') => `<section id="menu">${trayWin(s)}</section>`,

cli: (s = 'ok') => `
<section id="cli">
  <article class="receipt">
    <div class="plate">
      <small data-id="CLI">터미널 또는 에이전트 · 명령 형식은 예시입니다</small>
      <h1>${{ ok: '성공', fail: '실패', unknown: '결과를 알 수 없음', transfer: '전송 실패' }[s]}</h1>
      ${{ ok: '대상, 종료 코드, 걸린 시간, 로그 위치를 한 줄로.', fail: '핵심 오류만 보여주고 잘린 출력은 표시합니다.', unknown: '연결이 끊겨 결과를 확인하지 못했습니다. 다시 실행하지 않았습니다.', transfer: '파일을 확인하지 못해 실행하지 않았습니다.' }[s]}
    </div>
<pre><span class="prompt">$ winrei run -- dotnet test</span>
${{
  ok: `✓ lab-pc x64 · exit 0 · 41.2s · winrei logs r-7f3a2`,
  fail: `✕ lab-pc x64 · exit 1 · 18.4s · winrei logs r-81c0e
  Test failed in settings_test.go (truncated, last 1 of 214 lines)`,
  unknown: `? lab-pc x64 · state unknown · link lost at 12.0s · winrei logs r-9b21d
  Not retried. The run may still be in progress on lab-pc.`,
  transfer: `✕ lab-pc x64 · transfer failed · not started · 3.1s · winrei logs r-a04d7
  Source changed during transfer. Nothing ran on lab-pc.`
}[s]}</pre>
  </article>
</section>`,

settings: (s = 'lab') => `
<section id="settings">
  <article class="mac wide">
    <aside>
      <header>기기</header>
      <div class="row${s === 'lab' ? ' selected' : ''}" data-go="lab">${ic('display')}<div>lab-pc<small>x64 · 기본</small></div><b class="st" aria-label="준비됨"></b></div>
      <div class="row">${ic('display')}<div>test-arm<small>ARM64</small></div><b class="st off" aria-label="오프라인"></b></div>
      <div class="row${s === 'pending' ? ' selected' : ''}" data-go="pending">${ic('display')}<div>media-pc<small>해제 대기</small></div><b class="st wait" aria-label="해제 대기"></b></div>
      <div class="row add" data-story="US-03">${ic('plus')}<div>PC 추가</div></div>
    </aside>
    ${s === 'lab' ? `
    <div class="content">
      <div class="plate">
        <small data-id="X64">기본 PC · 계정 dev</small>
        <h1>lab-pc</h1>
        Windows 11 Pro · 기기 ID <code>wr-3f9c…e21</code>
      </div>
      <div class="checks">
        <div><small>${ic('terminal')}개발</small><b class="st">준비됨</b><small>명령과 파일 전송</small></div>
        <div class="held"><small>${ic('display')}데스크톱</small><b class="lock">PC 잠김</b><button>${ic('refresh')}다시 확인</button></div>
        <div><small>${ic('window')}원격 데스크톱</small><b class="st off">꺼짐</b><small>Windows App 없음</small></div>
      </div>
      <h2>일반</h2>
      <div class="row"><div>이름</div><span class="field">lab-pc</span></div>
      <div class="row"><div>기본 PC<small>PC를 지정하지 않은 프로젝트에 씁니다</small></div><i class="toggle on"></i></div>
      <h2>프로젝트</h2>
      <div class="row">${ic('folder')}<div><code>~/src/winrei-demo</code><small>PC의 작업 사본 1.2 GB</small></div><button>정리…</button></div>
      <div class="row">${ic('key')}<div><code>.env.test</code><small>보내기 허용 · 이 프로젝트의 lab-pc에만</small></div><button>허용 취소</button></div>
      <footer><button data-go="pending">페어링 해제…</button></footer>
    </div>` : `
    <div class="content">
      <div class="plate hold">
        <small data-id="X64">페어링 해제 중 · 계정 dev</small>
        <h1>media-pc</h1>
        Windows 11 Pro · 기기 ID <code>wr-a71e…09b</code>
      </div>
      <h2>해제 상태</h2>
      <div class="row">${ic('mac')}<div>이 Mac의 키<small>더 이상 media-pc에 연결하지 않습니다.</small></div><b class="check">삭제됨</b></div>
      <div class="row">${ic('key')}<div>PC에 등록된 키<small>media-pc가 꺼져 있어 삭제를 확인하지 못했습니다.</small></div><b class="st wait">확인 대기</b><button>${ic('refresh')}다시 시도</button></div>
      <h2>그대로 유지</h2>
      <div class="row">${ic('mac')}<div>work-mac의 연결</div></div>
      <div class="row">${ic('terminal')}<div>개인 SSH 설정</div></div>
      <small>PC가 키 삭제를 확인해야 해제가 끝납니다.</small>
      <footer><button>목록에서 숨기기</button></footer>
    </div>`}
  </article>
</section>`,

conflict: (s = 'review') => `
<section id="conflict">
  <article class="mac wide">
    <aside>
      <header>충돌 검토</header>
      <div class="row selected">${ic('log')}<div>src/App/Settings.cs<small>Mac과 PC 모두 수정</small></div></div>
      <div class="row">${ic('log')}<div>appsettings.json<small>PC에서만 수정</small></div></div>
    </aside>
    <div class="content">
      <div class="plate stop">
        <small>winrei-demo · lab-pc</small>
        <h1>${stopImg} 파일 2개 충돌</h1>
        덮어쓰기 전에 멈췄습니다. 아무것도 실행하지 않았습니다.
      </div>
      <h2>src/App/Settings.cs</h2>
      <table>
        <tr><th>Mac${s === 'mac' ? ' · 사용' : ''}</th><th>lab-pc${s === 'copy' ? ' · 사본 저장' : s === 'mac' ? ' · 덮어씀' : ''}</th></tr>
        <tr><td>public class Settings</td><td>public class Settings</td></tr>
        <tr><td>{</td><td>{</td></tr>
        <tr class="changed"><td>　string Theme = "dark";</td><td>　string Theme = "light";</td></tr>
        <tr class="changed"><td>　bool Compact;</td><td>　bool Compact = true;</td></tr>
        <tr><td>}</td><td>}</td></tr>
      </table>
      <div class="row"><button data-go="copy"${s === 'copy' ? ' class="primary"' : ''}>PC 버전을 사본으로 저장</button><button data-go="mac"${s === 'mac' ? ' class="primary"' : ''}>Mac 버전 사용</button><button data-go="review">나중에</button></div>
      <small>${s === 'mac'
        ? '<b>적용하면 lab-pc에서 바꾼 두 줄이 Mac 버전으로 바뀝니다.</b> 먼저 사본을 저장할 수도 있습니다.'
        : s === 'copy'
        ? 'Settings.lab-pc.cs로 Mac에 따로 저장합니다. Mac 원본과 lab-pc의 수정은 그대로 둡니다.'
        : '사본은 Mac에 별도 파일로 저장합니다. 원본은 그대로 둡니다.'}</small>
      <footer><button>닫기</button><button${s === 'review' ? ' disabled' : ' class="primary"'}>적용</button></footer>
    </div>
  </article>
</section>`,
};

/* The captured gallery: base states in order, three popovers together. */
const gallery = () => [
  boards.identity(), boards.setup(), boards.pick(), boards.code(), boards.ready(),
  boards.install(), boards.pair(),
  `<section id="menu">${menuMac('ready')}${trayWin('available')}${trayWin('paused')}</section>`,
  boards.settings(), boards.conflict(),
].join('');
