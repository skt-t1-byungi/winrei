// Package locale supplies the Host's display languages and copy. The empty
// preference follows Windows. Stored choices are stable tags, never labels.
package locale

import "strings"

type Text struct {
	Tag, Name, Language, System                                                                        string
	ThisPC, SetupTitle, SetupDetail, SettingsTitle, Preview, PausedTitle, PausedDetail                 string
	Changes, Scope, User, Login, Startup, Preserved                                                    string
	Completed, Installed, Connection, NoAction, Settings, Done, TrayHint                               string
	Environment, Refresh, Refreshed                                                                    string
	Commands, Unsupported                                                                              string
	SSH, SFTP, Detected, Undetected, Desktop, Available, Unlock, RDP, Verified, Unverified, Enabled    string
	Macs, NoMacs, Revoke, Review, PauseHint, ResumeHint                                                string
	Install, Cancel, Pause, Resume, Open, Quit, Working, Retry                                         string
	ReadFailure, ReadHint, InstallFailure, LanguageFailure, PauseFailure, ResumeFailure, RevokeFailure string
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
	if tag == "" {
		return true
	}
	for _, t := range catalog {
		if tag == t.Tag {
			return true
		}
	}
	return false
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
	Tag: "en", Name: "English", Language: "Display language", System: "System",
	ThisPC: "This PC", SetupTitle: "Install WinRei Host", SetupDetail: "This preview is unsigned. Windows may warn or block installation.",
	SettingsTitle: "Host settings", Preview: "This preview does not support Mac connections yet.",
	PausedTitle: "Access paused", PausedDetail: "New commands, transfers and captures are paused. Running jobs continue.",
	Changes: "Installation changes", Scope: "Install for", User: "Current user only", Login: "At sign-in", Startup: "Start in the system tray",
	Preserved: "Only WinRei Host is installed. SSH and firewall settings stay unchanged.",
	Completed: "Installation complete", Installed: "WinRei Host is installed for your account.",
	TrayHint:   "After you select Done, open settings from the WinRei icon in the system tray.",
	Connection: "Mac connection", NoAction: "No additional software is needed.",
	Settings: "Open settings", Done: "Done", Environment: "PC environment details",
	Refresh: "Refresh", Refreshed: "Updated",
	Commands: "Commands and files", Unsupported: "Not supported yet",
	SSH: "OpenSSH server", SFTP: "SFTP server", Detected: "Detected", Undetected: "Not detected",
	Desktop: "Desktop session", Available: "Available", Unlock: "Sign in or unlock",
	RDP: "Remote Desktop", Verified: "Connection verified", Unverified: "Connection untested", Enabled: "Enabled · untested",
	Macs: "Registered Macs", NoMacs: "No Macs registered.", Review: "Revoke…", Revoke: "Revoke",
	PauseHint:  "Pausing allows running jobs to finish. Personal SSH stays available.",
	ResumeHint: "Access stays paused after restart. Resume it on this PC.",
	Install:    "Install", Cancel: "Cancel", Pause: "Pause access", Resume: "Resume access", Open: "Open Host", Quit: "Quit Host", Working: "Working…", Retry: "Try again",
	ReadFailure: "Can’t read Host settings", ReadHint: "Check the installation, sign-in entry and file permissions, then try again.",
	InstallFailure:  "Installation did not finish. Check the app files and sign-in entry.",
	LanguageFailure: "Couldn’t save your display language. Try again.",
	PauseFailure:    "Couldn’t pause access. Check the current status.", ResumeFailure: "Couldn’t resume access. Check the current status.",
	RevokeFailure: "Couldn’t revoke access. Check the registered Macs.",
}

var korean = Text{
	Tag: "ko", Name: "한국어", Language: "표시 언어", System: "시스템",
	ThisPC: "이 PC", SetupTitle: "WinRei Host 설치", SetupDetail: "서명되지 않은 버전입니다. Windows에서 설치를 차단할 수 있습니다.",
	SettingsTitle: "호스트 설정", Preview: "이 버전에서는 Mac 연결을 지원하지 않습니다.",
	PausedTitle: "일시 중지됨", PausedDetail: "새 명령과 파일 전송, 화면 캡처를 중지했습니다. 실행 중인 작업은 계속됩니다.",
	Changes: "설치 시 변경 사항", Scope: "설치 범위", User: "현재 사용자만", Login: "로그인 시", Startup: "알림 영역에서 자동 시작",
	Preserved: "WinRei Host만 설치합니다. SSH와 방화벽 설정은 변경하지 않습니다.",
	Completed: "설치 완료", Installed: "현재 사용자 계정에 WinRei Host를 설치했습니다.",
	TrayHint:   "완료 후에는 알림 영역의 WinRei 아이콘에서 설정을 열 수 있습니다.",
	Connection: "Mac 연결", NoAction: "추가 설치가 필요하지 않습니다.",
	Settings: "설정 열기", Done: "완료", Environment: "PC 환경 상세 정보",
	Refresh: "새로 고침", Refreshed: "확인 완료",
	Commands: "명령과 파일 전송", Unsupported: "이 버전에서 미지원",
	SSH: "OpenSSH 서버", SFTP: "SFTP 서버", Detected: "감지됨", Undetected: "감지되지 않음",
	Desktop: "데스크톱 세션", Available: "사용 가능", Unlock: "로그인 또는 잠금 해제 필요",
	RDP: "원격 데스크톱", Verified: "연결 확인됨", Unverified: "연결 미확인", Enabled: "켜짐 · 연결 미확인",
	Macs: "등록된 Mac", NoMacs: "등록된 Mac이 없습니다.", Review: "권한 해제…", Revoke: "권한 해제",
	PauseHint:  "일시 중지해도 실행 중인 작업은 계속되고 개인 SSH는 사용할 수 있습니다.",
	ResumeHint: "다시 시작해도 일시 중지 상태가 유지됩니다. 이 PC에서 접근을 재개하세요.",
	Install:    "설치", Cancel: "취소", Pause: "일시 중지", Resume: "접근 재개", Open: "호스트 열기", Quit: "호스트 종료", Working: "처리 중…", Retry: "다시 시도",
	ReadFailure: "호스트 설정을 읽을 수 없습니다", ReadHint: "설치 파일과 시작 프로그램 설정, 파일 접근 권한을 확인한 후 다시 시도하세요.",
	InstallFailure:  "설치를 마치지 못했습니다. 설치 파일과 시작 프로그램 설정을 확인하세요.",
	LanguageFailure: "표시 언어를 저장하지 못했습니다. 다시 시도하세요.",
	PauseFailure:    "일시 중지하지 못했습니다. 현재 상태를 확인하세요.", ResumeFailure: "접근을 재개하지 못했습니다. 현재 상태를 확인하세요.",
	RevokeFailure: "권한을 해제하지 못했습니다. 등록된 Mac을 확인하세요.",
}
