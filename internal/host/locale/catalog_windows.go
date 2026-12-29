// Package locale supplies the Host's display languages and copy. The Host
// shows the language of Windows.
package locale

import (
	"slices"
	"strings"
)

type Text struct {
	Tag string

	Open, Quit, Pause, Resume, ConnectMac, Disconnect, Rename, Save, Cancel, Close, Retry, Check, Working string

	ThisPC, Available, Paused, Unreachable, CanUse, OpensHere, PausedDetail string

	ReadFailure, ReadHint, PauseFailure, StillOpen, ResumeFailure, PairFailure, CancelFailure         string
	DisconnectFailure, DismissFailure, RenameFailure, NoticesFirst                                    string
	PortTitle, PortBusy, NetworkTitle, OtherNetwork, RouteTitle, RouteFailure                         string
	Expired, TooMany, NotAdded, NewCode                                                               string
	NewMacIn, NewMacComing, NewMacGone, NewMacUnused, IsMine, StrangerHint, EndedDetail, UnusedDetail string

	Macs, NoMacs, ConnectHint, Since, Undated, Connecting, TimeLeft, DisconnectAsk, AdminLimit, Alias, OnlyHere, BadName string

	FromList, FromAddress, HideHint, AdminTitle, PublicTitle, PublicDetail, Unread string
	MacRights, RunCommand, Authority, Transfer, FileScope, Capture, WindowScope    string

	UpdateTitle, MachineInstall, MachineUpdate, AdminReview, ReviewSetup string

	SetupTitle, SetupDetail, Preview, Changes, Scope, User, Login, Startup    string
	Install, InstallFailure, Completed, Installed, Done, TrayHint, ResumeHint string
	Repair, RepairTitle, RepairDetail, RepairFailed                           string
}

var catalog = []*Text{&english, &korean}

// Tags are the languages the Host is written in. The first is the fallback.
func Tags() []string {
	tags := make([]string, len(catalog))
	for i, t := range catalog {
		tags[i] = t.Tag
	}
	return tags
}

func Valid(tag string) bool {
	return tag == "" || slices.Contains(Tags(), tag)
}

func For(tag string) *Text {
	for _, t := range catalog {
		if strings.EqualFold(t.Tag, tag) {
			return t
		}
	}
	if i := strings.LastIndexAny(tag, "-_"); i > 0 {
		return For(tag[:i])
	}
	return catalog[0]
}

var english = Text{
	Tag: "en",

	Open: "Open WinRei Host", Quit: "Quit WinRei Host", Pause: "Pause access", Resume: "Resume access",
	ConnectMac: "Connect a Mac", Disconnect: "Disconnect", Rename: "Rename", Save: "Save", Cancel: "Cancel", Close: "Close",
	Retry: "Try again", Check: "Check the new Mac", Working: "Working…",

	ThisPC: "This PC", Available: "Available", Paused: "Paused", Unreachable: "Unreachable",
	CanUse: "Connected Macs can use this PC.", OpensHere: "It turns on when you connect a Mac.",
	PausedDetail: "Connected Macs can’t use this PC. Running jobs continue.",

	ReadFailure: "Couldn’t read the status", ReadHint: "If trying again doesn’t help, restart the PC.",
	PauseFailure: "Couldn’t pause access", StillOpen: "Connected Macs can still use this PC.",
	ResumeFailure: "Couldn’t resume access. Try again.",
	PairFailure:   "Couldn’t open a connection code. Try again.", CancelFailure: "Couldn’t cancel the code. Check the connected Macs.",
	DisconnectFailure: "Couldn’t disconnect the Mac. It can still use this PC.",
	DismissFailure:    "Couldn’t close the notice. Try again.", RenameFailure: "Couldn’t save the name. Try again.",
	NoticesFirst: "Check the new Macs first. Then you can connect another.",
	PortTitle:    "Another program is blocking connections", PortBusy: "Close the program that uses port 49731 or 49732. Macs can then connect again.",
	NetworkTitle: "This isn’t the network from setup", OtherNetwork: "Switch back to the network you used during setup. Macs can then connect again.",
	RouteTitle: "The network isn’t available", RouteFailure: "Check this PC’s network connection. WinRei keeps trying.",
	Expired: "The connection code has expired.", TooMany: "The code was closed after too many wrong attempts.",
	NotAdded: "A Mac entered the code but couldn’t be connected.", NewCode: "Press “Connect a Mac” to get a new code.",
	NewMacIn: "A new Mac connected", NewMacComing: "A new Mac is connecting", NewMacGone: "A new Mac connected and left",
	NewMacUnused: "A new Mac didn’t finish connecting",
	IsMine:       "It can already use this PC. If you don’t know this Mac, disconnect it.",
	StrangerHint: "If you don’t know this Mac, disconnect it.", EndedDetail: "The Mac is no longer in the list.",
	UnusedDetail: "It entered the right code but didn’t connect in time, so its access was removed.",

	Macs: "Connected Macs", NoMacs: "No Mac is connected yet.",
	ConnectHint: "Press “Connect a Mac” to get a connection code. Then enter it in WinRei on your Mac.",
	Since:       "Connected on %s", Undated: "Connected before dates were recorded", Connecting: "Connecting", TimeLeft: "left",
	DisconnectAsk: "It needs a new code to connect again. Programs it already started may keep running.",
	AdminLimit:    "This is an administrator account, so disconnecting may not stop a hostile Mac.",
	Alias:         "Name on this PC", OnlyHere: "Only this PC shows it. Original name: %s",
	BadName: "Use 1 to 64 visible characters on one line.",

	FromList:    "On your Mac, choose %s and enter this code.",
	FromAddress: "If it isn’t in the list, enter its address: %s", HideHint: "Hiding this window cancels the code.",
	AdminTitle: "This Mac will be able to control the whole PC", PublicTitle: "This is a public network",
	PublicDetail: "Don’t let anyone else see this code.", Unread: "New Macs you haven’t checked yet: %d",
	MacRights: "What a Mac with this code can do", RunCommand: "Commands", Authority: "As this Windows user, also outside the project folder",
	Transfer: "File transfer", FileScope: "The project and its results", Capture: "Window capture", WindowScope: "Only windows of apps this Mac started",

	UpdateTitle: "Update WinRei Host", ReviewSetup: "Review changes",
	MachineInstall: "Connect your Mac to this PC. Setup adds a Windows service, startup at sign-in and two firewall rules on the chosen network. Access starts paused.",
	MachineUpdate:  "Finish running commands first. Updating restarts the service and checks automatic startup. Approved Macs, pause state and workspaces stay in place.",
	AdminReview:    "Windows will ask for administrator approval. Review the details before confirming any changes.",

	SetupTitle: "Install WinRei Host", SetupDetail: "This preview is unsigned. Windows may warn or block installation.",
	Preview: "Mac connections are unavailable in this preview.",
	Changes: "Installation changes", Scope: "Install for", User: "Current user only", Login: "At sign-in", Startup: "Start in the system tray",
	Install: "Install", InstallFailure: "Installation did not finish. Check the app files and sign-in entry.",
	Completed: "Installation complete", Installed: "WinRei Host is running.", Done: "Done",
	TrayHint: "Open WinRei Host from its icon in the system tray.", ResumeHint: "Access stays paused after restart.",
	Repair: "Repair", RepairTitle: "Repair WinRei Host", RepairDetail: "Restore missing app files or the sign-in entry. Your settings and workspaces stay in place.",
	RepairFailed: "Repair failed. Check file and sign-in permissions.",
}

var korean = Text{
	Tag: "ko",

	Open: "WinRei Host 열기", Quit: "WinRei Host 종료", Pause: "접근 일시 중지", Resume: "접근 재개",
	ConnectMac: "Mac 연결", Disconnect: "연결 해제", Rename: "이름 변경", Save: "저장", Cancel: "취소", Close: "닫기",
	Retry: "다시 시도", Check: "새 Mac 확인하기", Working: "처리 중…",

	ThisPC: "이 PC", Available: "사용 가능", Paused: "일시 중지됨", Unreachable: "연결할 수 없음",
	CanUse: "연결한 Mac이 이 PC를 쓸 수 있습니다.", OpensHere: "Mac을 연결하면 켜집니다.",
	PausedDetail: "연결한 Mac이 이 PC를 쓸 수 없습니다. 실행 중인 작업은 계속됩니다.",

	ReadFailure: "상태를 읽지 못했습니다", ReadHint: "다시 시도해도 같으면 PC를 다시 시작하세요.",
	PauseFailure: "일시 중지하지 못했습니다", StillOpen: "연결한 Mac이 아직 이 PC에 접근할 수 있습니다.",
	ResumeFailure: "접근을 재개하지 못했습니다. 다시 시도하세요.",
	PairFailure:   "연결 코드를 열지 못했습니다. 다시 시도하세요.", CancelFailure: "코드를 취소하지 못했습니다. 연결한 Mac을 확인하세요.",
	DisconnectFailure: "연결을 해제하지 못했습니다. 그 Mac이 아직 접근할 수 있습니다.",
	DismissFailure:    "알림을 닫지 못했습니다. 다시 시도하세요.", RenameFailure: "이름을 저장하지 못했습니다. 다시 시도하세요.",
	NoticesFirst: "새 Mac부터 확인하세요. 그다음에 다른 Mac을 연결할 수 있습니다.",
	PortTitle:    "다른 프로그램이 연결을 막고 있습니다", PortBusy: "포트 49731이나 49732를 쓰는 프로그램을 끝내세요. 그러면 자동으로 다시 연결됩니다.",
	NetworkTitle: "설치할 때와 다른 네트워크입니다", OtherNetwork: "설치할 때 연결한 네트워크로 바꾸면 자동으로 다시 연결됩니다.",
	RouteTitle: "네트워크를 쓸 수 없습니다", RouteFailure: "PC의 네트워크 연결을 확인하세요. 자동으로 다시 시도하고 있습니다.",
	Expired: "연결 코드의 시간이 지났습니다.", TooMany: "코드를 여러 번 잘못 입력해 닫았습니다.",
	NotAdded: "Mac이 코드를 입력했지만 연결하지 못했습니다.", NewCode: "‘Mac 연결’을 눌러 새 코드를 받으세요.",
	NewMacIn: "새 Mac이 연결됐습니다", NewMacComing: "새 Mac이 연결하고 있습니다", NewMacGone: "새 Mac이 연결했다가 나갔습니다",
	NewMacUnused: "새 Mac이 연결을 마치지 않았습니다",
	IsMine:       "이미 이 PC를 쓸 수 있습니다. 모르는 Mac이면 연결을 해제하세요.",
	StrangerHint: "모르는 Mac이면 연결을 해제하세요.", EndedDetail: "연결했던 Mac이 지금은 목록에 없습니다.",
	UnusedDetail: "코드는 맞았지만 제시간에 연결하지 않아 권한을 지웠습니다.",

	Macs: "연결한 Mac", NoMacs: "아직 연결한 Mac이 없습니다.",
	ConnectHint: "‘Mac 연결’을 누르면 연결 코드가 나옵니다. 그 코드를 Mac의 WinRei에 입력하세요.",
	Since:       "%s 연결", Undated: "날짜를 기록하기 전에 연결", Connecting: "연결 중", TimeLeft: "남음",
	DisconnectAsk: "다시 연결하려면 새 코드가 필요합니다. 이미 실행한 프로그램은 계속 실행될 수 있습니다.",
	AdminLimit:    "관리자 계정이라, 악의적인 Mac이면 연결을 해제해도 막지 못할 수 있습니다.",
	Alias:         "이 PC에서 보이는 이름", OnlyHere: "이 PC에서만 보입니다. 원래 이름: %s",
	BadName: "보이는 글자로 1~64자, 한 줄로 입력하세요.",

	FromList:    "Mac에서 이 PC(%s)를 고르고 이 코드를 입력하세요.",
	FromAddress: "목록에 없으면 주소를 입력하세요: %s", HideHint: "이 창을 숨기면 코드가 취소됩니다.",
	AdminTitle: "이 Mac이 PC 전체를 제어할 수 있습니다", PublicTitle: "공용 네트워크입니다",
	PublicDetail: "이 코드를 다른 사람에게 보이지 마세요.", Unread: "아직 확인하지 않은 새 Mac: %d대",
	MacRights: "이 코드를 입력한 Mac이 할 수 있는 일", RunCommand: "명령 실행", Authority: "Windows 계정 권한으로, 프로젝트 폴더 밖에서도",
	Transfer: "파일 전송", FileScope: "프로젝트와 결과 파일", Capture: "화면 캡처", WindowScope: "이 Mac이 실행한 앱의 창만",

	UpdateTitle: "WinRei Host 업데이트", ReviewSetup: "변경 내용 검토",
	MachineInstall: "Mac을 이 PC에 연결할 수 있도록 Windows 서비스, 로그인 시 자동 시작, 선택한 네트워크의 방화벽 규칙 두 개를 추가합니다. 설치 직후에는 접근이 일시 중지됩니다.",
	MachineUpdate:  "실행 중인 명령을 먼저 마치세요. 서비스를 다시 시작하고 자동 시작 설정을 확인합니다. 승인한 Mac과 일시 중지 상태, 작업 폴더는 유지됩니다.",
	AdminReview:    "Windows에서 관리자 승인을 요청합니다. 그다음에 변경 내용을 확인하고 적용 여부를 결정하세요.",

	SetupTitle: "WinRei Host 설치", SetupDetail: "서명되지 않아 Windows에서 설치를 차단할 수 있습니다.",
	Preview: "이 버전은 Mac 연결을 지원하지 않습니다.",
	Changes: "설치 시 변경 사항", Scope: "설치 범위", User: "현재 사용자만", Login: "로그인 시", Startup: "알림 영역에서 자동 시작",
	Install: "설치", InstallFailure: "설치를 마치지 못했습니다. 설치 파일과 시작 프로그램 설정을 확인하세요.",
	Completed: "설치 완료", Installed: "WinRei Host가 실행 중입니다.", Done: "완료",
	TrayHint: "알림 영역의 WinRei 아이콘을 누르면 이 창이 열립니다.", ResumeHint: "PC를 다시 시작해도 멈춰 있습니다.",
	Repair: "복구", RepairTitle: "WinRei Host 복구", RepairDetail: "누락된 앱 파일이나 자동 시작 등록을 복구합니다. 설정과 작업 폴더는 유지됩니다.",
	RepairFailed: "복구하지 못했습니다. 파일과 자동 시작 등록 권한을 확인하세요.",
}
