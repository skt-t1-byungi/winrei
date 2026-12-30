package host

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/local"
	"github.com/skt-t1-byungi/winrei/internal/host/prereq"
	"github.com/skt-t1-byungi/winrei/internal/host/process"
	"github.com/skt-t1-byungi/winrei/internal/host/tree"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/desktop"
)

// numbered is longer than both ends of a retained log.
func numbered() []byte {
	var b bytes.Buffer
	for i := 0; b.Len() < 9<<20; i++ {
		fmt.Fprintf(&b, "warning %d of a long build\n", i)
	}
	return b.Bytes()
}

// Either end of long output can be asked for, also from a run that a Mac with
// the other capabilities started.
func TestV1OutputEnds(t *testing.T) {
	l := newLoopback(t, "numbered")
	whole := numbered()
	end := func(b []byte, limit int, tail bool) []byte {
		if tail {
			return b[len(b)-limit:]
		}
		return b[:limit]
	}
	for _, tail := range []bool{false, true} {
		caps := []string{"workspace", "foreground"}
		if tail {
			caps = append(caps, "tail")
		}
		p := l.connect(caps...)
		p.req.RequestID = fmt.Sprint("tail-", tail)
		lease := p.syncInput()
		r := p.call("start", &v1.Start{LeaseID: lease.LeaseID, Request: p.req, Mode: "foreground"}).(*contract.Result)
		if r.Exit == nil || r.Exit.Code != 7 || !r.Exit.Stdout.Truncated || r.Exit.Stdout.Incomplete || !bytes.Equal(r.Exit.Stdout.Bytes, end(whole, v1.MaxExcerpt, tail)) {
			t.Fatal("wrong end of the result", tail, r.State)
		}
		if s := r.Exit.Stderr; string(s.Bytes) != "error: short" || s.Truncated || s.Incomplete {
			t.Fatal("short output marked", s.Truncated)
		}
		p.call("close", lease)
		seen := p.call("lookup", &v1.Lookup{Key: r.Key, InputID: r.VerifiedInputID, RunID: r.RunID}).(*contract.Result)
		if seen.Exit == nil || len(seen.Exit.Stdout.Bytes) != 0 || !seen.Exit.Stdout.Truncated {
			t.Fatal("lookup invented output")
		}
		for _, tail := range []bool{false, true} {
			caps := []string{"logs"}
			if tail {
				caps = append(caps, "tail")
			}
			log := l.connect(caps...).call("logs", &v1.Log{Target: v1.Target{Key: r.Key, RunID: r.RunID}, LogRef: r.Exit.LogRef}).(*v1.Logs)
			if s := log.Stdout; !s.Truncated || s.Incomplete || !bytes.Equal(s.Bytes, end(whole, process.LogLimit, tail)) {
				t.Fatal("wrong end of the log", tail, len(s.Bytes))
			}
			if s := log.Stderr; string(s.Bytes) != "error: short" || s.Truncated {
				t.Fatal("short log marked")
			}
		}
	}
}

func TestLogExcerpt(t *testing.T) {
	stored := func(start, end string) Log {
		return Log{contract.Stream{Bytes: []byte(start), Truncated: end != ""}, []byte(end)}
	}
	for _, tc := range []struct {
		log        Log
		tail       bool
		want       string
		cut, error bool
	}{
		{stored("", ""), true, "", false, false},
		{stored("12345678", ""), true, "12345678", false, false},
		{stored("12345678", "9"), false, "12345678", true, false},
		{stored("12345678", "9"), true, "23456789", true, false},
		{stored("12345678", "stuvwxyz"), true, "stuvwxyz", true, false},
		{stored("1234567890", ""), true, "34567890", true, false}, // a smaller excerpt
		{stored("1234567890", ""), false, "12345678", true, false},
		{stored("12한글3", "4"), true, "한글34", true, false},
		{stored("12한글34", "5"), true, "글345", true, false}, // cut inside a character
		{stored("ab\xfc\xfc\xfc\xfc\xfc\xfc\xfc\xfc", ""), true, "\xfc\xfc\xfc\xfc\xfc\xfc\xfc\xfc", true, false},
		// A long log of an earlier Host has no end, so only that is missing.
		{Log{Stream: contract.Stream{Bytes: []byte("12345678"), Truncated: true}}, false, "12345678", true, false},
		{Log{Stream: contract.Stream{Bytes: []byte("12345678"), Truncated: true}}, true, "12345678", false, true},
		{Log{Stream: contract.Stream{Bytes: []byte("1"), Incomplete: true}}, true, "1", false, true},
	} {
		if s := tc.log.excerpt(8, tc.tail); string(s.Bytes) != tc.want || s.Truncated != tc.cut || s.Incomplete != tc.error {
			t.Errorf("%q + %q, tail %t: %q %t %t", tc.log.Bytes, tc.log.End, tc.tail, s.Bytes, s.Truncated, s.Incomplete)
		}
	}
}

// Records stay readable in both directions after an update or a downgrade.
func TestLogRecordOfOtherVersion(t *testing.T) {
	type earlier struct{ Stdout, Stderr contract.Stream }
	path := filepath.Join(t.TempDir(), "run.log")
	old := earlier{Stdout: contract.Stream{Bytes: []byte("start"), Truncated: true}, Stderr: contract.Stream{Incomplete: true}}
	var now Logs
	if local.Create(path, old) != nil || local.Read(path, &now) != nil || string(now.Stdout.Bytes) != "start" || !now.Stdout.Truncated || now.Stdout.End != nil || !now.Stderr.Incomplete {
		t.Fatal("earlier record lost", now)
	}
	now.Stdout.End = []byte("end")
	var back earlier
	if local.Write(path, now) != nil || local.Read(path, &back) != nil || string(back.Stdout.Bytes) != "start" || !back.Stdout.Truncated {
		t.Fatal("record unreadable for an earlier Host", back)
	}
}

func TestV1Adopt(t *testing.T) {
	l := newLoopback(t, "exit-7")
	probe, err := tree.Open(l.h.base(l.who, l.req.Key))
	if err != nil {
		t.Fatal(err)
	}
	work, err := probe.Dir(".")
	if err != nil {
		t.Fatal(err)
	}
	first, second := l.in.Files[0], l.in.Files[1]
	path := func(name string) string { return filepath.Join(work, filepath.FromSlash(name)) }
	if err := os.MkdirAll(filepath.Dir(path(first.Path)), 0700); err != nil {
		t.Fatal(err)
	}
	unsent := map[string][]byte{first.Path: []byte("PC only"), second.Path: l.in.Payload[second.Path], "keep.txt": []byte("keep")}
	for name, b := range unsent {
		if err := os.WriteFile(path(name), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	commit := func(p *peer, useMac []string, want string) {
		t.Helper()
		lease := p.acquire()
		v := p.call("inspect", &v1.Inspect{LeaseID: lease.LeaseID, Files: l.in.Files}).(*v1.Inventory)
		if len(v.Owned) != 0 || len(v.Current) != 2 {
			t.Fatal("unsent files not reported", v)
		}
		slot := p.call("stage", &v1.Transfer{LeaseID: lease.LeaseID, SnapshotID: v.SnapshotID, File: first}).(*v1.Slot)
		p.objects().Upload(slot.Token, l.in.Payload[first.Path])
		p.receive(p.send("commit", &v1.Commit{LeaseID: lease.LeaseID, SnapshotID: v.SnapshotID, InputID: l.req.InputID, UseMac: useMac}), want)
		p.call("close", lease)
	}
	both := []string{first.Path, second.Path}
	commit(l.connect("workspace"), both, "conflict") // an earlier Mac
	p := l.connect("workspace", "foreground", "adopt")
	commit(p, nil, "conflict")
	commit(p, both[:1], "conflict")
	for name, b := range unsent {
		if got, err := os.ReadFile(path(name)); err != nil || !bytes.Equal(got, b) {
			t.Fatal("changed without a choice", name, err)
		}
	}
	commit(p, both, "")
	lease := p.syncInput() // the next run has no conflict
	if r := p.call("start", &v1.Start{LeaseID: lease.LeaseID, Request: p.req, Mode: "foreground"}).(*contract.Result); r.Exit == nil || r.Exit.Code != 7 {
		t.Fatal("cannot run after the choice", r.State)
	}
	if got, err := os.ReadFile(path("keep.txt")); err != nil || string(got) != "keep" {
		t.Fatal("touched another file", err)
	}
}

func TestV1ComputerName(t *testing.T) {
	want, err := os.Hostname()
	if err != nil || !v1.ValidName(want) {
		t.Skip("this computer name cannot be shown")
	}
	l := newLoopback(t, "exit-7")
	earlier := l.connect("label")
	earlier.receive(earlier.send("name", &v1.Empty{}), "unsupported")
	p := l.connect("name")
	if got := p.call("name", &v1.Empty{}).(*v1.Label).Name; got != want {
		t.Fatal("wrong name")
	}
	if l.ledger.Pause(true) != nil {
		t.Fatal("pause")
	}
	p.receive(p.send("name", &v1.Empty{}), "paused")
}

// The answer must be the encoding that built-in commands use in a run.
func TestV1CodePage(t *testing.T) {
	l := newLoopback(t, "exit-7")
	earlier := l.connect("name")
	earlier.receive(earlier.send("console", &v1.Empty{}), "unsupported")
	p := l.connect("console")
	got := p.call("console", &v1.Empty{}).(*v1.Console).CodePage
	c, err := process.Start(t.TempDir(), "cmd.exe", false, nil, "/c", "chcp")
	if err != nil {
		t.Fatal(err)
	}
	r, err := c.Wait()
	if want := fmt.Sprint(got); err != nil || !bytes.HasSuffix(bytes.TrimRight(r.Stdout.Bytes, ".\r\n"), []byte(" "+want)) {
		t.Fatalf("%d, but the console says %q %v", got, r.Stdout.Bytes, err)
	}
	if l.ledger.Pause(true) != nil {
		t.Fatal("pause")
	}
	p.receive(p.send("console", &v1.Empty{}), "paused")
}

// The test never opens Settings. Only the refusals are safe to repeat.
func TestV1Account(t *testing.T) {
	l := newLoopback(t, "exit-7")
	earlier := l.connect("name")
	earlier.receive(earlier.send("account", &v1.Empty{}), "unsupported")
	earlier.receive(earlier.send("signin", &v1.Empty{}), "unsupported")
	who, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	groups, err := exec.Command("whoami", "/groups", "/fo", "csv", "/nh").Output()
	if err != nil {
		t.Fatal(err)
	}
	domain, name, _ := strings.Cut(who.Username, `\`)
	want := v1.Account{Name: name}
	if _, address, ok := strings.Cut(string(groups), `"MicrosoftAccount\`); ok {
		want.Name, _, _ = strings.Cut(address, `"`)
		want.Microsoft = true
	}
	p := l.connect("account")
	if !strings.EqualFold(domain, os.Getenv("COMPUTERNAME")) { // a domain account, or a service on a build machine
		p.receive(p.send("account", &v1.Empty{}), "unavailable")
	} else if got := p.call("account", &v1.Empty{}).(*v1.Account); *got != want {
		t.Fatal("wrong account")
	}
	if l.ledger.Pause(true) != nil {
		t.Fatal("pause")
	}
	p.receive(p.send("account", &v1.Empty{}), "paused")
	p.receive(p.send("signin", &v1.Empty{}), "paused")
}

// Access that was paused and resumed since the request is another one, so
// nothing may appear on the screen for the old one.
func TestSignInAfterPause(t *testing.T) {
	if err := desktop.Ready(); err != nil {
		t.Skip("needs an unlocked desktop:", err)
	}
	l := newLoopback(t, "exit-7")
	_, epoch, err := l.ledger.Access(l.who)
	if err != nil || l.ledger.Pause(true) != nil || l.ledger.Pause(false) != nil {
		t.Fatal(err)
	}
	c := control{gate: l.gate, who: l.who}
	c.epoch.Store(&epoch)
	if _, err := c.dispatch(t.Context(), v1.Frame{Op: "signin", Body: &v1.Empty{}}); !errors.Is(err, access.ErrDenied) {
		t.Fatal("opened for the access before the pause", err)
	}
}

func TestLogin(t *testing.T) {
	const machine, here = "S-1-5-21-1-2-3", "S-1-5-21-1-2-3-1001"
	for _, tc := range []struct{ name, user, address, want string }{
		{"demo", here, "", "demo"},
		{"demo_", here, "demo@example.com", "demo@example.com"},
		{"demo", "S-1-5-21-1-2-30-1001", "", ""},                 // a domain
		{"demo", "S-1-5-21-1-2-30-1001", "demo@example.com", ""}, // linked to an address
		{"demo", "S-1-12-1-1-2-3-4", "", ""},                     // an organization
		{"SYSTEM", "S-1-5-18", "", ""},
		{"a\nb", here, "", ""},
		{"demo", here, strings.Repeat("x", 60) + "@example.com", ""},
	} {
		a, err := login(tc.name, tc.user, machine, tc.address)
		if (err == nil) != (tc.want != "") || err == nil && (a.Name != tc.want || a.Microsoft != (tc.address != "")) {
			t.Error(tc, a, err)
		}
	}
	if got := fault(desktop.ErrSettings); got != "unknown" {
		t.Error("looks like a locked PC", got)
	}
}

func TestV1RemoteDesktopSetting(t *testing.T) {
	l := newLoopback(t, "exit-7")
	p := l.connect()
	for _, paused := range []bool{false, true} {
		if l.ledger.Pause(paused) != nil {
			t.Fatal("pause")
		}
		if got := p.call("status", &v1.Empty{}).(*v1.Status); got.RDP != prereq.RemoteDesktop() || (got.Access == "paused") != paused {
			t.Fatal("wrong setting", paused, got.RDP)
		}
	}
}

func TestV1LaunchReasons(t *testing.T) {
	l := newLoopback(t, "exit-7")
	p := l.connect("workspace", "foreground")
	p.call("close", p.syncInput())
	dir := filepath.Join(l.h.base(l.who, l.req.Key), "work", l.req.Dir)
	for name, data := range map[string]string{"tool.cmd": "@echo off\r\necho ran > ran\r\n", "text.exe": "not a program"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	reasons := map[string]string{`.\tool.cmd`: contract.BatchFile, `.\tool`: contract.BatchFile, "winrei-missing": contract.ProgramNotFound, `.\text.exe`: contract.NotStarted}
	for program, want := range reasons {
		q := l.req
		q.RequestID, q.Program = "reason-"+strings.Trim(program, `.\`), program
		lease := p.acquire()
		p.call("current", lease)
		r := p.call("start", &v1.Start{LeaseID: lease.LeaseID, Request: q, Mode: "foreground"}).(*contract.Result)
		if r.State != contract.LaunchFailed || r.Reason != want || r.RunID != "" || p.hello.CheckResult(q, nil, *r) != nil {
			t.Fatal(program, r.State, r.Reason)
		}
		p.call("close", lease)
		if seen := l.connect("foreground").call("lookup", &v1.Lookup{Key: q.Key, InputID: q.InputID}).(*contract.Result); seen.Reason != want {
			t.Fatal("lookup says", seen.Reason)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "ran")); !os.IsNotExist(err) {
		t.Fatal("batch file ran", err)
	}
	// An earlier Host recorded a sentence.
	q := l.req
	q.RequestID = "earlier"
	if err := local.Write(receipt(l.h.base(l.who, q.Key), q.Key), contract.Result{Key: q.Key, State: contract.LaunchFailed, VerifiedInputID: q.InputID, Reason: "Could not start the executable."}); err != nil {
		t.Fatal(err)
	}
	if seen := p.call("lookup", &v1.Lookup{Key: q.Key, InputID: q.InputID}).(*contract.Result); seen.Reason != contract.NotStarted {
		t.Fatal("lookup says", seen.Reason)
	}
}
