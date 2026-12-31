package main

import (
	"bytes"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"net/netip"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/host/locale"
	"github.com/skt-t1-byungi/winrei/internal/host/setup"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"golang.org/x/sys/windows"
)

// What each language must say about the rights, the update and running commands.
var (
	consent = map[string][]string{"en": {"administrator", "full control", "trust everyone"}, "ko": {"관리자 계정", "전체를 제어", "신뢰할 때만"},
		"ja": {"管理者アカウント", "PC全体を操作", "全員を信頼"}, "zh-Hans": {"管理员账户", "完全控制", "信任此网络"}, "zh-Hant": {"系統管理員帳戶", "完全控制", "信任這個網路"}}
	kept = map[string][]string{"en": {"Approved Macs", "Finish running commands"}, "ko": {"승인한 Mac", "실행 중인 명령이 없을 때"},
		"ja": {"接続済みのMac", "コマンドが終わってから"}, "zh-Hans": {"已连接的 Mac", "请先等正在运行的命令结束"}, "zh-Hant": {"已連線的 Mac", "請先等執行中的指令結束"}}
	working = map[string][3]string{"en": {"open WinRei Host again", "A command is still running", "couldn’t check"}, "ko": {"WinRei Host를 다시 열", "실행 중인 명령이 있습니다", "확인하지 못했습니다"},
		"ja": {"WinRei Hostを開き直す", "実行中のコマンドがあります", "確認できませんでした"}, "zh-Hans": {"重新打开 WinRei Host", "仍有命令正在运行", "无法确认"}, "zh-Hant": {"重新開啟 WinRei Host", "仍有指令正在執行", "無法確認"}}
)

// The approval window is the only place these risks appear before setup.
func TestPlanText(t *testing.T) {
	p := setup.Plan{AccountName: "synthetic", Administrator: true, Address: netip.MustParseAddr("192.168.1.2"), Dir: `C:\Program Files\WinRei`,
		Name: "Windows PC", Network: setup.Network{Name: "Office"}}
	p.Rules = [2]setup.Rule{{ID: "WinReiHost-Enrollment", Interface: "Wi-Fi", Profile: "Public", Port: 49731}, {ID: "WinReiHost-SSH", Interface: "Wi-Fi", Profile: "Public", Port: 49732}}
	for _, lang := range locale.Tags() {
		text := planText(p, lang)
		if !strings.Contains(text, loginText(lang)) {
			t.Error("automatic startup omitted from install consent")
		}
		if !strings.Contains(text, appsText(lang)) {
			t.Error(lang, "Installed apps omitted from install consent")
		}
		for _, want := range append(consent[lang], "synthetic", "Office", "Wi-Fi", "Public", p.Dir, "WinReiHost-Enrollment", "49731", "WinReiHost-SSH", "49732", "SHA-256", "--machine-remove") {
			if !strings.Contains(text, want) {
				t.Error(lang, "missing", want)
			}
		}
		if strings.Contains(text, "%!") {
			t.Error("bad format", text)
		}
	}
	p.Administrator, p.Network.Category = false, 1
	if text := planText(p, "en"); strings.Contains(text, "WARNING") || strings.Contains(text, "trust everyone") {
		t.Error("warning without cause")
	}
}

func TestUpdateText(t *testing.T) {
	old, next := service.Installation{Path: `C:\Program Files\WinRei\WinReiHost.exe`}, service.Installation{}
	old.Digest[0], next.Digest[0] = 0xAB, 0xCD
	for _, lang := range locale.Tags() {
		text := updateText(old, next, lang)
		if !strings.Contains(text, loginText(lang)) {
			t.Error("automatic startup omitted from update consent")
		}
		if !strings.Contains(text, appsText(lang)) {
			t.Error(lang, "Installed apps omitted from update consent")
		}
		for _, want := range append(kept[lang], old.Path, "AB00", "CD00", "WinReiHost") {
			if !strings.Contains(text, want) {
				t.Error(lang, "missing", want)
			}
		}
		if strings.Contains(text, "%!") {
			t.Error("bad format", text)
		}
	}
}

func TestUpdateApproval(t *testing.T) {
	old, next := service.Installation{}, service.Installation{}
	old.Digest[0], next.Digest[0] = 0xAB, 0xCD
	for _, lang := range locale.Tags() {
		for _, review := range []bool{false, true} {
			for _, activity := range []setup.Activity{setup.ActivityIdle, setup.ActivityBusy, setup.ActivityUnknown} {
				for _, answer := range []int{-1, 1, 0} {
					asked := false
					show := func(_ uint32, heading, text string, buttons ...string) int {
						if asked || !slices.Equal(buttons, []string{pick(lang, "Update", "업데이트"), pick(lang, "Cancel", "취소")}) {
							t.Fatal("expected a single question with Cancel last")
						}
						asked = true
						if !strings.Contains(text, working[lang][0]) ||
							review && (!strings.Contains(text, "AB00") || !strings.Contains(text, "CD00")) {
							t.Fatal("missing update consequences or digests", text)
						}
						busy := strings.Contains(heading+text, working[lang][1])
						unknown := strings.Contains(heading+text, working[lang][2])
						if busy != (activity == setup.ActivityBusy) || unknown != (activity == setup.ActivityUnknown) {
							t.Fatal("wrong activity warning", activity, heading, text)
						}
						return answer
					}
					got := approveUpdate(old, next, activity, review, lang, show)
					if asked != (review || activity != setup.ActivityIdle) || got != (!asked || answer == 0) {
						t.Fatal("unexpected approval", activity, review, answer, asked, got)
					}
				}
			}
		}
	}
}

func TestSelectedLogin(t *testing.T) {
	const sid = "S-1-5-21-1-2-3-1001"
	selected := func(s *windows.SID) bool { return s.String() == sid }
	if !selectedLogin([]string{"--sign-in", sid}, selected) {
		t.Fatal("selected account refused")
	}
	for _, args := range [][]string{nil, {"--sign-in"}, {"--sign-in", sid, "extra"}, {"--sign-in", "S-1-5-21-1-2-3-1002"}, {"--sign-in", "invalid"}, {"--other", sid}} {
		if selectedLogin(args, selected) {
			t.Fatal("wrong login", args)
		}
	}
}

func TestLoginArgumentsAfterRestart(t *testing.T) {
	const sid = "S-1-5-21-1-2-3-1001"
	selected := func(s *windows.SID) bool { return s.String() == sid }
	login := []string{"--sign-in", sid}
	for _, restart := range []bool{false, true} {
		args := login
		if restart {
			args = append([]string{restarted}, args...)
		}
		got, again := loginArgs(args)
		if !slices.Equal(got, login) || again != restart || !selectedLogin(got, selected) {
			t.Fatal("lost selected login", args)
		}
	}
	for _, args := range [][]string{
		{restarted}, {restarted, "--worker"}, {restarted, "--machine-install"},
		{restarted, restarted, "--sign-in", sid}, {restarted, "--sign-in"},
		{restarted, "--sign-in", sid, "extra"}, {restarted, "--sign-in", "S-1-5-21-1-2-3-1002"},
	} {
		if got, _ := loginArgs(args); selectedLogin(got, selected) {
			t.Fatal("admitted wrong login", args)
		}
	}
}

// Every outcome has to survive the exit code, because the elevated process
// says nothing else, and has to lead to the right advice in every language.
func TestFailure(t *testing.T) {
	start := service.At(service.StepStart, errors.Join(service.ErrStart, windows.ERROR_SERVICE_REQUEST_TIMEOUT))
	port := service.At(service.StepPorts, errors.Join(setup.ErrPorts, windows.WSAEADDRINUSE))
	records := service.At(service.StepRecords, service.ErrPreserved)
	// The other languages by state: what is left on the PC, or not to do now.
	// An update that stopped halfway has a text of its own.
	const halfway = lost
	left := map[string]map[state]string{
		"ja":      {unchanged: "何も変更を加えていません", partial: "このPCに残っています", halfway: "途中で止まりました", idle: "すでにインストール", unverified: "まだ再インストールせず", restored: "前のバージョンに戻しました", updated: "更新は終わりました"},
		"zh-Hans": {unchanged: "未作任何更改", partial: "部分内容残留", halfway: "中途停止", idle: "已安装", unverified: "先不要重新安装", restored: "已恢复到之前的版本", updated: "更新已完成"},
		"zh-Hant": {unchanged: "沒有任何變更", partial: "仍有部分項目", halfway: "中途停止", idle: "已經安裝", unverified: "先不要重新安裝", restored: "已還原成先前的版本", updated: "更新已完成"},
	}
	for _, tc := range []struct {
		name, command string
		err           error
		state         state
		number        string
		en, ko        []string
	}{
		{"port", installCommand, port, unchanged, "25-10048", []string{"wasn’t installed", "49731", "Nothing on this PC was changed"}, []string{"설치하지 못했습니다", "49731", "바뀐 것은 없습니다"}},
		{"undone", installCommand, errors.Join(start, setup.ErrUndone), unchanged, "11-1053", []string{"Restart this PC", "Nothing on this PC was changed"}, []string{"다시 시작", "바뀐 것은 없습니다"}},
		{"leftover", installCommand, errors.Join(port, setup.ErrLeftover), partial, "25-10048", []string{"still on this PC", "--machine-remove"}, []string{"남아 있습니다", "--machine-remove"}},
		{"unowned leftover", installCommand, errors.Join(records, setup.ErrLeftover), unverified, "32-0", []string{"Don’t install again", "README.txt"}, []string{"다시 설치하지 말고", "README.txt"}},
		{"manual", removeCommand, errors.Join(records, setup.ErrLeftover, setup.ErrManual), unverified, "32-0", []string{"wasn’t removed", "README.txt"}, []string{"제거하지 못했습니다", "README.txt"}},
		{"kept", updateCommand, errors.Join(start, setup.ErrKept), unchanged, "11-1053", []string{"wasn’t updated", "Nothing on this PC was changed"}, []string{"업데이트하지 못했습니다", "바뀐 것은 없습니다"}},
		{"restored", updateCommand, errors.Join(start, setup.ErrRestored), restored, "11-1053", []string{"previous version is back"}, []string{"이전 버전으로 되돌렸습니다"}},
		{"halfway", updateCommand, errors.Join(start, setup.ErrHalfway, service.ErrPreserved), partial, "11-1053", []string{"stopped halfway", "--machine-remove"}, []string{"중간에 멈췄습니다", "--machine-remove"}},
		{"idle", updateCommand, errors.Join(start, setup.ErrIdle), idle, "11-1053", []string{"already installed", "--machine-remove"}, []string{"이미 설치된", "--machine-remove"}},
		{"startup", updateCommand, errors.Join(setup.ErrCurrent, setup.ErrLogin, service.At(service.StepStartup, windows.ERROR_ACCESS_DENIED)), updated, "29-5", []string{"won’t open by itself", "update is done"}, []string{"저절로 열리지 않습니다", "업데이트는 끝났지만"}},
		{"unknown", installCommand, errors.New("private detail"), unchanged, "21-0", nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := classify(tc.err)
			back := fromExit(uint32(exitCode(err)))
			for _, err := range []error{err, back} {
				f, failed := errors.AsType[*failure](err)
				if !failed || f.state != tc.state || number(f.step, "en") != "Error number "+tc.number || number(f.step, "ko") != "오류 번호 "+tc.number {
					t.Fatalf("%#v", err)
				}
				for _, lang := range locale.Tags() {
					heading, text := f.text(tc.command, lang)
					wants := map[string][]string{"en": tc.en, "ko": tc.ko}[lang]
					if said, ok := left[lang]; ok {
						is := tc.state
						if is == partial && tc.command == updateCommand {
							is = halfway
						}
						if wants = []string{said[is]}; said[is] == "" {
							t.Error("no expectation", tc.state)
						}
						if is == partial || is == halfway || is == idle {
							wants = append(wants, "--machine-remove")
						}
					}
					for _, want := range append(slices.Clone(wants), tc.number) {
						if !strings.Contains(heading+"\n"+text, want) {
							t.Errorf("%q missing in %s: %s", want, heading, text)
						}
					}
					if strings.Contains(heading+text, "private") || strings.Contains(heading+text, "%!") {
						t.Error(text)
					}
				}
			}
			if strings.Contains(back.Error(), "private") {
				t.Error("detail left the elevated process")
			}
		})
	}
	if err := classify(setup.ErrDeclined); fromExit(uint32(exitCode(err))) != setup.ErrDeclined || fromExit(uint32(exitCode(nil))) != nil {
		t.Error("no failure")
	}
}

// Only our own codes may say what is left on the PC.
func TestForeignExit(t *testing.T) {
	changed := map[string]string{"en": "changed", "ko": "바뀐 것은", "ja": "変更", "zh-Hans": "更改", "zh-Hant": "變更"}
	for _, code := range []uint32{1, 2, service.HelperBusy, 0xC0000005, 0xC000013A, 0xFFFFFFFF, uint32(windows.ERROR_ACCESS_DENIED)} {
		f, _ := errors.AsType[*failure](fromExit(code))
		if f == nil || f.state != lost || f.step.Step != service.StepResult || f.step.Code != uint16(code) {
			t.Fatalf("%#x: %#v", code, f)
		}
		for _, lang := range locale.Tags() {
			if _, text := f.text(installCommand, lang); changed[lang] == "" || strings.Contains(text, changed[lang]) {
				t.Error("claims an unknown result", text)
			}
		}
	}
}

// A person who opened the setup file sees nothing after a success and one
// dialog after a failure. Only a Host that stopped is opened again.
func TestFinish(t *testing.T) {
	restarted := classify(errors.Join(service.ErrStart, setup.ErrRestored))
	missing := classify(errors.Join(setup.ErrApps, service.At(service.StepRecords, windows.ERROR_ACCESS_DENIED)))
	for _, tc := range []struct {
		name, command string
		opened, err   error
		retries       []error // results of opening it again
		answers       []int
		wantErr       bool
	}{
		{"installed", installCommand, nil, nil, nil, nil, false},
		{"updated", updateCommand, nil, nil, nil, nil, false},
		{"declined", installCommand, nil, setup.ErrDeclined, nil, nil, true},
		{"removed", removeCommand, nil, nil, nil, []int{0}, false},
		{"failed", installCommand, nil, classify(setup.ErrPorts), nil, []int{0}, true},
		{"missing registration", updateCommand, nil, missing, []error{nil}, []int{0}, true},
		{"restored", updateCommand, nil, restarted, []error{nil}, []int{0}, true},
		{"restored but closed", updateCommand, nil, restarted, []error{windows.ERROR_FILE_NOT_FOUND, nil}, []int{0, 0}, true},
		{"didn't open", installCommand, windows.ERROR_FILE_NOT_FOUND, nil, []error{windows.ERROR_FILE_NOT_FOUND, nil}, []int{0, 0}, false},
		{"didn't open, closed", installCommand, windows.ERROR_FILE_NOT_FOUND, nil, nil, []int{-1}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			retries, answers := tc.retries, tc.answers
			show := func(uint32, string, string, ...string) int {
				if len(answers) == 0 {
					t.Fatal("unexpected dialog")
				}
				n := answers[0]
				answers = answers[1:]
				return n
			}
			open := func() error {
				if len(retries) == 0 {
					t.Fatal("unexpected start")
				}
				err := retries[0]
				retries = retries[1:]
				return err
			}
			err := finish(tc.command, tc.opened, tc.err, "en", show, open)
			if (err != nil) != tc.wantErr || (exitCode(err) != 0) != tc.wantErr || len(answers)+len(retries) != 0 {
				t.Fatal(err, "dialogs left", len(answers), "starts left", len(retries))
			}
		})
	}
}

// Every text has all languages, the same values in it and no leftovers.
func TestWords(t *testing.T) {
	used := map[string]bool{}
	for _, why := range advice {
		used[why[0]] = true
	}
	for _, name := range []string{"machine_windows.go", "failure_windows.go", "open_windows.go"} {
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			var texts []ast.Expr
			switch n := n.(type) {
			case *ast.CallExpr:
				if f, ok := n.Fun.(*ast.Ident); ok && f.Name == "pick" {
					texts = n.Args[1:2]
				} else if ok && f.Name == "line" {
					texts = n.Args[:1]
				}
			case *ast.CompositeLit:
				if len(n.Elts) == 2 {
					texts = n.Elts[:1]
				}
			}
			for _, e := range texts {
				if l, ok := e.(*ast.BasicLit); ok && l.Kind == token.STRING {
					text, _ := strconv.Unquote(l.Value)
					used[text] = text != ""
				}
			}
			return true
		})
	}
	verbs := regexp.MustCompile(`%[a-zA-Z]`)
	for text, use := range used {
		for _, lang := range locale.Tags()[2:] {
			if got := words()[text][lang]; use && (got == "" || !slices.Equal(verbs.FindAllString(got, -1), verbs.FindAllString(text, -1))) {
				t.Errorf("%s of %q: %q", lang, text, got)
			}
		}
	}
	for text := range words() {
		if !used[text] {
			t.Errorf("unused %q", text)
		}
	}
}

// The elevated options are for the program itself, and nothing works without
// elevation.
func TestMachineOptions(t *testing.T) {
	for _, args := range [][]string{{"--machine-other"}, {installCommand, "--other"}, {installCommand, review, quiet}, {removeCommand, quiet}, {planCommand, quiet}, {removeCommand, quietIn + "ko"}, {installCommand, quietIn + "ko"}, {updateCommand, quietIn + "ko", review}, {updateCommand, quietIn}, {updateCommand, quietIn + "xx"}, {removeCommand, reviewIn}, {removeCommand, reviewIn + "xx"}, {planCommand, reviewIn + "ko"}} {
		if err := machineSetup(args, io.Discard); err == nil || err.Error() != "invalid-options" {
			t.Error(args, err)
		}
	}
	if windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("needs an account without elevation")
	}
	for _, command := range []string{installCommand, updateCommand, removeCommand} {
		f, _ := errors.AsType[*failure](change(command, false, "en"))
		if f == nil || f.state != unchanged || f.step.Step != service.StepElevate {
			t.Error(command, f)
		}
	}
}

// Without this resource Windows may run the program in a compatibility job,
// where the service refuses to open the approval window, and has no task
// dialogs or sharp text.
func TestManifest(t *testing.T) {
	const manifest = 24 // RT_MANIFEST
	info, err := windows.FindResource(0, windows.CREATEPROCESS_MANIFEST_RESOURCE_ID, windows.ResourceID(manifest))
	if err != nil {
		t.Fatal(err)
	}
	got, err := windows.LoadResourceData(0, info)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("app.manifest")
	if err != nil || !bytes.Equal(got, bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n"))) {
		t.Fatal("rebuild rsrc_windows_amd64.syso with go -C tools/mygo run ./winres", err)
	}
}

func TestHostFileResources(t *testing.T) {
	for _, kind := range []windows.ResourceID{14, 16} { // RT_GROUP_ICON and RT_VERSION
		res, err := windows.FindResource(0, windows.ResourceID(1), kind)
		if err != nil {
			t.Fatal(kind, err)
		}
		data, err := windows.LoadResourceData(0, res)
		if err != nil || len(data) == 0 {
			t.Fatal(kind, "empty resource", err)
		}
	}
}

func TestRemovalApproval(t *testing.T) {
	const dir = `C:\Program Files\WinRei`
	for _, lang := range locale.Tags() {
		for _, activity := range []setup.Activity{setup.ActivityIdle, setup.ActivityBusy, setup.ActivityUnknown} {
			for _, choice := range []int{-1, 1, 0} {
				asked := false
				ok := approveRemoval(dir, "", activity, lang, func(icon uint32, title, body string, buttons ...string) int {
					if asked || icon != iconWarning || !strings.Contains(title, "WinRei Host") || !strings.Contains(body, dir) || !strings.Contains(body, "Mac") || !strings.Contains(body, "WinReiHost") || strings.Contains(body, "%!") ||
						!slices.Equal(buttons, []string{pick(lang, "Remove", "제거"), pick(lang, "Cancel", "취소")}) {
						t.Fatal("removal consent", lang)
					}
					if strings.Contains(body, working[lang][2]) != (activity == setup.ActivityUnknown) {
						t.Fatal("wrong activity warning", lang, body)
					}
					asked = true
					return choice
				})
				if asked != (activity != setup.ActivityBusy) || ok != (asked && choice == 0) {
					t.Fatal(lang, activity, choice)
				}
			}
		}
		const keep = `C:\Program Files\WinReiHost-fixture.bak`
		if approveRemoval(dir, keep, setup.ActivityIdle, lang, func(_ uint32, _ string, body string, _ ...string) int {
			if !strings.Contains(body, keep) || strings.Contains(body, "%!") {
				t.Fatal("missing backup warning", lang)
			}
			return 1
		}) {
			t.Fatal("accepted decline")
		}
		for _, e := range []error{errors.Join(setup.ErrApps, service.At(service.StepRecords, windows.ERROR_ACCESS_DENIED)), service.At(service.StepBusy, setup.ErrChanged), setup.ErrLeftover} {
			err := fromExit(uint32(exitCode(classify(e))))
			f, failed := errors.AsType[*failure](err)
			if !failed {
				t.Fatal(err)
			}
			command := removeCommand
			if errors.Is(e, setup.ErrApps) {
				command = updateCommand
				if f.state != unlisted {
					t.Fatal("missing registration failure", f)
				}
			}
			title, body := f.text(command, lang)
			if title == "" || body == "" || strings.Contains(body, "%!") {
				t.Fatal("missing advice", lang)
			}
		}
	}
}
