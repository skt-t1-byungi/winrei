// Package locale supplies the Host's display languages and copy. The empty
// preference follows Windows. Stored choices are stable tags, never labels.
package locale

import (
	"slices"
	"strings"
)

type Text struct {
	LocalStatus, MacCount                                                                              string
	Held, Continues, NewCommands, Transfer, Capture, RunningJobs, Registration                         string
	OneTimeCode, TimeLeft, MacRights, RunCommand, FileScope, WindowScope                               string
	Repair, RepairTitle, RepairDetail, RepairFailed                                                    string
	PairMac, Expired, TooMany, NotAdded, EnterCode, HideHint, Unread, Authority, PairFailure           string
	NewMac, StrangerHint, Connecting, Connected, NoAccess, EndedDetail, UnusedDetail, KeepsRunning     string
	Disconnect, Dismiss, Undated, CancelFailure, DismissFailure, NoticesFirst, SelfNamed, NotContained string
	FullControl, PortBusy, OtherNetwork, RouteFailure, ManualAddress                                   string
	AddMac, Details, Close, Alias, Save, BadName, OwnName, Registered, Key, RenameFailure              string
	SignIn, Off, Running, Stopped                                                                      string
	Tag, Name, Language, System                                                                        string
	UpdateTitle, MachineInstall, MachineUpdate, AdminReview, ReviewSetup                               string
	ThisPC, SetupTitle, SetupDetail, SettingsTitle, Preview, PausedTitle, PausedDetail                 string
	Changes, Scope, User, Login, Startup                                                               string
	Completed, Installed, Settings, Done, TrayHint                                                     string
	Environment, Refresh, Refreshed                                                                    string
	Commands, Unsupported                                                                              string
	SSH, SFTP, Detected, Undetected, Desktop, Available, Unlock, RDP, Verified, Unverified, Enabled    string
	Macs, NoMacs, Revoke, Review, PauseHint, ResumeHint                                                string
	Install, Cancel, Pause, Resume, Open, Quit, Working, Retry                                         string
	ReadFailure, ReadHint, InstallFailure, LanguageFailure, PauseFailure, ResumeFailure, RevokeFailure string

	SettingUp, Updating, SettingUpNote string
}

var catalog = []*Text{&english, &korean}

// Tags also determines menu order. The first language is the fallback.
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
	LocalStatus: "PC status", MacCount: "%d registered",
	Held: "Paused", Continues: "Unaffected", NewCommands: "New commands", Transfer: "File transfer", Capture: "Window capture", RunningJobs: "Running jobs", Registration: "Mac registrations",
	OneTimeCode: "One-time code", TimeLeft: "left", MacRights: "What a Mac with this code can do", RunCommand: "Commands", FileScope: "Workspace only", WindowScope: "Only windows of apps it launches",
	Repair: "Repair", RepairTitle: "Repair WinRei Host", RepairDetail: "Restore missing app files or the sign-in entry. Your settings and workspaces stay in place.", RepairFailed: "Repair failed. Check file and sign-in permissions.",
	PairMac: "Pair a Mac", Expired: "Code expired", TooMany: "Too many incorrect attempts. Start again for a new code.", NotAdded: "A Mac entered the code but couldn’t be added. Start again for a new code.",
	EnterCode: "Enter this code in WinRei on your Mac.", HideHint: "Hiding this window cancels the code.", Unread: "Macs you haven’t confirmed yet: %d",
	NewMac: "Check the new Mac", StrangerHint: "If you don’t know this Mac, disconnect it.", Connecting: "Connecting", Connected: "Connected", NoAccess: "No access",
	EndedDetail: "This Mac’s access was removed.", UnusedDetail: "It didn’t connect in time, so this access was removed without being used. Earlier registrations stay as they were.",
	KeepsRunning: "Programs it already started may keep running.", Disconnect: "Disconnect", Dismiss: "OK", Undated: "Added before dates were recorded",
	CancelFailure: "Couldn’t cancel the code. Check the registered Macs.", DismissFailure: "Couldn’t close this notice. Try again.", NoticesFirst: "Check the new Macs above before you connect another.", SelfNamed: "Name sent by the Mac: %s", NotContained: "With administrator rights, a hostile Mac can get around this.",
	Authority: "Can run commands as this Windows user\nand access files outside the workspace", FullControl: "Administrator: can control this whole PC\nPause or removal can’t stop a hostile Mac",
	PortBusy: "Another program uses port 49731 or 49732. Close it to connect a Mac.", OtherNetwork: "Not on the network you approved during setup. Macs can’t connect here.",
	RouteFailure: "Can’t accept Mac connections right now. Trying again.", ManualAddress: "If your Mac doesn’t find this PC, enter", PairFailure: "Couldn’t open a code. Try again.",
	AddMac: "Connect a new Mac", Details: "Details", Close: "Close", Alias: "Name on this PC", Save: "Save", BadName: "Use 1 to 64 visible characters on one line.", OwnName: "Name sent by the Mac", Registered: "Registration name", Key: "Key fingerprint", RenameFailure: "Couldn’t save the name. Try again.",
	Tag: "en", Name: "English", Language: "Display language", System: "System",
	UpdateTitle: "Update WinRei Host", ReviewSetup: "Review changes",
	MachineInstall: "Connect your Mac to this PC. Setup adds a Windows service, startup at sign-in and two firewall rules on the chosen network. Access starts paused.",
	MachineUpdate:  "Finish running commands first. Updating restarts the service and checks automatic startup. Approved Macs, pause state and workspaces stay in place.",
	AdminReview:    "Windows will ask for administrator approval. Review the details before confirming any changes.",
	ThisPC:         "This PC", SetupTitle: "Install WinRei Host", SetupDetail: "This preview is unsigned. Windows may warn or block installation.",
	SettingsTitle: "Host settings", Preview: "Mac connections are unavailable in this preview.",
	PausedTitle: "Access paused", PausedDetail: "New commands, transfers and captures are paused.\nRunning jobs continue.",
	Changes: "Installation changes", Scope: "Install for", User: "Current user only", Login: "At sign-in", Startup: "Start in the system tray",

	Completed: "Installation complete", Installed: "WinRei Host is running.",
	TrayHint: "Open settings from the WinRei icon in the system tray.",

	Settings: "Open settings", Done: "Done", Environment: "PC environment details",
	Refresh: "Refresh", Refreshed: "Updated",
	Commands: "Commands and files", Unsupported: "No Mac support yet",
	SignIn: "Sign in or reconnect", Off: "Off", Running: "Running", Stopped: "Inactive",
	SSH: "OpenSSH server", SFTP: "SFTP server", Detected: "Detected", Undetected: "Not detected",
	Desktop: "Desktop session", Available: "Available", Unlock: "Sign in or unlock",
	RDP: "Remote Desktop host", Verified: "Connection verified", Unverified: "Connection untested", Enabled: "Enabled · untested",
	Macs: "Registered Macs", NoMacs: "No Macs registered.", Review: "Revoke…", Revoke: "Revoke",
	PauseHint:  "Running jobs continue while paused.",
	ResumeHint: "Access stays paused after restart.",
	Install:    "Install", Cancel: "Cancel", Pause: "Pause access", Resume: "Resume access", Open: "Open Host", Quit: "Quit Host", Working: "Working…", Retry: "Try again",
	ReadFailure: "Can’t read Host settings", ReadHint: "Check the installation, sign-in entry and file permissions, then try again.",
	InstallFailure:  "Installation did not finish. Check the app files and sign-in entry.",
	LanguageFailure: "Couldn’t save your display language. Try again.",
	PauseFailure:    "Couldn’t pause access. Check the current status.", ResumeFailure: "Couldn’t resume access. Check the current status.",
	RevokeFailure: "Couldn’t revoke access. Check the registered Macs.",

	SettingUp: "Installing WinRei Host…", Updating: "Updating WinRei Host…", SettingUpNote: "WinRei Host opens when this is done.",
}

var korean = Text{
	LocalStatus: "PC 상태", MacCount: "%d대 등록됨",
	Held: "멈춘 작업", Continues: "유지되는 항목", NewCommands: "새 명령", Transfer: "파일 전송", Capture: "화면 캡처", RunningJobs: "실행 중인 작업", Registration: "Mac 등록 정보",
	OneTimeCode: "일회용 코드", TimeLeft: "남음", MacRights: "이 코드를 입력한 Mac의 권한", RunCommand: "명령 실행", FileScope: "작업 폴더 안에서만", WindowScope: "이 Mac이 실행한 앱의 창만",
	Repair: "복구", RepairTitle: "WinRei Host 복구", RepairDetail: "누락된 앱 파일이나 자동 시작 등록을 복구합니다. 설정과 작업 폴더는 유지됩니다.", RepairFailed: "복구하지 못했습니다. 파일과 자동 시작 등록 권한을 확인하세요.",
	PairMac: "Mac 연결", Expired: "코드가 만료되었습니다.", TooMany: "코드를 여러 번 잘못 입력했습니다. 새 코드로 다시 시작하세요.", NotAdded: "Mac이 코드를 입력했지만 등록하지 못했습니다. 새 코드로 다시 시작하세요.",
	EnterCode: "Mac의 WinRei에 이 코드를 입력하세요.", HideHint: "이 창을 숨기면 코드가 취소됩니다.", Unread: "아직 확인하지 않은 새 Mac: %d대",
	NewMac: "새 Mac을 확인하세요", StrangerHint: "모르는 Mac이면 연결을 끊으세요.", Connecting: "연결 중", Connected: "연결됨", NoAccess: "권한 없음",
	EndedDetail: "이 Mac의 권한이 삭제되었습니다.", UnusedDetail: "제시간에 연결하지 않아 이번 권한은 쓰이지 않고 삭제되었습니다. 이전에 등록한 권한은 그대로입니다.",
	KeepsRunning: "이미 실행한 프로그램은 계속 실행될 수 있습니다.", Disconnect: "연결 끊기", Dismiss: "확인", Undated: "날짜를 기록하기 전에 등록",
	CancelFailure: "코드를 취소하지 못했습니다. 등록된 Mac을 확인하세요.", DismissFailure: "알림을 닫지 못했습니다. 다시 시도하세요.", NoticesFirst: "위에 있는 새 Mac부터 확인한 뒤 연결하세요.", SelfNamed: "Mac이 보낸 이름: %s", NotContained: "관리자 권한이 있으면 악의적인 Mac은 이 조치를 피할 수 있습니다.",
	Authority: "현재 Windows 계정의 권한으로 실행\n작업 폴더 밖의 파일에도 접근 가능", FullControl: "관리자 계정이므로 PC 전체를 제어 가능\n악의적인 Mac은 중지·삭제로 막지 못함",
	PortBusy: "다른 프로그램이 49731 또는 49732 포트를 사용 중입니다. 종료해야 Mac을 연결할 수 있습니다.", OtherNetwork: "설치할 때 승인한 네트워크가 아닙니다. 여기서는 Mac을 연결할 수 없습니다.",
	RouteFailure: "지금은 Mac 연결을 받을 수 없습니다. 다시 시도하는 중입니다.", ManualAddress: "Mac에서 이 PC를 찾지 못하면 입력하세요:", PairFailure: "코드를 열지 못했습니다. 다시 시도하세요.",
	AddMac: "새 Mac 연결", Details: "상세", Close: "닫기", Alias: "이 PC에서 표시할 이름", Save: "저장", BadName: "보이는 글자로 1~64자, 한 줄로 입력하세요.", OwnName: "Mac이 보낸 이름", Registered: "등록 이름", Key: "키 지문", RenameFailure: "이름을 저장하지 못했습니다. 다시 시도하세요.",
	Tag: "ko", Name: "한국어", Language: "표시 언어", System: "시스템",
	UpdateTitle: "WinRei Host 업데이트", ReviewSetup: "변경 내용 검토",
	MachineInstall: "Mac을 이 PC에 연결할 수 있도록 Windows 서비스, 로그인 시 자동 시작, 선택한 네트워크의 방화벽 규칙 두 개를 추가합니다. 설치 직후에는 접근이 일시 중지됩니다.",
	MachineUpdate:  "실행 중인 명령을 먼저 마치세요. 서비스를 다시 시작하고 자동 시작 설정을 확인합니다. 승인한 Mac과 일시 중지 상태, 작업 폴더는 유지됩니다.",
	AdminReview:    "Windows에서 관리자 승인을 요청합니다. 그다음에 변경 내용을 확인하고 적용 여부를 결정하세요.",
	ThisPC:         "이 PC", SetupTitle: "WinRei Host 설치", SetupDetail: "서명되지 않아 Windows에서 설치를 차단할 수 있습니다.",
	SettingsTitle: "호스트 설정", Preview: "이 버전은 Mac 연결을 지원하지 않습니다.",
	PausedTitle: "일시 중지됨", PausedDetail: "새 명령과 파일 전송, 화면 캡처가 멈췄습니다.\n실행 중인 작업은 계속됩니다.",
	Changes: "설치 시 변경 사항", Scope: "설치 범위", User: "현재 사용자만", Login: "로그인 시", Startup: "알림 영역에서 자동 시작",

	Completed: "설치 완료", Installed: "WinRei Host가 실행 중입니다.",
	TrayHint: "알림 영역의 WinRei 아이콘에서 설정을 열 수 있습니다.",

	Settings: "설정 열기", Done: "완료", Environment: "PC 환경 상세 정보",
	Refresh: "새로 고침", Refreshed: "확인 완료",
	Commands: "명령과 파일 전송", Unsupported: "Mac 연결 미지원",
	SignIn: "로그인 또는 재연결 필요", Off: "꺼짐", Running: "실행 중", Stopped: "중지됨",
	SSH: "OpenSSH 서버", SFTP: "SFTP 서버", Detected: "감지됨", Undetected: "감지되지 않음",
	Desktop: "데스크톱 세션", Available: "사용 가능", Unlock: "로그인 또는 잠금 해제 필요",
	RDP: "원격 데스크톱 호스트", Verified: "연결 확인됨", Unverified: "연결 미확인", Enabled: "켜짐 · 연결 미확인",
	Macs: "등록된 Mac", NoMacs: "등록된 Mac이 없습니다.", Review: "권한 해제…", Revoke: "권한 해제",
	PauseHint:  "일시 중지해도 실행 중인 작업은 계속됩니다.",
	ResumeHint: "PC를 다시 시작해도 일시 중지 상태가 유지됩니다.",
	Install:    "설치", Cancel: "취소", Pause: "일시 중지", Resume: "접근 재개", Open: "호스트 열기", Quit: "호스트 종료", Working: "처리 중…", Retry: "다시 시도",
	ReadFailure: "호스트 설정을 열 수 없습니다", ReadHint: "설치 파일과 시작 프로그램 설정을 확인한 후 다시 시도하세요.",
	InstallFailure:  "설치를 마치지 못했습니다. 설치 파일과 시작 프로그램 설정을 확인하세요.",
	LanguageFailure: "표시 언어를 저장하지 못했습니다. 다시 시도하세요.",
	PauseFailure:    "일시 중지하지 못했습니다. 현재 상태를 확인하세요.", ResumeFailure: "접근을 재개하지 못했습니다. 현재 상태를 확인하세요.",
	RevokeFailure: "권한을 해제하지 못했습니다. 등록된 Mac을 확인하세요.",

	SettingUp: "WinRei Host 설치하는 중…", Updating: "WinRei Host 업데이트하는 중…", SettingUpNote: "끝나면 WinRei Host가 열립니다.",
}
