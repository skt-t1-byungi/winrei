// Package locale supplies the Host's display languages and copy. The Host
// shows the language of Windows.
package locale

import (
	"slices"

	"github.com/egoist/mygo/i18n"
)

type Text struct {
	Tag string
	End string // of a sentence that another one follows

	Open, Quit, Pause, Resume, ConnectMac, Disconnect, Rename, Save, Cancel, Close, Retry, Check, Working string

	ThisPC, Available, Paused, Unreachable, CanUse, OpensHere, PausedDetail string

	ReadFailure, ReadHint, PauseFailure, StillOpen, ResumeFailure, PairFailure, CancelFailure         string
	DisconnectFailure, DismissFailure, RenameFailure, NoticesFirst                                    string
	PortTitle, PortBusy, NetworkTitle, OtherNetwork, RouteTitle, RouteFailure                         string
	Expired, TooMany, NotAdded, NewCode                                                               string
	NewMacIn, NewMacComing, NewMacGone, NewMacUnused, IsMine, StrangerHint, EndedDetail, UnusedDetail string

	Macs, NoMacs, ConnectHint, Since, Undated, Connecting, TimeLeft, DisconnectAsk, DisconnectAdmin, AdminLimit, Alias, OnlyHere, BadName string

	FromList, FromAddress, HideHint, AdminTitle, PublicTitle, PublicDetail, Unread string
	MacRights, RunCommand, Authority, Transfer, FileScope, Capture, WindowScope    string

	SettingUp, Updating, SettingUpNote string

	SetupTitle, SetupDetail, Preview, Changes, Scope, User, Login, Startup    string
	Install, InstallFailure, Completed, Installed, Done, TrayHint, ResumeHint string
	Repair, RepairTitle, RepairDetail, RepairFailed                           string
}

var catalog = []*Text{&english, &korean, &japanese, &simplified, &traditional}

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

// For returns the text that suits a reader of these languages best.
func For(tags ...string) *Text {
	for i, tag := range tags {
		tags[i] = i18n.Normalize(tag)
	}
	return catalog[max(0, slices.Index(Tags(), i18n.Match(tags, Tags())))]
}

var english = Text{
	Tag: "en", End: ". ",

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
	Since:       "Connected on %s", Undated: "Connected before dates were recorded", Connecting: "Connecting", TimeLeft: "%s left",
	DisconnectAsk:   "It needs a new code to connect again. Programs it already started may keep running.",
	DisconnectAdmin: "It needs a new code to connect again. A hostile Mac may keep administrator access.",
	AdminLimit:      "This is an administrator account, so disconnecting may not stop a hostile Mac.",
	Alias:           "Name on this PC", OnlyHere: "Only this PC shows it. Original name: %s",
	BadName: "Use 1 to 64 visible characters on one line.",

	FromList:    "On your Mac, choose %s and enter this code.",
	FromAddress: "If it isn’t in the list, enter its address: %s", HideHint: "Hiding this window cancels the code.",
	AdminTitle: "This Mac will be able to control the whole PC", PublicTitle: "This is a public network",
	PublicDetail: "Don’t let anyone else see this code.", Unread: "New Macs you haven’t checked yet: %d",
	MacRights: "What a Mac with this code can do", RunCommand: "Commands", Authority: "As this Windows user, also outside the project",
	Transfer: "File transfer", FileScope: "The project and its results", Capture: "Window capture and control", WindowScope: "Only windows of apps this Mac started",

	SettingUp: "Installing WinRei Host…", Updating: "Updating WinRei Host…", SettingUpNote: "WinRei Host opens when this is done.",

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
	Tag: "ko", End: ". ",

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
	Since:       "%s 연결", Undated: "날짜를 기록하기 전에 연결", Connecting: "연결 중", TimeLeft: "%s 남음",
	DisconnectAsk:   "다시 연결하려면 새 코드가 필요합니다. 이미 실행한 프로그램은 계속 실행될 수 있습니다.",
	DisconnectAdmin: "다시 연결하려면 새 코드가 필요합니다. 악의적인 Mac에는 관리자 권한이 남을 수 있습니다.",
	AdminLimit:      "관리자 계정이라, 악의적인 Mac이면 연결을 해제해도 막지 못할 수 있습니다.",
	Alias:           "이 PC에서 보이는 이름", OnlyHere: "이 PC에서만 보입니다. 원래 이름: %s",
	BadName: "보이는 글자로 1~64자, 한 줄로 입력하세요.",

	FromList:    "Mac에서 이 PC(%s)를 고르고 이 코드를 입력하세요.",
	FromAddress: "목록에 없으면 주소를 입력하세요: %s", HideHint: "이 창을 숨기면 코드가 취소됩니다.",
	AdminTitle: "이 Mac이 PC 전체를 제어할 수 있습니다", PublicTitle: "공용 네트워크입니다",
	PublicDetail: "이 코드를 다른 사람에게 보이지 마세요.", Unread: "아직 확인하지 않은 새 Mac: %d대",
	MacRights: "이 코드를 입력한 Mac이 할 수 있는 일", RunCommand: "명령 실행", Authority: "Windows 계정 권한으로, 프로젝트 폴더 밖에서도",
	Transfer: "파일 전송", FileScope: "프로젝트와 결과 파일", Capture: "창 캡처와 조작", WindowScope: "이 Mac이 실행한 앱의 창만",

	SettingUp: "WinRei Host 설치하는 중…", Updating: "WinRei Host 업데이트하는 중…", SettingUpNote: "끝나면 WinRei Host가 열립니다.",

	SetupTitle: "WinRei Host 설치", SetupDetail: "서명되지 않아 Windows에서 설치를 차단할 수 있습니다.",
	Preview: "이 버전은 Mac 연결을 지원하지 않습니다.",
	Changes: "설치 시 변경 사항", Scope: "설치 범위", User: "현재 사용자만", Login: "로그인 시", Startup: "알림 영역에서 자동 시작",
	Install: "설치", InstallFailure: "설치를 마치지 못했습니다. 설치 파일과 시작 프로그램 설정을 확인하세요.",
	Completed: "설치 완료", Installed: "WinRei Host가 실행 중입니다.", Done: "완료",
	TrayHint: "알림 영역의 WinRei 아이콘을 누르면 이 창이 열립니다.", ResumeHint: "PC를 다시 시작해도 멈춰 있습니다.",
	Repair: "복구", RepairTitle: "WinRei Host 복구", RepairDetail: "누락된 앱 파일이나 자동 시작 등록을 복구합니다. 설정과 작업 폴더는 유지됩니다.",
	RepairFailed: "복구하지 못했습니다. 파일과 자동 시작 등록 권한을 확인하세요.",
}

var japanese = Text{
	Tag: "ja", End: "。",

	Open: "WinRei Hostを開く", Quit: "WinRei Hostを終了", Pause: "アクセスを一時停止", Resume: "アクセスを再開",
	ConnectMac: "Macを接続", Disconnect: "接続を解除", Rename: "名前を変更", Save: "保存", Cancel: "キャンセル", Close: "閉じる",
	Retry: "再試行", Check: "新しいMacを確認", Working: "処理中…",

	ThisPC: "このPC", Available: "利用可能", Paused: "一時停止中", Unreachable: "接続不可",
	CanUse: "接続済みのMacからこのPCを使えます。", OpensHere: "Macを接続すると使えるようになります。",
	PausedDetail: "接続済みのMacからこのPCは使えません。実行中の処理はそのまま続きます。",

	ReadFailure: "状態を読み込めませんでした", ReadHint: "再試行しても直らない場合は、PCを再起動してください。",
	PauseFailure: "一時停止できませんでした", StillOpen: "接続済みのMacは、まだこのPCを使えます。",
	ResumeFailure: "アクセスを再開できませんでした。もう一度お試しください。",
	PairFailure:   "接続コードを表示できませんでした。もう一度お試しください。", CancelFailure: "コードを取り消せませんでした。接続済みのMacを確認してください。",
	DisconnectFailure: "接続を解除できませんでした。このMacはまだこのPCを使えます。",
	DismissFailure:    "通知を閉じられませんでした。もう一度お試しください。", RenameFailure: "名前を保存できませんでした。もう一度お試しください。",
	NoticesFirst: "先に新しいMacを確認してください。そのあとで別のMacを接続できます。",
	PortTitle:    "別のプログラムが接続を妨げています", PortBusy: "ポート49731または49732を使っているプログラムを終了すると、Macから再び接続できます。",
	NetworkTitle: "セットアップ時とは別のネットワークです", OtherNetwork: "セットアップ時のネットワークに戻すと、Macから再び接続できます。",
	RouteTitle: "ネットワークを利用できません", RouteFailure: "PCのネットワーク接続を確認してください。WinReiは自動で再試行します。",
	Expired: "接続コードの有効期限が切れました。", TooMany: "コードの間違いが続いたため、受け付けを終了しました。",
	NotAdded: "Macでコードが入力されましたが、接続できませんでした。", NewCode: "「Macを接続」を押すと、新しいコードが表示されます。",
	NewMacIn: "新しいMacが接続されました", NewMacComing: "新しいMacが接続しようとしています", NewMacGone: "新しいMacが接続し、その後解除されました",
	NewMacUnused: "新しいMacの接続が完了しませんでした",
	IsMine:       "このMacはすでにPCを使えます。心当たりがなければ、接続を解除してください。",
	StrangerHint: "心当たりのないMacなら、接続を解除してください。", EndedDetail: "このMacは、もう一覧にありません。",
	UnusedDetail: "コードは合っていましたが、時間内に接続されなかったため、アクセス権を取り消しました。",

	Macs: "接続済みのMac", NoMacs: "接続済みのMacはまだありません。",
	ConnectHint: "「Macを接続」を押すと接続コードが表示されます。そのコードをMacのWinReiに入力してください。",
	Since:       "%sに接続", Undated: "接続日の記録なし", Connecting: "接続処理中", TimeLeft: "残り %s",
	DisconnectAsk:   "再接続には新しいコードが必要です。起動済みのプログラムは動き続けることがあります。",
	DisconnectAdmin: "再接続には新しいコードが必要です。悪意のあるMacに管理者権限が残るおそれがあります。",
	AdminLimit:      "管理者アカウントは、解除後も悪用されるおそれがあります。",
	Alias:           "このPCでの表示名", OnlyHere: "このPCだけに表示されます。元の名前: %s",
	BadName: "表示できる文字で1〜64文字、1行で入力してください。",

	FromList:    "Macで%sを選び、このコードを入力してください。",
	FromAddress: "一覧にない場合はアドレスを入力: %s", HideHint: "このウィンドウを隠すとコードは無効になります。",
	AdminTitle: "接続したMacはPC全体を操作できます", PublicTitle: "パブリックネットワークです",
	PublicDetail: "このコードをほかの人に見せないでください。", Unread: "未確認の新しいMac: %d台",
	MacRights: "このコードを入力したMacにできること", RunCommand: "コマンド実行", Authority: "このユーザーの権限（プロジェクト外も可）",
	Transfer: "ファイル転送", FileScope: "プロジェクトとその成果物", Capture: "撮影と操作", WindowScope: "そのMacから起動したアプリのウィンドウのみ",

	SettingUp: "WinRei Hostをインストール中…", Updating: "WinRei Hostを更新中…", SettingUpNote: "完了するとWinRei Hostが開きます。",

	SetupTitle: "WinRei Hostのインストール", SetupDetail: "このプレビュー版には署名がありません。Windowsが警告を表示したり、インストールをブロックしたりすることがあります。",
	Preview: "このプレビュー版ではMacを接続できません。",
	Changes: "インストールによる変更", Scope: "インストール対象", User: "現在のユーザーのみ", Login: "サインイン時", Startup: "通知領域で起動",
	Install: "インストール", InstallFailure: "インストールを完了できませんでした。アプリのファイルとサインイン時の起動設定を確認してください。",
	Completed: "インストール完了", Installed: "WinRei Hostは起動しています。", Done: "完了",
	TrayHint: "通知領域のアイコンからWinRei Hostを開けます。", ResumeHint: "再起動しても一時停止のままです。",
	Repair: "修復", RepairTitle: "WinRei Hostの修復", RepairDetail: "足りないアプリのファイルやサインイン時の起動設定を元に戻します。設定と作業フォルダーはそのまま残ります。",
	RepairFailed: "修復できませんでした。ファイルと起動設定のアクセス許可を確認してください。",
}

var simplified = Text{
	Tag: "zh-Hans", End: "。",

	Open: "打开 WinRei Host", Quit: "退出 WinRei Host", Pause: "暂停访问", Resume: "恢复访问",
	ConnectMac: "连接 Mac", Disconnect: "断开连接", Rename: "重命名", Save: "保存", Cancel: "取消", Close: "关闭",
	Retry: "重试", Check: "查看新 Mac", Working: "请稍候…",

	ThisPC: "这台 PC", Available: "可用", Paused: "已暂停", Unreachable: "无法连接",
	CanUse: "已连接的 Mac 可以使用这台 PC。", OpensHere: "连接 Mac 后即可使用。",
	PausedDetail: "已连接的 Mac 暂时无法使用这台 PC。正在运行的任务不受影响。",

	ReadFailure: "无法读取状态", ReadHint: "如果重试后仍然不行，请重启 PC。",
	PauseFailure: "未能暂停访问", StillOpen: "已连接的 Mac 仍可使用这台 PC。",
	ResumeFailure: "未能恢复访问，请重试。",
	PairFailure:   "未能生成连接码，请重试。", CancelFailure: "未能取消连接码，请检查已连接的 Mac。",
	DisconnectFailure: "未能断开这台 Mac，它仍可使用这台 PC。",
	DismissFailure:    "未能关闭通知，请重试。", RenameFailure: "未能保存名称，请重试。",
	NoticesFirst: "请先查看新连接的 Mac，然后再连接其他 Mac。",
	PortTitle:    "端口被其他程序占用", PortBusy: "请关闭占用端口 49731 或 49732 的程序，之后 Mac 就能重新连接。",
	NetworkTitle: "当前网络与安装时不同", OtherNetwork: "切换回安装时使用的网络后，Mac 就能重新连接。",
	RouteTitle: "网络不可用", RouteFailure: "请检查 PC 的网络连接。WinRei 会自动重试。",
	Expired: "连接码已过期。", TooMany: "输错次数过多，连接码已失效。",
	NotAdded: "有 Mac 输入了连接码，但未能连接。", NewCode: "点击“连接 Mac”获取新的连接码。",
	NewMacIn: "新的 Mac 已连接", NewMacComing: "新的 Mac 正在连接", NewMacGone: "新的 Mac 连接过，现已断开",
	NewMacUnused: "新的 Mac 未完成连接",
	IsMine:       "它已经可以使用这台 PC。如果不认识这台 Mac，请断开连接。",
	StrangerHint: "如果不认识这台 Mac，请断开连接。", EndedDetail: "这台 Mac 已不在列表中。",
	UnusedDetail: "连接码输入正确，但没有及时完成连接，因此已收回访问权限。",

	Macs: "已连接的 Mac", NoMacs: "还没有连接任何 Mac。",
	ConnectHint: "点击“连接 Mac”获取连接码，然后在 Mac 上的 WinRei 中输入。",
	Since:       "连接于 %s", Undated: "连接日期未记录", Connecting: "正在连接", TimeLeft: "%s 后失效",
	DisconnectAsk:   "再次连接需要新的连接码。已经启动的程序可能会继续运行。",
	DisconnectAdmin: "再次连接需要新的连接码。恶意 Mac 可能仍保留管理员权限。",
	AdminLimit:      "这是管理员账户，断开连接也未必能阻止恶意 Mac。",
	Alias:           "在这台 PC 上显示的名称", OnlyHere: "仅在这台 PC 上显示。原名称：%s",
	BadName: "请输入 1 到 64 个可见字符，不能换行。",

	FromList:    "在 Mac 上选择 %s，然后输入此连接码。",
	FromAddress: "如果列表中没有，请输入地址：%s", HideHint: "隐藏此窗口会使连接码失效。",
	AdminTitle: "这台 Mac 将能控制整台 PC", PublicTitle: "当前是公用网络",
	PublicDetail: "请勿让他人看到此连接码。", Unread: "尚未查看的新 Mac：%d 台",
	MacRights: "输入此连接码的 Mac 可以", RunCommand: "运行命令", Authority: "以此 Windows 账户的身份，不限于项目文件夹",
	Transfer: "传输文件", FileScope: "项目文件和构建产物", Capture: "截取和操作窗口", WindowScope: "仅限这台 Mac 启动的应用",

	SettingUp: "正在安装 WinRei Host…", Updating: "正在更新 WinRei Host…", SettingUpNote: "完成后会自动打开 WinRei Host。",

	SetupTitle: "安装 WinRei Host", SetupDetail: "此预览版未签名，Windows 可能会发出警告或阻止安装。",
	Preview: "此预览版不支持连接 Mac。",
	Changes: "安装时的更改", Scope: "安装范围", User: "仅当前用户", Login: "登录时", Startup: "在系统托盘中启动",
	Install: "安装", InstallFailure: "安装未完成。请检查应用文件和登录启动项。",
	Completed: "安装完成", Installed: "WinRei Host 正在运行。", Done: "完成",
	TrayHint: "点击系统托盘中的图标即可打开 WinRei Host。", ResumeHint: "重启后仍保持暂停。",
	Repair: "修复", RepairTitle: "修复 WinRei Host", RepairDetail: "恢复缺失的应用文件或登录启动项。设置和项目副本会保留。",
	RepairFailed: "修复失败。请检查文件和启动项的权限。",
}

var traditional = Text{
	Tag: "zh-Hant", End: "。",

	Open: "開啟 WinRei Host", Quit: "結束 WinRei Host", Pause: "暫停存取", Resume: "恢復存取",
	ConnectMac: "連接 Mac", Disconnect: "中斷連線", Rename: "重新命名", Save: "儲存", Cancel: "取消", Close: "關閉",
	Retry: "再試一次", Check: "查看新的 Mac", Working: "處理中…",

	ThisPC: "這台 PC", Available: "可使用", Paused: "已暫停", Unreachable: "無法連線",
	CanUse: "已連線的 Mac 可以使用這台 PC。", OpensHere: "連接 Mac 後就能使用。",
	PausedDetail: "已連線的 Mac 暫時無法使用這台 PC。執行中的工作會繼續。",

	ReadFailure: "無法讀取狀態", ReadHint: "如果再試一次還是不行，請重新啟動 PC。",
	PauseFailure: "無法暫停存取", StillOpen: "已連線的 Mac 仍可使用這台 PC。",
	ResumeFailure: "無法恢復存取，請再試一次。",
	PairFailure:   "無法產生連線碼，請再試一次。", CancelFailure: "無法取消連線碼，請檢查已連線的 Mac。",
	DisconnectFailure: "無法中斷這台 Mac 的連線，它仍可使用這台 PC。",
	DismissFailure:    "無法關閉通知，請再試一次。", RenameFailure: "無法儲存名稱，請再試一次。",
	NoticesFirst: "請先查看新連線的 Mac，再連接其他 Mac。",
	PortTitle:    "連接埠遭其他程式佔用", PortBusy: "請關閉佔用連接埠 49731 或 49732 的程式，Mac 就能重新連線。",
	NetworkTitle: "目前的網路和安裝時不同", OtherNetwork: "切換回安裝時使用的網路，Mac 就能重新連線。",
	RouteTitle: "網路無法使用", RouteFailure: "請檢查 PC 的網路連線。WinRei 會自動重試。",
	Expired: "連線碼已過期。", TooMany: "輸入錯誤太多次，連線碼已失效。",
	NotAdded: "有 Mac 輸入了連線碼，但沒有連線成功。", NewCode: "按一下「連接 Mac」取得新的連線碼。",
	NewMacIn: "新的 Mac 已連線", NewMacComing: "新的 Mac 正在連線", NewMacGone: "新的 Mac 曾連線，現已中斷",
	NewMacUnused: "新的 Mac 沒有完成連線",
	IsMine:       "它已經可以使用這台 PC。如果不認得這台 Mac，請中斷連線。",
	StrangerHint: "如果不認得這台 Mac，請中斷連線。", EndedDetail: "這台 Mac 已不在清單中。",
	UnusedDetail: "連線碼輸入正確，但沒有及時完成連線，因此已收回存取權。",

	Macs: "已連線的 Mac", NoMacs: "還沒有連接任何 Mac。",
	ConnectHint: "按一下「連接 Mac」取得連線碼，再到 Mac 上的 WinRei 輸入。",
	Since:       "%s 連線", Undated: "未記錄連線日期", Connecting: "連線中", TimeLeft: "%s 後失效",
	DisconnectAsk:   "再次連線需要新的連線碼。已經啟動的程式可能會繼續執行。",
	DisconnectAdmin: "再次連線需要新的連線碼。惡意的 Mac 可能仍保有系統管理員權限。",
	AdminLimit:      "這是系統管理員帳戶，中斷連線未必擋得住惡意的 Mac。",
	Alias:           "在這台 PC 上顯示的名稱", OnlyHere: "只在這台 PC 上顯示。原本的名稱：%s",
	BadName: "請輸入 1 到 64 個可見字元，不可換行。",

	FromList:    "在 Mac 上選擇 %s，然後輸入這組連線碼。",
	FromAddress: "如果清單裡沒有，請輸入位址：%s", HideHint: "隱藏這個視窗會讓連線碼失效。",
	AdminTitle: "這台 Mac 將能控制整台 PC", PublicTitle: "目前使用的是公用網路",
	PublicDetail: "別讓其他人看到這組連線碼。", Unread: "尚未查看的新 Mac：%d 台",
	MacRights: "輸入這組連線碼的 Mac 可以", RunCommand: "執行指令", Authority: "以這個 Windows 帳戶執行，不限專案資料夾",
	Transfer: "傳輸檔案", FileScope: "專案檔案和建置結果", Capture: "擷取和操作視窗", WindowScope: "僅限這台 Mac 啟動的 App",

	SettingUp: "正在安裝 WinRei Host…", Updating: "正在更新 WinRei Host…", SettingUpNote: "完成後會自動開啟 WinRei Host。",

	SetupTitle: "安裝 WinRei Host", SetupDetail: "這個預覽版未經簽署，Windows 可能會發出警告或封鎖安裝。",
	Preview: "這個預覽版無法連接 Mac。",
	Changes: "安裝時的變更", Scope: "安裝範圍", User: "僅限目前使用者", Login: "登入時", Startup: "在通知區域啟動",
	Install: "安裝", InstallFailure: "安裝未完成。請檢查 App 檔案和登入啟動項目。",
	Completed: "安裝完成", Installed: "WinRei Host 正在執行。", Done: "完成",
	TrayHint: "按一下通知區域的圖示即可開啟 WinRei Host。", ResumeHint: "重新啟動後仍會維持暫停。",
	Repair: "修復", RepairTitle: "修復 WinRei Host", RepairDetail: "還原遺失的 App 檔案或登入啟動項目。設定和專案副本會保留。",
	RepairFailed: "修復失敗。請檢查檔案和啟動項目的權限。",
}
