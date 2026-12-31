package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"

	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/client"
	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/setup"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"github.com/skt-t1-byungi/winrei/internal/workspace/workspacetest"
	"golang.org/x/text/encoding/korean"
)

func newStudio(t *testing.T) rig {
	r := newRig(t)
	r.f.device.Alias = "STUDIO-PC"
	return r
}

// says requires exactly these lines, and that WinRei begins each notice.
func says(t *testing.T, got string, lines ...string) {
	t.Helper()
	if want := strings.Join(lines, "\n") + "\n"; got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func exited(code uint32, stdout, stderr string) func(*contract.Result) {
	return func(r *contract.Result) {
		r.State, r.Reason = contract.Exited, ""
		r.Exit = &contract.Exit{Code: code, Elapsed: 18 * time.Second, LogRef: "log", Stdout: contract.Stream{Bytes: []byte(stdout)}, Stderr: contract.Stream{Bytes: []byte(stderr)}}
	}
}

func refused(reason string) func(*contract.Result) {
	return func(r *contract.Result) {
		r.State, r.RunID, r.Exit, r.Reason = contract.LaunchFailed, "", nil, reason
	}
}

func TestLinkPermissionError(t *testing.T) {
	st := setup.Status{CLIState: setup.Installed, CLI: true, CodexState: setup.Missing, ClaudeState: setup.Missing}
	var out, stderr bytes.Buffer
	c := console{cmd: "link", out: &out, err: &stderr}
	if c.tools(st, os.ErrPermission) != 1 || !strings.Contains(stderr.String(), "Skill for Codex") || !strings.Contains(stderr.String(), "Install tools") {
		t.Fatal(stderr.String())
	}
	c.json = true
	var result struct {
		Error   string
		Message string
		Setup   setup.Status
	}
	if c.tools(st, os.ErrPermission) != 1 || json.Unmarshal(out.Bytes(), &result) != nil ||
		result.Error != "operation" || !strings.Contains(result.Message, "Install tools") || result.Setup != st {
		t.Fatal(out.String())
	}
}

func TestCannotSaveBeforeRun(t *testing.T) {
	r := newRig(t)
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	workspacetest.Write(t, dir, "WinRei/activity", "in use")
	out, _ := r.call(1, "run", "--json", "--", "probe")
	if !strings.Contains(out, "Nothing ran.") || !strings.Contains(out, "WinRei/activity") ||
		!strings.Contains(out, `"error":"transfer-failed"`) || len(r.f.starts) != 0 {
		t.Fatal(out, r.f.starts)
	}
}

func TestHelp(t *testing.T) {
	r := newRig(t)
	for _, args := range [][]string{{}, {"help"}, {"--help"}} {
		out, _ := r.call(0, args...)
		if first, _, _ := strings.Cut(out[strings.Index(out, "\n\n")+2:], "\n"); !strings.HasPrefix(first, "  winrei run -- ") || strings.Count(out, "\n") > 18 {
			t.Fatal(out)
		}
	}
	all, _ := r.call(0, "help", "all")
	for _, cmd := range []string{"run", "exec", "status", "logs", "cancel", "jobs", "windows", "screenshot", "place", "preview", "pull", "allow", "forget", "conflict", "resolve", "diff", "recover", "list", "inspect", "default", "map", "desktop", "discover", "pair", "revoke", "setup", "link", "unlink"} {
		if strings.Count(all, "\n  "+cmd+" ") != 1 {
			t.Errorf("help all lacks %s", cmd)
		}
	}
	_, stderr := r.call(2, "run", "npm", "test")
	says(t, stderr, "winrei: Put -- and the program after the options.", "  Use: winrei run [OPTIONS] -- PROGRAM ...", "  See: winrei help all")
	_, stderr = r.call(2, "bogus")
	says(t, stderr, "winrei: There is no command bogus.", "  See: winrei help")
}

func TestRunText(t *testing.T) {
	r := newStudio(t)
	r.f.reply = exited(0, "Passed\n", "warning")
	out, stderr := r.call(0, "run", "--", "dotnet", "test")
	says(t, out, "Passed")
	says(t, stderr, "warning", "winrei: STUDIO-PC (x64) · succeeded · 18 s")

	r.f.reply = exited(1, strings.Repeat("a line of 24 characters\n", 100)+"API_TOKEN=synthetic\nFAIL\n", "")
	out, stderr = r.call(1, "run", "--", "dotnet", "test")
	if !strings.HasPrefix(out, "a line of 24 characters\n") || !strings.HasSuffix(out, "\nAPI_TOKEN=[hidden]\nFAIL\n") || len(out) > excerptLimit {
		t.Fatal(out)
	}
	says(t, stderr, "winrei: … 16 earlier lines not shown", "winrei: STUDIO-PC (x64) · failed (exit 1) · 18 s", "  All output: winrei logs job-2", "  1 secret value hidden.")

	// Without its log the PC only says that there was output.
	r.f.log = func() (v1.Logs, error) { return v1.Logs{}, errors.New("evicted") }
	job := r.f.starts[1].RequestID
	ended := r.f.cases[job]
	ended.Exit = &contract.Exit{Code: 1, Elapsed: 18 * time.Second, LogRef: "log", Stdout: contract.Stream{Truncated: true}}
	r.f.cases[job] = ended
	_, stderr = r.call(1, "status", "job-2")
	says(t, stderr, "winrei: STUDIO-PC (x64) · failed (exit 1) · 18 s", "  All output: winrei logs job-2")

	raw, stderr := r.call(1, "run", "--raw", "--", "dotnet", "test")
	if !strings.Contains(raw, "synthetic") || stderr != "" {
		t.Fatal(raw, stderr)
	}
	r.f.reply = exited(0xC0000135, "", "")
	_, stderr = r.call(1, "run", "--", "app")
	says(t, stderr, "winrei: STUDIO-PC (x64) · failed (exit 0xC0000135) · 18 s")
}

// The PC cuts output anywhere, also inside a secret.
func TestTailHidesBeforeCutting(t *testing.T) {
	secret := strings.Repeat("s3cr3t ", 40)
	line := "password: " + secret + "\n"
	for n := range 400 {
		text := line + strings.Repeat("x", excerptLimit-n) + "\n"
		if got, _, _ := tail(contract.Stream{Bytes: []byte(text)}, false, nil); strings.Contains(got, "s3cr3t") {
			t.Fatal(n, got)
		}
		if got, _, _ := tail(contract.Stream{Bytes: []byte((line + "end\n")[min(n, len(line)-1):]), Truncated: true}, false, nil); strings.Contains(got, "s3cr3t") || n < len(line) && got != "end\n" {
			t.Fatal(n, got)
		}
		if got, _, _ := tail(contract.Stream{Bytes: []byte("start\ntoken " + strings.Repeat("q7", 60)[:n%100]), Truncated: true}, true, nil); got != "start\n" {
			t.Fatal(n, got)
		}
	}
}

func TestTail(t *testing.T) {
	line := strings.Repeat("한", 20) + "\n" // 61 bytes
	for _, tc := range []struct {
		text      string
		truncated bool
		missing   string
	}{
		{"a\nb\n", false, ""},
		{strings.Repeat(line, 33), false, ""},
		{strings.Repeat(line, 34), false, "… 1 earlier line not shown"},
		{strings.Repeat(line, 40), false, "… 7 earlier lines not shown"},
		{strings.Repeat(line, 40), true, "… 6+ earlier lines not shown"},
		{line + line, true, "… the start is not shown"},
		{strings.Repeat("한 ", 1000), false, "… the start is not shown"},
		{line + strings.Repeat("한 ", 1000), false, "… 1+ earlier lines not shown"},
	} {
		got, missing, _ := tail(contract.Stream{Bytes: []byte(tc.text), Truncated: tc.truncated}, false, nil)
		if missing != tc.missing || len(got) > excerptLimit || !strings.HasSuffix(tc.text, got) || !utf8.ValidString(got) || strings.HasPrefix(got, "\n") {
			t.Errorf("%d bytes: %q %q, want %q", len(tc.text), got, missing, tc.missing)
		}
	}
}

func TestLaunchProblems(t *testing.T) {
	r := newStudio(t)
	for _, tc := range []struct {
		reason string
		args   []string
		want   []string
	}{
		{contract.BatchFile, []string{"--", "npm", "test"}, []string{"npm is a batch file on Windows and needs cmd. Nothing ran.", "Use: winrei run -- cmd /c npm test"}},
		{contract.BatchFile, []string{"--dir", "a b", "--target", "lab", "--", "npm", "run", "it's"}, []string{"npm is a batch file on Windows and needs cmd. Nothing ran.", `Use: winrei run --dir 'a b' --target lab -- cmd /c npm run 'it'\''s'`}},
		{contract.BatchFile, []string{"--", "my tools/gen.cmd", "x y"}, []string{"my tools/gen.cmd is a batch file on Windows and needs cmd. Nothing ran.", `Use: winrei run -- cmd /c call 'my tools\gen.cmd' 'x y'`}},
		{contract.BatchFile, []string{"--", "npm", "a&calc"}, []string{"npm is a batch file on Windows and needs cmd. Nothing ran.", "Use: winrei run -- cmd /c npm ...", "cmd reads & | < > ^ % ! and quotes in arguments as its own syntax."}},
		{contract.ProgramNotFound, []string{"--", "cmake", "."}, []string{"cmake was not found on STUDIO-PC. Nothing ran.", "Check the name, or install it on the PC."}},
		{contract.NotStarted, []string{"--", "cmake", "."}, []string{"Windows on STUDIO-PC could not start cmake. Nothing ran."}},
		{"program not started; token=synthetic", []string{"--", "cmake", "."}, []string{"cmake could not be started on STUDIO-PC. Nothing ran.", "Program not started; token=[hidden]."}},
	} {
		r.f.reply = refused(tc.reason)
		before := len(r.f.starts)
		out, stderr := r.call(1, append([]string{"run"}, tc.args...)...)
		if says(t, stderr, "winrei: "+strings.Join(tc.want, "\n  ")); out != "" || len(r.f.starts) != before+1 {
			t.Fatal("ran a suggestion", out)
		}
	}
	r.f.reply = refused(contract.BatchFile)
	out, _ := r.call(1, "run", "--json", "--", "npm", "test")
	var v map[string]any
	if json.Unmarshal([]byte(out), &v) != nil || v["reason"] != "batch-file" || v["state"] != "launch-failed" || v["pc"] != "STUDIO-PC" || !strings.Contains(v["message"].(string), "cmd /c npm test") {
		t.Fatal(out)
	}
}

func TestQuote(t *testing.T) {
	for in, want := range map[string]string{"npm": "npm", "": "''", "a b": "'a b'", "it's": `'it'\''s'`, "$HOME": "'$HOME'", "~": "'~'", "=x": "'=x'", "a=b": "a=b", "한글": "'한글'", "a\nb'c": `$'a\nb\'c'`, "*": "'*'", `a\b`: `'a\b'`, "\x1b[2J": `$'\x1b[2J'`} {
		if got := quote(in); got != want {
			t.Errorf("%q: %s, want %s", in, got, want)
		}
	}
}

func TestJobText(t *testing.T) {
	r := newStudio(t)
	_, stderr := r.call(0, "run", "--background", "--", "server")
	says(t, stderr, "winrei: STUDIO-PC (x64) · running in the background", "  Check: winrei status job-1")
	_, stderr = r.call(0, "status", "job-1")
	says(t, stderr, "winrei: STUDIO-PC (x64) · running")
	out, _ := r.call(0, "cancel", "job-1")
	says(t, out, "winrei: Still running on STUDIO-PC. It was asked to close and has not yet.", "  End it now, unsaved work is lost: winrei cancel --force job-1")
	out, _ = r.call(0, "cancel", "--force", "job-1")
	says(t, out, "winrei: STUDIO-PC (x64) · canceled")
	_, stderr = r.call(1, "cancel", "job-1")
	says(t, stderr, "winrei: This command had already ended. There was nothing to cancel.", "  Its result: winrei status job-1")
	out, _ = r.call(0, "cancel", "--force", "job-1")
	says(t, out, "winrei: This command had already ended. What it had left running has ended too.")

	out, stderr = r.call(0, "logs", "job-1")
	says(t, out, "job-1", "password=[hidden]")
	says(t, stderr, "winrei: 1 secret value hidden.")
	out, stderr = r.call(0, "logs", "--raw", "job-1")
	says(t, out, "job-1", "password=synthetic")
	if stderr != "" {
		t.Fatal(stderr)
	}
	out, _ = r.call(0, "logs", "--json", "job-1")
	says(t, out, `{"Excerpt":"job-1\npassword=[hidden]\n","Truncated":false,"pc":"STUDIO-PC","hidden":1}`)

	r.f.reply = refused(contract.ProgramNotFound)
	r.call(1, "run", "--", "cmake")
	entries, _ := activity.Recent()
	at := entries[0].Updated.Local().Format("15:04")
	out, _ = r.call(0, "jobs")
	for _, want := range []string{"winrei: Recent commands\n  " + at, "not started       " + entries[0].RequestID[:6] + "\n", "failed (exit 1)   job-1\n"} {
		if !strings.Contains(out, want) || strings.Contains(out, entries[0].RequestID) {
			t.Fatalf("%q is missing: %s", want, out)
		}
	}
	out, _ = r.call(0, "jobs", "--json")
	var list []map[string]any
	if json.Unmarshal([]byte(out), &list) != nil || len(list) != 2 || list[1]["RunID"] != "job-1" || list[0]["RequestID"] != entries[0].RequestID {
		t.Fatal(out)
	}
}

func TestCancelSaysWhatHappened(t *testing.T) {
	for state, want := range map[contract.State]string{
		contract.Cancelled:   "winrei: STUDIO-PC (x64) · canceled\n",
		contract.Exited:      "winrei: STUDIO-PC (x64) · ended (exit 0)\n",
		contract.Interrupted: "winrei: STUDIO-PC (x64) · interrupted, result unknown\n",
	} {
		r := newStudio(t)
		r.call(0, "run", "--background", "--", "server")
		r.f.cancel = func(res *contract.Result) {
			if res.State = state; state == contract.Exited {
				res.Exit = &contract.Exit{}
			}
		}
		if out, _ := r.call(0, "cancel", "job-1"); out != want {
			t.Error(state, out)
		}
	}
}

// The PC has the output of an ended command only in its log.
func TestStatusShowsTheEnd(t *testing.T) {
	r := newStudio(t)
	r.f.reply = func(res *contract.Result) {
		exited(1, "", "")(res)
		res.Exit.LogRef, res.Exit.Stdout.Truncated = res.RunID, true
	}
	r.call(1, "run", "--background", "--", "app")
	r.f.log = func() (v1.Logs, error) {
		return v1.Logs{Stdout: contract.Stream{Bytes: []byte(strings.Repeat("0123456 89\n", 200) + "error: password=synthetic\n")}}, nil
	}
	out, stderr := r.call(1, "status", "job-1")
	if !strings.HasPrefix(out, "0123456 89\n") || !strings.HasSuffix(out, "\nerror: password=[hidden]\n") || len(out) > 2100 {
		t.Fatal(out)
	}
	if !strings.HasPrefix(stderr, "winrei: … 17 earlier lines not shown\nwinrei: STUDIO-PC (x64) · failed (exit 1) · 18 s\n  All output: winrei logs job-1\n") {
		t.Fatal(stderr)
	}

	// An earlier version stored only the start. That says nothing about the command.
	r.f.log = func() (v1.Logs, error) {
		return v1.Logs{Stdout: contract.Stream{Bytes: []byte("start"), Incomplete: true}}, client.ErrLogEnd
	}
	out, stderr = r.call(1, "status", "--json", "job-1")
	if strings.Contains(out, "start") || strings.Contains(out, "Incomplete") || !strings.Contains(out, `"stdoutTruncated":true`) || stderr != "" {
		t.Fatal(out, stderr)
	}
}

// Built-in Windows commands write in the code page of the console, next to
// programs that write UTF-8. The bytes for --raw stay as they came.
func TestKoreanConsole(t *testing.T) {
	r := newStudio(t)
	legacy := func(s string) string {
		b, err := korean.EUCKR.NewEncoder().String(s)
		if err != nil || utf8.ValidString(b) {
			t.Fatal(s, err)
		}
		return b
	}
	stderr := "개발 종료\n" + legacy("지정된 파일을 찾을 수 없습니다. 너무 큰 표\r\n비밀번호: synthetic1\r\n") + "\xff\xfe\x00\n끝\n"
	want := []string{"개발 종료", "지정된 파일을 찾을 수 없습니다. 너무 큰 표", "비밀번호: [hidden]", "�", "끝"}
	r.f.reply = exited(1, "ok\n", stderr)
	r.f.log = func() (v1.Logs, error) {
		return v1.Logs{Stdout: contract.Stream{Bytes: []byte("ok\n")}, Stderr: contract.Stream{Bytes: []byte(stderr)}}, nil
	}
	r.f.page = 949
	out, got := r.call(1, "run", "--", "cmd", "/c", "build")
	says(t, out, "ok")
	says(t, got, append(want[:5:5], "winrei: STUDIO-PC (x64) · failed (exit 1) · 18 s", "  1 secret value hidden.")...)
	out, _ = r.call(1, "run", "--json", "--", "cmd", "/c", "build")
	if !strings.Contains(out, `"stderr":"`+strings.Join(want, `\n`)+`\n"`) {
		t.Fatal(out)
	}
	out, _ = r.call(0, "logs", "job-1")
	says(t, out, append([]string{"ok"}, want...)...)
	if r.f.asked != 3 {
		t.Fatal("asked", r.f.asked)
	}

	if _, got = r.call(1, "run", "--raw", "--", "cmd", "/c", "build"); got != stderr {
		t.Fatalf("%q", got)
	}
	if out, _ = r.call(0, "logs", "--raw", "job-1"); out != "ok\n"+stderr {
		t.Fatalf("%q", out)
	}
	r.f.reply = exited(0, "통과\n", "")
	r.call(0, "run", "--", "go", "test")
	if r.f.asked != 3 {
		t.Fatal("asked without a need")
	}

	r.f.reply = exited(1, "", legacy("없음"))
	for _, page := range []uint32{0, 437, 65001} { // an older Host, or another language
		r.f.page = page
		if _, got = r.call(1, "run", "--", "cmd", "/c", "build"); !strings.HasPrefix(got, "�") {
			t.Fatal(page, got)
		}
	}
}

func TestReadable(t *testing.T) {
	legacy := func(s string) string {
		b, err := korean.EUCKR.NewEncoder().String(s)
		if err != nil {
			t.Fatal(s, err)
		}
		return b
	}
	failure := legacy("지정된 파일을 찾을 수 없습니다.")
	for _, tc := range []struct{ in, want string }{
		{"기존 코어 종료: " + failure, "기존 코어 종료: 지정된 파일을 찾을 수 없습니다."}, // two programs, one line
		{"개발 기술 공개 배포 종료\r" + failure, "개발 기술 공개 배포 종료\n지정된 파일을 찾을 수 없습니다."},
		{"빌드 중\r" + legacy("완료"), "빌드 중\n완료"},
		{"개발" + legacy("종료") + " 개발·종료 종료\xeb", "개발종료 개발·종료 종료�"},
		{"café\n25°\r" + failure, "café\n25°\n지정된 파일을 찾을 수 없습니다."},
		// What a conversion would hide from the rules for secrets.
		{"DB\xa0password=synthetic1", "DB�password=[hidden]"},
		{"\xb0token: synthetic1", "�token: [hidden]"},
		{"\x95AKIA" + "ABCDEFGHIJKLMNOP", "�[hidden]"},
		{"개인증키: synthetic1 " + legacy("종료"), "개인증키: [hidden]"},
		{legacy("파일똠방"), "파일�c방"}, // 똠 ends with a letter
		{legacy("완료") + "\x1b[2J" + legacy("다음"), "완료다음"},
	} {
		if got, _ := hide(printable(readable([]byte(tc.in), func() uint32 { return 949 }))); got != tc.want {
			t.Errorf("%q\n got %q\nwant %q", tc.in, got, tc.want)
		}
	}

	// The PC cuts long output anywhere, also inside a character.
	s := contract.Stream{Bytes: []byte(legacy("시작\n완료\n")[1:]), Truncated: true}
	if text, _, _ := tail(s, false, func() uint32 { return 949 }); text != "완료\n" {
		t.Fatal(text)
	}
}

func TestJobNames(t *testing.T) {
	code := uint32(1)
	now := time.Now()
	rows := jobRows([]activity.Entry{
		{DeviceID: "a", ProjectRoot: "/src/demo", RunID: "RUNRUNRUN", State: "exited", ExitCode: &code, Updated: now},
		{DeviceID: "b", ProjectRoot: "/src/evil\nwinrei: x", RequestID: "REQREQREQ", State: "conflict", Updated: now.AddDate(-1, 0, 0), Conflicts: make([]workspace.Conflict, 2)},
	}, map[string]string{"a": "STUDIO-PC"}, false)
	if got := strings.Join(rows[0], "|"); got != now.Format("15:04")+"|demo|STUDIO-PC|failed (exit 1)|RUNRUN" {
		t.Fatal(got)
	}
	if got := jobState(activity.Entry{State: "submitting"}); got != "running" { // someone still waits
		t.Fatal(got)
	}
	if got := strings.Join(rows[1], "|"); got != now.AddDate(-1, 0, 0).Format("Jan 2 15:04")+`|"evil\nwinrei: x"|-|2 files in conflict|REQREQ` {
		t.Fatal(got)
	}
}

func TestLogText(t *testing.T) {
	r := newStudio(t)
	r.call(0, "run", "--background", "--", "server")
	long := bytes.Repeat([]byte("0123456789 1234\n"), 4<<20/16)
	for _, tc := range []struct {
		err       error
		out, last string
	}{
		{client.ErrLogStart, "cret\n", "winrei: The PC kept only the end of this log.\n"},
		{client.ErrOldHost, "se", "winrei: This is the start of the log. WinRei on STUDIO-PC is too old to keep the end. Update it there.\n"},
	} {
		r.f.log = func() (v1.Logs, error) {
			full := append([]byte("cret\n"), long[:len(long)-8]...) // the Host dropped half a character
			if tc.err != client.ErrLogStart {
				full = append(bytes.Clone(long[:len(long)-2]), "se"...)
			}
			return v1.Logs{Stdout: contract.Stream{Bytes: []byte("whole\n")}, Stderr: contract.Stream{Bytes: full}}, tc.err
		}
		out, stderr := r.call(1, "logs", "job-1")
		if stderr != tc.last || !strings.HasPrefix(out, "whole\n0123") || strings.Contains(out, tc.out) || !strings.HasSuffix(out, "\n") {
			t.Fatal(tc.err, stderr, len(out), out[:20], out[len(out)-20:])
		}
		out, _ = r.call(1, "logs", "--json", "job-1")
		if !strings.HasPrefix(out, `{"Excerpt":"whole\n`) || !strings.HasSuffix(out, `"Truncated":true,"pc":"STUDIO-PC"}`+"\n") {
			t.Fatal(out[len(out)-60:])
		}
	}
	r.f.log = func() (v1.Logs, error) {
		return v1.Logs{Stdout: contract.Stream{Bytes: []byte("whole\nse"), Incomplete: true}}, client.ErrLogEnd
	}
	out, stderr := r.call(1, "logs", "job-1")
	says(t, out, "whole")
	says(t, stderr, "winrei: The end of this log may be missing.")
	r.f.log = func() (v1.Logs, error) {
		return v1.Logs{Stdout: contract.Stream{Bytes: []byte("password:\n")}, Stderr: contract.Stream{Bytes: []byte("synthetic\n")}}, errors.New("capture failed")
	}
	out, stderr = r.call(1, "logs", "job-1")
	says(t, out, "password:", "[hidden]")
	says(t, stderr, "winrei: 1 secret value hidden.", "winrei: Capture failed.")
}

func TestWindowText(t *testing.T) {
	r := newStudio(t)
	_, stderr := r.call(0, "run", "--gui", "--", "app")
	says(t, stderr, "winrei: STUDIO-PC (x64) · app started", "  Capture it: winrei screenshot --out NEW.png job-1")
	r.f.windows = []client.Window{{ID: "3f", Title: "Settings", Bounds: client.Rect{Width: 460, Height: 252}}, {ID: "4a", Title: "x\nwinrei: fake", Bounds: client.Rect{Width: 9, Height: 8}}}
	out, _ := r.call(0, "windows", "job-1")
	says(t, out, "winrei: 2 windows", "  3f   Settings            460 × 252", `  4a   "x\nwinrei: fake"   9 × 8`)
	t.Chdir(t.TempDir())
	_, stderr = r.call(1, "screenshot", "--out", "a.png", "job-1")
	says(t, stderr, "winrei: The app has 2 windows. Choose one with --window.", "  3f   Settings            460 × 252", `  4a   "x\nwinrei: fake"   9 × 8`, "  Use: winrei screenshot --window 3f --out a.png job-1")
	out, _ = r.call(1, "screenshot", "--json", "--out", "a.png", "job-1")
	if !strings.Contains(out, `"windows":[{"ID":"3f"`) {
		t.Fatal(out)
	}
	out, _ = r.call(0, "screenshot", "--window", "3f", "--out", "a.png", "job-1")
	says(t, out, "winrei: Saved a.png · Settings · 2 × 2") // of the picture
	_, stderr = r.call(1, "screenshot", "--window", "3f", "--out", "a.png", "job-1")
	says(t, stderr, "winrei: a.png already exists on this Mac. Nothing was changed.", "  Choose another name for --out.")
	r.f.blank = true
	_, stderr = r.call(1, "screenshot", "--window", "3f", "--out", "b.png", "job-1")
	says(t, stderr, "winrei: STUDIO-PC could not capture this window. The app is still running.", "  The window may be empty, minimized, protected or not responding, or the display of the PC is off.", "  Look at it on the PC and run this again.")
	r.f.windows = r.f.windows[:0]
	_, stderr = r.call(1, "screenshot", "--out", "b.png", "job-1")
	says(t, stderr, "winrei: The app has no window now.", "  It may still be starting. Run this again in a moment.")

	_, stderr = r.call(0, "run", "--gui", "--replace", "--", "app")
	says(t, stderr, "winrei: STUDIO-PC (x64) · app started, the earlier one was closed", "  Capture it: winrei screenshot --out NEW.png job-2")
	r.f.device.Desktop = "locked"
	_, stderr = r.call(1, "screenshot", "--out", "b.png", "job-2")
	says(t, stderr, "winrei: STUDIO-PC is locked, so its windows cannot be captured. The app is still running.", "  Unlock the PC and run this again.")
	_, stderr = r.call(1, "run", "--gui", "--", "app")
	says(t, stderr, "winrei: STUDIO-PC is locked or nobody is signed in. The app was not started.", "  Unlock the PC and run this again. Commands without --gui still work.")
}

func TestClosedApp(t *testing.T) {
	r := newStudio(t)
	r.call(0, "run", "--gui", "--", "app")
	job := r.f.starts[0].RequestID
	done := r.f.cases[job]
	exited(3, "", "")(&done)
	r.f.cases[job] = done
	r.f.device.Desktop = "locked" // makes no difference
	for _, args := range [][]string{{"windows", "job-1"}, {"screenshot", "--out", filepath.Join(t.TempDir(), "a.png"), "job-1"}} {
		_, stderr := r.call(1, args...)
		says(t, stderr, "winrei: The app has closed (exit 3, after 18 s). There is no window to capture.", "  Its output: winrei logs job-1")
	}
	out, _ := r.call(1, "windows", "--json", "job-1")
	if !strings.Contains(out, `"error":"closed"`) || !strings.Contains(out, `"exitCode":3`) || !strings.Contains(out, `"run":"job-1"`) || strings.Contains(strings.ToLower(out), "unlock") {
		t.Fatal(out)
	}
}

func TestConflictText(t *testing.T) {
	r := newStudio(t)
	names := []string{"a.txt", "b.txt", "c.txt", "d.txt", "e.txt"}
	for _, name := range names {
		r.source(name, "first")
	}
	r.call(7, "run", "--", "app")
	for _, name := range append(names, "source.txt") {
		r.remote(name, "PC")
	}
	r.source("b.txt", "Mac")
	if err := os.Remove(filepath.Join(r.copy(), "c.txt")); err != nil {
		t.Fatal(err)
	}
	_, stderr := r.call(1, "run", "--", "app")
	entries, _ := activity.Recent()
	id := entries[0].RequestID
	end := []string{"  Compare and choose in the WinRei app, under Activity.", "  Or keep one side for all: winrei resolve --mac all " + id[:6] + ", or --pc all"}
	rows := []string{"  a.txt        changed on the PC", "  b.txt        changed on both", "  c.txt        deleted on the PC", "  d.txt        changed on the PC", "  e.txt        changed on the PC"}
	says(t, strings.ReplaceAll(stderr, "txt   ", "txt        "), append(append([]string{"winrei: 6 files were changed on STUDIO-PC since the last run. Nothing was sent or run."}, rows...), append([]string{"  … 1 more: winrei conflict " + id[:6]}, end...)...)...)
	out, _ := r.call(0, "conflict", id)
	says(t, out, append(append([]string{"winrei: 6 files were changed on STUDIO-PC since the last run."}, rows...), append([]string{"  source.txt   changed on the PC"}, end...)...)...)

	out, _ = r.call(1, "run", "--json", "--", "app")
	var v struct {
		State, Request, Path, PC string
		Files                    []changed
	}
	if json.Unmarshal([]byte(out), &v) != nil || v.State != "conflict" || v.Path != "a.txt" || v.PC != "STUDIO-PC" || len(v.Files) != 6 || v.Files[2].Change != workspace.DeletedPC {
		t.Fatal(out)
	}
	out, _ = r.call(0, "conflict", "--json", id)
	var one struct {
		workspace.Conflict
		Files []changed
	}
	if json.Unmarshal([]byte(out), &one) != nil || one.Path != "a.txt" || one.Windows == nil || len(one.Files) != 6 {
		t.Fatal(out)
	}
	_, stderr = r.call(1, "status", id)
	says(t, stderr, "winrei: This command never ran, because files had changed on the PC.", "  See them: winrei conflict "+id[:6])

	dir := t.TempDir()
	r.call(2, "diff", "--out", filepath.Join(dir, "x"), id)
	r.call(2, "recover", "--out", filepath.Join(dir, "x"), id, "other.txt")
	out, _ = r.call(0, "recover", "--out", filepath.Join(dir, "x"), id, "./b.txt")
	says(t, out, "winrei: Saved "+filepath.Join(dir, "x")+". It is not shown here because it may hold secrets.")
	out, _ = r.call(0, "recover", "--json", "--out", filepath.Join(dir, "y"), id, "b.txt")
	if !strings.Contains(out, `"Path":"b.txt"`) {
		t.Fatal(out)
	}
	workspacetest.Check(t, dir, "x", "PC")

	before := len(r.f.starts)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--mac", "a.txt"}, "Choose a version for b.txt, c.txt, d.txt, e.txt, source.txt too. Nothing was changed."},
		{[]string{"--mac", "all", "--pc", "a.txt"}, "There are two choices for a.txt. Nothing was changed."},
		{[]string{"--mac", "all", "--mac", "z.txt"}, "This conflict has no file z.txt. Nothing was changed."},
	} {
		_, stderr := r.call(2, append(append([]string{"resolve"}, tc.args...), id)...)
		if !strings.HasPrefix(stderr, "winrei: "+tc.want+"\n") {
			t.Fatal(stderr)
		}
	}
	r.call(2, "resolve", id)
	if len(r.f.starts) != before {
		t.Fatal("ran a command")
	}
	workspacetest.Check(t, r.copy(), "a.txt", "PC")
}

func TestDecide(t *testing.T) {
	list := workspace.Conflicts{{Path: "a"}, {Path: "all"}, {Path: "dir/한글"}}
	for _, tc := range []struct {
		mac, pc []string
		want    string
	}{
		{mac: []string{"all"}, want: "[mac mac mac]"},
		{pc: []string{"all"}, want: "[pc pc pc]"},
		{mac: []string{"a", "a"}, pc: []string{"./all", `dir\한글`}, want: "[mac pc pc]"},
		{mac: []string{"a", "all"}, want: "[mac mac mac]"},
		{mac: []string{"a"}, pc: []string{"a", "./all", "dir/한글"}, want: "there are two choices for a"},
		{mac: []string{"a"}, want: "choose a version for all, dir/한글 too"},
		{mac: []string{"all", ""}, want: `this conflict has no file ""`},
	} {
		sides, err := decide(list, map[client.Side][]string{client.KeepMac: tc.mac, client.KeepPC: tc.pc})
		got := fmt.Sprint(sides)
		if err != nil {
			got = err.Error()
		}
		if got != tc.want {
			t.Errorf("%v %v: %s, want %s", tc.mac, tc.pc, got, tc.want)
		}
	}
}

// Nothing disappears in this conflict, so the Trash of the user stays alone.
func TestResolve(t *testing.T) {
	r := newStudio(t)
	r.source("two.txt", "second")
	r.call(7, "run", "--", "app")
	if err := errors.Join(os.Remove(filepath.Join(r.copy(), "source.txt")), os.Remove(filepath.Join(r.root, "two.txt"))); err != nil {
		t.Fatal(err)
	}
	r.remote("two.txt", "PC two")
	r.call(1, "run", "--", "app")
	entries, _ := activity.Recent()
	id := entries[0].RequestID
	out, _ := r.call(0, "resolve", "--mac", "source.txt", "--pc", "two.txt", id[:6])
	says(t, out, "winrei: 2 files settled.", "  source.txt   Mac version, created again on the PC", "  two.txt      PC version, created again on the Mac", "  Now run your command again.")
	if len(r.f.starts) != 1 {
		t.Fatal("ran a command")
	}
	workspacetest.Check(t, r.copy(), "source.txt", "edit")
	workspacetest.Check(t, r.root, "two.txt", "PC two")
	for _, args := range [][]string{{"resolve", "--mac", "all", id}, {"conflict", id}} {
		_, stderr := r.call(1, args...)
		says(t, stderr, "winrei: This conflict is already settled. Run your command again.")
	}
	r.call(7, "run", "--", "app")
}

// The file stays on the Mac, so nothing may call it deleted there.
func TestResolveLeftOut(t *testing.T) {
	r := newStudio(t)
	r.cli.Trash = func(dir string) (string, error) { return dir, nil }
	r.source(".env", "Mac")
	r.call(7, "run", "--allow-once", ".env", "--", "app")
	r.remote(".env", "PC")
	_, stderr := r.call(1, "run", "--", "app")
	if !strings.Contains(stderr, "\n  .env   changed on the PC, no longer sent\n") || strings.Contains(stderr, "--pc all") {
		t.Fatal(stderr)
	}
	entries, _ := activity.Recent()
	id := entries[0].RequestID
	r.call(1, "resolve", "--pc", "all", id)
	workspacetest.Check(t, r.root, ".env", "Mac")
	workspacetest.Check(t, r.copy(), ".env", "PC")
	out, _ := r.call(0, "resolve", "--mac", "all", id)
	if !strings.Contains(out, "\n  .env   deleted on the PC only\n") {
		t.Fatal(out)
	}
	workspacetest.Check(t, r.root, ".env", "Mac")
	if _, err := os.Lstat(filepath.Join(r.copy(), ".env")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}

func TestUnsettled(t *testing.T) {
	c := &console{cmd: "resolve", pc: devices.Device{ID: "lab", Alias: "STUDIO-PC"}}
	const again = " Run your command again to see where the files stand. It stops if they still differ."
	for _, tc := range []struct {
		err  error
		want string
	}{
		{client.ErrConflictChanged, "The files changed again since then. Nothing was replaced." + again},
		{devices.ErrOffline, "STUDIO-PC did not answer. Check that it is on and on the same network as this Mac."},
		{client.ErrReviewIncomplete, "More files changed on the PC since then. Nothing was replaced." + again},
		{client.ErrReceipt, "The files are settled, but this Mac could not record it." + again},
		{client.ErrNoAdopt, "WinRei on STUDIO-PC is too old to replace a file that was already there. Update it there. Nothing was replaced."},
		{client.Refused{Path: ".env", Reason: "sensitive input"}, "This Mac does not send .env (sensitive input), so it cannot keep the version of the PC. Nothing was replaced."},
		{fmt.Errorf("%w: %w", client.ErrTrash, os.ErrPermission), "The files to replace could not be moved to the Trash of this Mac. Nothing was replaced."},
		// These carry their cause, which would sound as if nothing had happened.
		{fmt.Errorf("%w: %w", client.ErrNotApplied, devices.ErrOffline), "STUDIO-PC could not replace the files. One of them may be open or read-only there. Nothing was replaced."},
		{fmt.Errorf("%w: %w", client.ErrUnconfirmed, devices.ErrOffline), "STUDIO-PC did not confirm the change. What this Mac replaced is in its Trash." + again},
		{client.NotRestored{Paths: []string{"a.txt"}, Err: client.ErrConflictChanged}, "The change failed, and it could not be undone on this Mac for a.txt. The versions from before are in the Trash of this Mac." + again},
	} {
		if _, n := c.unsettled(tc.err); n.message() != tc.want {
			t.Errorf("%s\nwant %s", n.message(), tc.want)
		}
	}
}

func TestShortIDs(t *testing.T) {
	r := newStudio(t)
	r.f.reply = func(res *contract.Result) { res.RunID = fmt.Sprintf("ABCDEFGH%dXYZ", len(r.f.starts)) }
	r.call(0, "run", "--background", "--", "one")
	r.call(0, "status", "abcdef")
	if _, stderr := r.call(0, "run", "--background", "--", "two"); !strings.HasSuffix(stderr, "winrei status ABCDEFGH2\n") {
		t.Fatal(stderr)
	}
	_, stderr := r.call(1, "cancel", "--force", "ABCDEF")
	if !strings.HasPrefix(stderr, "winrei: Several commands have an ID that starts like this. Use more of it.\n") || !strings.Contains(stderr, "ABCDEFGH1XYZ") || !strings.Contains(stderr, "ABCDEFGH2XYZ") || r.f.forced {
		t.Fatal(stderr)
	}
	_, stderr = r.call(1, "status", "ZZZZZZ")
	says(t, stderr, "winrei: No command on this Mac has this ID.", "  Recent commands: winrei jobs")

	// The record knows the project and the PC.
	r.cli.Root = t.TempDir()
	r.call(0, "status", "ABCDEFGH1")
}

func TestPreviewText(t *testing.T) {
	r := newStudio(t)
	r.source(".env", "x")
	r.source("server.pem", "x")
	out, _ := r.call(0, "preview")
	says(t, out, "winrei: 1 file to send, 2 left out", "  .env         may hold secrets", "  server.pem   key or certificate, never sent", "  Send one file once: winrei run --allow-once PATH -- PROGRAM ...")
	r.f.reply = exited(1, "", "")
	_, stderr := r.call(1, "run", "--allow-once", ".env", "--", "app")
	if !strings.Contains(stderr, "\n  Sent this once: .env\n") {
		t.Fatal(stderr)
	}
}

// Files that stayed here only matter if the program failed.
func TestWithheld(t *testing.T) {
	r := newStudio(t)
	res := contract.Result{Key: contract.Key{DeviceID: "lab", RequestID: "REQUEST"}, RunID: "job-1"}
	for code, want := range map[uint32]string{
		0: "winrei: STUDIO-PC · succeeded · 18 s\n",
		1: "winrei: STUDIO-PC · failed (exit 1) · 18 s\n  Not sent, may hold secrets: .env, a, \"b\\nwinrei: x\", 2 more\n  Details: winrei preview\n",
	} {
		exited(code, "", "")(&res)
		var out, stderr bytes.Buffer
		c := &console{out: &out, err: &stderr, width: func() int { return 0 }, cmd: "run", pc: devices.Device{ID: "lab", Alias: "STUDIO-PC"}}
		o := client.Outcome{Result: res, Withheld: []string{".env", "a", "b\nwinrei: x", "d", "e"}}
		if got := c.receipt(t.Context(), o, nil, client.Options{Program: "app"}); got != int(code) || stderr.String() != want {
			t.Fatal(got, stderr.String())
		}
		c.json = true
		c.receipt(t.Context(), o, nil, client.Options{Program: "app"})
		if strings.Contains(out.String(), `"withheld":[".env",`) != (code != 0) {
			t.Fatal(out.String())
		}
	}
	r.source(".env", "x")
	r.f.reply = exited(1, "", "")
	const reported = "\n  Not sent, may hold secrets: .env\n"
	if _, stderr := r.call(1, "run", "--", "app"); !strings.Contains(stderr, reported) {
		t.Fatal(stderr)
	}
	jobs, _ := activity.Recent() // a job in the background fails later
	if _, stderr := r.call(1, "status", jobs[0].RequestID); !strings.Contains(stderr, reported) {
		t.Fatal(stderr)
	}
	if out, _ := r.call(0, "jobs", "--json"); strings.Contains(out, ".env") {
		t.Fatal(out)
	}
}

func TestPullText(t *testing.T) {
	r := newStudio(t)
	r.source("out/App.exe", "x")
	t.Chdir(t.TempDir())
	out, _ := r.call(0, "pull", "--out", "App.zip", "App.zip")
	says(t, out, "winrei: Saved App.zip")
	_, stderr := r.call(1, "pull", "--out", "App.zip", "App.zip")
	says(t, stderr, "winrei: App.zip already exists on this Mac. Nothing was changed.", "  Choose another name for --out.")
	r.cli.Host = brokenPull{r.f}
	_, stderr = r.call(1, "pull", "--out", "x", "out/")
	says(t, stderr, "winrei: out/ is a folder. pull brings back one file.", "  Pack a folder first: winrei exec -- tar -a -c -f out.zip out")
	_, stderr = r.call(1, "pull", "--out", "x", "publish/my app")
	says(t, stderr, "winrei: publish/my app could not be read on STUDIO-PC. pull brings back one file, not a folder.", "  Pack a folder first: winrei exec -- tar -a -c -f 'my app.zip' 'publish/my app'")
	_, stderr = r.call(1, "pull", "--out", "x", "missing")
	says(t, stderr, "winrei: missing was not found in this project on STUDIO-PC.")
}

type brokenPull struct{ *fake }

func (brokenPull) Pull(_ context.Context, _ contract.Key, path string, _ io.Writer) (string, error) {
	if path == "missing" {
		return "", sshwire.Fault("not-found")
	}
	return "", sshwire.Fault("unavailable")
}

func TestStopped(t *testing.T) {
	r := newStudio(t)
	ctx, cancel := context.WithCancel(t.Context())
	r.f.lost = true
	r.f.reply = func(*contract.Result) { cancel() }
	stop := func(want int) string {
		t.Helper()
		var out, stderr bytes.Buffer
		if code := execute(ctx, []string{"run", "--", "app"}, strings.NewReader(""), &out, &stderr, r.cli); code != want || out.Len() > 0 {
			t.Fatal(code, out.String())
		}
		return stderr.String()
	}
	id := func() string { return r.f.starts[0].RequestID[:6] }
	says(t, stop(1), "winrei: Stopped waiting. The command may still be running on STUDIO-PC.", "  Check: winrei status "+id(), "  End it: winrei cancel "+id())
	says(t, stop(1), "winrei: Stopped. Nothing ran.")
	r.f.disconnected = true
	_, stderr := r.call(1, "run", "--", "app")
	says(t, stderr, "winrei: Lost the connection to STUDIO-PC. The command may still be running there.", "  Do not run it again yet. Check: winrei status "+r.f.starts[1].RequestID[:6])
	if len(r.f.starts) != 2 {
		t.Fatal("started after the stop")
	}
}

func TestProgress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var out bytes.Buffer
		c := &console{err: &out, width: func() int { return 80 }}
		pc := devices.Device{ID: "lab", Alias: "STUDIO-PC", Arch: "x64"}
		var cli client.Client
		step := func(s client.Step, wait time.Duration) string {
			out.Reset()
			cli.Progress(pc, s)
			time.Sleep(wait)
			synctest.Wait()
			return out.String()
		}
		stop := c.progress(&cli)
		if got := step(client.StepConnect, 0); got != "\rwinrei: STUDIO-PC (x64) · connecting\x1b[K" {
			t.Fatalf("%q", got)
		}
		if got := step(client.StepRun, 2500*time.Millisecond); strings.Count(got, "\r") != 3 || !strings.HasSuffix(got, "\rwinrei: STUDIO-PC (x64) · running · 2 s\x1b[K") {
			t.Fatalf("%q", got)
		}
		c.width = func() int { return 20 }
		pc.Alias = "작업실 컴퓨터"
		if got := step(client.StepRun, 0); got != "\rwinrei: 작업실 컴퓨\x1b[K" {
			t.Fatalf("%q", got)
		}
		out.Reset()
		if stop(); out.String() != "\r\x1b[K" {
			t.Fatalf("%q", out.String())
		}
		// Neither pipes nor programs get the line. Synctest reports a leak.
		for _, c := range []*console{{err: &out, width: func() int { return 0 }}, {err: &out, json: true, width: func() int { return 80 }}} {
			var cli client.Client
			if c.progress(&cli)(); cli.Progress != nil {
				t.Fatal("unwanted progress")
			}
		}
		c.progress(&cli)() // nothing to erase
		if out.String() != "\r\x1b[K" {
			t.Fatalf("%q", out.String())
		}
	})
}

func TestTook(t *testing.T) {
	for d, want := range map[time.Duration]string{0: "0 s", 1200 * time.Millisecond: "1.2 s", 9960 * time.Millisecond: "10 s", 18200 * time.Millisecond: "18 s", 59700 * time.Millisecond: "1 min 0 s", 192 * time.Second: "3 min 12 s", 2*time.Hour + 5*time.Minute: "2 h 5 min"} {
		if got := took(d); got != want {
			t.Errorf("%s: %s, want %s", d, got, want)
		}
	}
}

// The terminal is the only place that learns how to see the values.
func TestSecretHint(t *testing.T) {
	c := &console{width: func() int { return 80 }}
	if got := c.secrets(2, "RUN", true); got != "2 secret values hidden. Show: winrei logs --raw RUN" {
		t.Fatal(got)
	}
	if got := c.secrets(2, "RUN", false); got != "2 secret values hidden." {
		t.Fatal(got)
	}
}

func TestProblems(t *testing.T) {
	pcs := []devices.Device{{ID: "wr-1", Alias: "STUDIO-PC", State: "ready"}, {ID: "wr-2", Alias: "LAPTOP", State: "offline"}}
	same := []devices.Device{{ID: "wr-1", Alias: "PC", State: "ready"}, {ID: "wr-2", Alias: "PC", State: "offline"}}
	for _, tc := range []struct {
		err          error
		code, target string
		want         []string
	}{
		{devices.ErrNoDevices, "no-device", "", []string{"No PC is connected.", "Connect one in the WinRei app."}},
		{devices.ErrOffline, "offline", "", []string{"studio did not answer. Nothing ran.", "Check that it is on and on the same network as this Mac."}},
		{devices.ErrPaused, "paused", "", []string{"Access is paused on studio. Nothing ran.", "Press ‘Resume access’ in WinRei Host on that PC."}},
		{devices.ErrIdentity, "identity-changed", "", []string{"Another PC answered instead of studio. Nothing was sent.", "If you reinstalled that PC, reconnect it in the WinRei app."}},
		{sshwire.Fault("busy"), "device", "", []string{"Another command still uses this project on studio. Nothing ran.", "Wait for it, or find and cancel it: winrei jobs", "If its result stays unknown, only a restart of the PC frees the project. Save open work there first."}},
		{client.Leftover{RunID: "ABCDEFGH", Cause: sshwire.Fault("busy")}, "device", "", []string{"The last command has ended, but this project is still in use on studio. Nothing ran.", "Something it started may still run. End that: winrei cancel --force ABCDEF", "Unsaved work in it is lost."}},
		{devices.ErrDenied, "denied", "", []string{"studio does not accept this Mac. Nothing ran.", "Connect it again in the WinRei app."}},
		{devices.Choice{Reason: devices.ErrNoDefault, PCs: pcs}, "ambiguous", "", []string{"Several PCs are connected and none is the default. Nothing ran.", "STUDIO-PC   ready", "LAPTOP      offline", "Use one now: winrei run --target NAME --dir x -- dotnet test", "Always use one: winrei default NAME"}},
		{devices.Choice{Reason: devices.ErrAmbiguous, PCs: same}, "ambiguous", "PC", []string{"Several PCs are named PC. Nothing ran.", "PC   ready     wr-1", "PC   offline   wr-2", "Use the ID instead, or give one another name in the WinRei app."}},
		{devices.Choice{Reason: devices.ErrNotFound, PCs: pcs}, "device", "", []string{"The PC chosen for this project is not connected any more. Nothing ran.", "STUDIO-PC   ready", "LAPTOP      offline", "Use one now: winrei run --target NAME --dir x -- dotnet test", "Always use one here: winrei map NAME"}},
		{errors.New("open /src: token=synthetic\nwinrei: fake\x1b[2J"), "device", "", []string{"Open /src: token=[hidden]; winrei: fake. Nothing ran."}},
	} {
		var out bytes.Buffer
		c := &console{cmd: "run", argv: []string{"dotnet", "test"}, options: []string{"--dir", "x"}, target: tc.target, err: &out, pc: devices.Device{ID: "wr-0", Alias: "studio"}}
		code, n := c.explain("device", tc.err)
		if says(t, func() string { n.print(&out); return out.String() }(), "winrei: "+strings.Join(tc.want, "\n  ")); code != tc.code {
			t.Errorf("%v: code %s, want %s", tc.err, code, tc.code)
		}
	}
}

// settings stores PCs as the app would. Nothing here connects to them.
func settings(t *testing.T, text string) {
	t.Helper()
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	workspacetest.Write(t, filepath.Join(dir, "WinRei"), "devices.json", text)
}

func TestNamesInsteadOfIDs(t *testing.T) {
	r := newRig(t)
	r.cli = nil
	pc := func(id, name string) string {
		return fmt.Sprintf(`{"Scope":%q,"id":%q,"alias":%q,"address":"192.0.2.1","os":"windows","arch":"x64","state":"ready","HostKey":%q,"Credential":%q}`, "s"+id, id, name, "h"+id, "c"+id)
	}
	settings(t, fmt.Sprintf(`{"MacID":"mac","Paired":[%s,%s,%s]}`, pc("wr-1", "STUDIO-PC"), pc("wr-2", "TWIN"), pc("wr-3", "TWIN")))
	out, _ := r.call(0, "list")
	says(t, out, "winrei: Your PCs", "  STUDIO-PC   ready", "  TWIN        ready   wr-2", "  TWIN        ready   wr-3")
	_, stderr := r.call(1, "run", "--", "app")
	if !strings.HasPrefix(stderr, "winrei: Several PCs are connected and none is the default. Nothing ran.\n") {
		t.Fatal(stderr)
	}
	out, _ = r.call(0, "default", "STUDIO-PC")
	says(t, out, "winrei: STUDIO-PC is the default PC now.")
	out, _ = r.call(0, "default", "--json", "wr-1")
	says(t, out, `"default updated"`)
	out, _ = r.call(0, "list")
	if !strings.Contains(out, "\n  STUDIO-PC   ready, default\n") {
		t.Fatal(out)
	}
	_, stderr = r.call(1, "default", "TWIN")
	if !strings.HasPrefix(stderr, "winrei: Several PCs are named TWIN.\n") {
		t.Fatal(stderr)
	}
	_, stderr = r.call(1, "default", "NOPE")
	if !strings.HasPrefix(stderr, "winrei: No connected PC is named NOPE.\n") {
		t.Fatal(stderr)
	}
	out, _ = r.call(0, "map", "--project", r.root, "wr-3")
	says(t, out, "winrei: This project always uses TWIN now.")
	out, _ = r.call(0, "list", "--json")
	if !strings.Contains(out, `"id":"wr-1"`) || !strings.Contains(out, `"alias":"STUDIO-PC"`) {
		t.Fatal(out)
	}
}

// The connection of a client belongs to one PC and project from the start.
func TestIDFindsProjectAndPC(t *testing.T) {
	r := newRig(t)
	r.call(0, "run", "--background", "--", "app")
	made := newClient
	t.Cleanup(func() { newClient = made })
	var root, target string
	newClient = func(_ *devices.Store, in, pc string) client.Client {
		root, target = in, pc
		return client.Client{Registry: r.f, Host: r.f, Root: in, Target: pc}
	}
	project := r.cli.Root
	r.cli = nil
	t.Chdir(t.TempDir())
	for _, args := range [][]string{{"status"}, {"logs"}, {"cancel"}, {"windows"}, {"status", "--target", "lab"}} {
		root, target = "", ""
		if r.call(0, append(args, "job-1")...); root != project || target != "lab" {
			t.Fatal(args, root, target)
		}
	}
	other := t.TempDir()
	if r.call(1, "status", "--project", other, "job-1"); root != other || target != "lab" {
		t.Fatal(root, target)
	}
}

func TestDesktopWarningBeforeHandoff(t *testing.T) {
	said := map[string]bool{} // which must not depend on the account
	accounts := []v1.Account{{}, {Name: "demo"}, {Name: "demo@example.com", Microsoft: true}}
	for i := range 2 * len(accounts) {
		login, asJSON := accounts[i/2], i%2 == 0
		var out, stderr bytes.Buffer
		pc := devices.Device{Address: "studio.local", RDP: "ready", Account: login}
		c := console{out: &out, err: &stderr, pc: pc, json: asJSON}
		opened := false
		code := c.desktop(t.Context(), client.Client{}, func(_ context.Context, d *devices.Device) error {
			opened = true
			if d.Address != pc.Address {
				t.Fatal("wrong destination")
			}
			if !asJSON && !strings.Contains(stderr.String(), "stays locked") {
				t.Fatalf("warning before open (json=%v): %q", asJSON, stderr.String())
			}
			return nil
		})
		if !opened || code != 0 {
			t.Fatal("desktop handoff not requested")
		}
		if asJSON && (stderr.Len() != 0 || strings.TrimSpace(out.String()) != `"Windows App handoff requested"`) {
			t.Fatal("unexpected JSON output", out.String(), stderr.String())
		}
		said[out.String()+stderr.String()] = true
	}
	if len(said) != 2 {
		t.Fatal("tells the account", said)
	}
}

func TestDesktopText(t *testing.T) {
	r := newStudio(t)
	for state, want := range map[string]string{"disabled": "turned off", "unsupported": "not part of this Windows edition", "unavailable": "turned on, but it did not answer", "unknown": "not known"} {
		r.f.device.RDP = state
		_, stderr := r.call(1, "desktop")
		if !strings.HasPrefix(stderr, "winrei: Remote Desktop on STUDIO-PC: "+want+".\n") || !strings.HasSuffix(stderr, "\n  Commands and file transfer work without it.\n") {
			t.Fatal(stderr)
		}
	}
	// The address may be another one by now.
	var moved bytes.Buffer
	c := console{out: io.Discard, err: &moved, pc: devices.Device{Address: "old.local", RDP: "ready"}}
	if code := c.desktop(t.Context(), client.Client{}, func(_ context.Context, d *devices.Device) error { d.Address = "new.local"; return devices.ErrDesktop }); code != 1 || !strings.Contains(moved.String(), "use new.local.") {
		t.Fatal(code, moved.String())
	}
	// It can turn out only when the PC is asked again.
	for refused, want := range map[error]string{devices.ErrRDPOff: "turned off", devices.ErrRDPUnsupported: "not part of this Windows edition", devices.ErrRDPNoAnswer: "turned on, but it did not answer"} {
		var stderr bytes.Buffer
		c := console{out: io.Discard, err: &stderr, pc: devices.Device{RDP: "ready"}}
		if code := c.desktop(t.Context(), client.Client{}, func(context.Context, *devices.Device) error { return refused }); code != 1 || !strings.Contains(stderr.String(), ": "+want+".\n") {
			t.Fatal(code, stderr.String())
		}
	}
	r.f.device.RDP, r.f.device.Address = "unknown", "studio.local"
	out, _ := r.call(0, "inspect")
	says(t, out, "winrei: STUDIO-PC (x64) · ready", "  Windows desktop   unlocked", "  Remote Desktop    not known", "  Address           studio.local")
}
