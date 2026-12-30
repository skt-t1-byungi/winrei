package v1_test

import (
	"crypto/sha256"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	"github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"github.com/skt-t1-byungi/winrei/testdata/phase0"
	"github.com/skt-t1-byungi/winrei/testdata/phase1"
)

func TestInput(t *testing.T) {
	files := phase1.Transcript()[4].Body.(*v1.Inspect).Files
	if v1.CheckManifest(files, phase1.InputID) != nil {
		t.Fatal("fixture")
	}
	slices.Reverse(files)
	if v1.CheckManifest(files, phase1.InputID) == nil {
		t.Fatal("reordered")
	}
	for _, bad := range [][2]string{
		{"UI/x", "ui/y"}, {"é/x", "e\u0301/y"}, {"x", "x/y"}, {"x", "x"}, {"x", "../x"}, {"x", "a\\b"}, {"x", "./b"}, {"x", "a:b"}, {"x", "NUL.txt"}, {"x", "com1 "}, {"x", "a."}, {"x", "C:/dir"}, {"x", " "},
	} {
		files[0].Path, files[1].Path = bad[0], bad[1]
		if v1.CheckManifest(files, workspace.InputID(files)) == nil {
			t.Error("accepted", bad)
		}
	}
	files[0].Path, files[1].Path = "a/b", "a.txt"
	if v1.CheckManifest(files, workspace.InputID(files)) != nil {
		t.Fatal("directory walk order")
	}
	for _, n := range []int64{-1, v1.MaxFileSize + 1, 1<<63 - 1} {
		files[0].Size = n
		if v1.CheckManifest(files, workspace.InputID(files)) == nil {
			t.Fatal(n)
		}
	}
	var full []workspace.File
	for i := range 9 {
		full = append(full, workspace.File{Path: fmt.Sprint(i), SHA256: files[0].SHA256, Size: v1.MaxFileSize})
	}
	if v1.CheckManifest(full, workspace.InputID(full)) == nil || v1.CheckManifest(full[:8], workspace.InputID(full[:8])) != nil {
		t.Fatal("total bytes")
	}
}

func TestPayload(t *testing.T) {
	for _, data := range []string{"", "a\x00\xfe", "two"} {
		slot := v1.Slot{Token: "AAAAAAAAAAAAAAAAAAAAAA", Size: int64(len(data)), SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(data)))}
		if slot.Verify(strings.NewReader(data)) != nil {
			t.Fatal("exact")
		}
		for _, bad := range []io.Reader{nil, strings.NewReader("bad"), strings.NewReader(data + "!")} {
			if slot.Verify(bad) == nil {
				t.Fatal("missing, altered or long")
			}
		}
	}
}

func TestNegotiation(t *testing.T) {
	frames := phase1.Transcript()
	h := *frames[0].Body.(*v1.Hello)
	for _, other := range []v1.Hello{{DeviceID: "other", Capabilities: h.Capabilities}, {DeviceID: h.DeviceID}, {DeviceID: h.DeviceID, Capabilities: []string{"workspace", "extra"}}} {
		if h.Accept(other) == nil {
			t.Fatal(other)
		}
	}
	for _, caps := range [][]string{{"desktop"}, {"live"}, {"foreground", "foreground"}, {"xyz"}, {"replace"}, {"foreground", "force"}, {"tail"}, {"adopt"}} {
		bad := v1.Hello{DeviceID: h.DeviceID, Capabilities: caps}
		if bad.Accept(bad) == nil {
			t.Fatal(caps)
		}
	}
	f := frames[18]
	if h.CheckRequest(f, 11) == nil {
		t.Fatal("out of sequence")
	}
	q := f.Body.(*v1.Start)
	q.Mode = "gui"
	if h.CheckRequest(f, 10) == nil {
		t.Fatal("unsupported GUI")
	}
	h.Capabilities = append(h.Capabilities, "live", "desktop")
	if h.Accept(h) != nil || h.CheckRequest(f, 10) != nil {
		t.Fatal("supported GUI")
	}
	q.Request.DeviceID = "other"
	if h.CheckRequest(f, 10) == nil {
		t.Fatal("wrong PC")
	}
}

func TestResults(t *testing.T) {
	h := v1.Hello{DeviceID: "lab-pc", Capabilities: []string{"workspace", "foreground"}}
	for name, ex := range phase0.Cases() {
		q, r := ex.Request, ex.Want
		q.InputID = phase1.InputID
		if r.VerifiedInputID != "" {
			r.VerifiedInputID = phase1.InputID
		}
		if h.CheckResult(q, nil, r) != nil {
			t.Fatal(name)
		}
	}
	frames := phase1.Transcript()
	q := frames[18].Body.(*v1.Start).Request
	done := *frames[19].Body.(*contract.Result)
	lost := done
	lost.State, lost.Reason, lost.Exit = contract.Unknown, "paused", nil
	live := lost
	live.State = "running"
	if h.CheckResult(q, nil, live) == nil {
		t.Fatal("unnegotiated live")
	}
	h.Capabilities = append(h.Capabilities, "live")
	if h.CheckResult(q, &live, lost) != nil || h.CheckResult(q, &lost, done) != nil {
		t.Fatal("preserve lost ack")
	}
	for _, state := range []contract.State{"cancelled", "interrupted"} {
		final := live
		final.State = state
		if h.CheckResult(q, &live, final) != nil || h.CheckResult(q, &final, live) == nil || h.CheckResult(q, &final, done) == nil {
			t.Fatal(state)
		}
	}
	denied := contract.Result{Key: q.Key, State: contract.Denied, Reason: "denied"}
	if h.CheckResult(q, &lost, denied) == nil || h.CheckResult(q, &done, live) == nil {
		t.Fatal("reversal")
	}
	for _, edit := range []func(*contract.Result){
		func(r *contract.Result) { r.RunID = "" },
		func(r *contract.Result) { r.RunID = "other" },
		func(r *contract.Result) { r.WorkspaceID = "other" },
		func(r *contract.Result) { r.VerifiedInputID = "" },
		func(r *contract.Result) { r.Exit.Stdout.Bytes = make([]byte, v1.MaxExcerpt+1) },
	} {
		candidate := done
		exit := *done.Exit
		candidate.Exit = &exit
		edit(&candidate)
		if h.CheckResult(q, &lost, candidate) == nil {
			t.Fatal("invalid lookup")
		}
	}
}

func TestOptionalOperations(t *testing.T) {
	h := v1.Hello{DeviceID: "lab-pc", Capabilities: []string{"workspace", "foreground", "live", "desktop", "replace", "logs", "pull", "force", "label", "tail", "adopt", "name", "console", "account"}}
	req := phase1.Transcript()[18].Body.(*v1.Start).Request
	target := v1.Target{Key: req.Key, RunID: "run"}
	sel := v1.Selection{Target: target, WindowID: "choice"}
	slot := v1.Slot{Token: "AAAAAAAAAAAAAAAAAAAAAA", SHA256: phase1.InputID, Size: 80}
	obs := &contract.Result{Key: req.Key, RunID: target.RunID, VerifiedInputID: req.InputID, State: "running"}

	replace := &v1.Acquire{DeviceID: req.DeviceID, WorkspaceID: req.WorkspaceID, Replace: &v1.Replacement{Incumbent: target, Dir: req.Dir, Program: req.Program}}
	cases := []struct {
		op   string
		q, r any
	}{
		{"acquire", replace, &v1.Lease{LeaseID: "reservation"}},
		{"status", &v1.Empty{}, &v1.Status{Access: "allowed", Desktop: "locked", RDP: "unknown"}},
		{"revoke", &v1.Empty{}, &v1.Empty{}},
		{"current", &v1.Lease{LeaseID: "lease"}, &v1.Verified{InputID: req.InputID}},
		{"lookup", &v1.Lookup{Key: req.Key, InputID: req.InputID}, obs},
		{"cancel", &target, obs},
		{"stop", &target, obs},
		{"label", &v1.Label{Name: "작업용 Mac"}, &v1.Empty{}},
		{"name", &v1.Empty{}, &v1.Label{Name: "작업용 PC"}},
		{"console", &v1.Empty{}, &v1.Console{CodePage: 949}},
		{"account", &v1.Empty{}, &v1.Account{Name: "demo@example.com", Microsoft: true}},
		{"signin", &v1.Empty{}, &v1.Empty{}},
		{"logs", &v1.Log{Target: target, LogRef: "ref"}, &v1.Logs{}},
		{"pull", &v1.Pull{LeaseID: "lease", Path: "out/file"}, &slot},
		{"windows", &target, &v1.List{Target: target, Windows: []v1.Window{{ID: "choice", Bounds: v1.Rect{Width: 640, Height: 360}}}}},
		{"place", &v1.Placement{Selection: sel, Bounds: v1.Rect{Width: 20, Height: 80}}, &v1.Empty{}},
		{"capture", &sel, &v1.Image{Selection: sel, PNG: slot}},
	}
	for _, tc := range cases {
		q := v1.Frame{Version: 1, Seq: 2, Op: tc.op, Body: tc.q}
		r := v1.Frame{Version: 1, Seq: 2, Op: tc.op, Reply: true, Body: tc.r}
		if h.CheckRequest(q, 2) != nil || !q.Match(r) {
			t.Fatal(tc.op)
		}
		for _, msg := range []v1.Frame{q, r} {
			wire, err := v1.Encode(msg)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = v1.Read(strings.NewReader(string(wire))); err != nil {
				t.Fatal(tc.op, err)
			}
		}
	}
	replace.Replace.Incumbent.Key.WorkspaceID = "foreign"
	if h.CheckRequest(v1.Frame{Version: 1, Seq: 2, Op: "acquire", Body: replace}, 2) == nil {
		t.Fatal("wrong incumbent workspace")
	}
	q := v1.Frame{Version: 1, Seq: 2, Op: "capture", Body: &sel}
	img := &v1.Image{Selection: sel, PNG: slot}
	r := v1.Frame{Version: 1, Seq: 2, Op: "capture", Reply: true, Body: img}
	img.Selection.WindowID = "other"
	if q.Match(r) {
		t.Fatal("wrong window")
	}
	img.Selection = sel
	img.PNG.Token = "../unrelated"
	if q.Match(r) {
		t.Fatal("unsafe slot")
	}
}

func TestReplyScope(t *testing.T) {
	frames := phase1.Transcript()
	frames[18].Body.(*v1.Start).NoRetain = true
	if frames[18].Match(frames[19]) {
		t.Fatal("log retained")
	}
	status := v1.Frame{Version: 1, Seq: 2, Op: "status", Body: &v1.Empty{}}
	if status.Match(v1.Frame{Version: 1, Seq: 2, Op: "status", Reply: true, Body: &v1.Status{Access: "unexpected", Desktop: "locked", RDP: "ready"}}) {
		t.Fatal("invalid status")
	}
	target := v1.Target{Key: contract.Key{DeviceID: "pc", WorkspaceID: "ws", RequestID: "q"}, RunID: "id"}
	list := v1.Frame{Version: 1, Seq: 2, Op: "windows", Body: &target}
	if list.Match(v1.Frame{Version: 1, Seq: 2, Op: "windows", Reply: true, Body: &v1.List{Target: target, Windows: []v1.Window{{ID: "w"}}}}) {
		t.Fatal("invalid bounds")
	}
	inv := frames[13].Body.(*v1.Inventory)
	inv.Current = slices.Clone(inv.Current)
	inv.Current[0].Path = "FIRST.bin"
	if frames[12].Match(frames[13]) {
		t.Fatal("unexpected current path")
	}
}

func TestPreflightRetiredFiles(t *testing.T) {
	q := phase1.Transcript()[4].Body.(*v1.Inspect)
	if q.Preflight(q.Files) != nil {
		t.Fatal("unchanged set")
	}
	old := slices.Clone(q.Files)
	old[0].Path = "FIRST.bin"
	if q.Preflight(old) == nil {
		t.Fatal("case-only change")
	}
	var before, after []workspace.File
	for i := range 5 {
		f := workspace.File{Path: fmt.Sprint(i), Size: v1.MaxFileSize, SHA256: phase1.InputID}
		before = append(before, f)
		f.Path += "new"
		after = append(after, f)
	}
	q.Files = after
	if q.Preflight(nil) != nil || q.Preflight(before) == nil {
		t.Fatal("retired verification bytes")
	}
}

func TestRunID(t *testing.T) {
	frames := phase1.Transcript()
	h := frames[0].Body.(*v1.Hello)
	q := frames[18].Body.(*v1.Start).Request
	r := frames[19].Body.(*contract.Result)
	for _, bad := range []string{"-flag", "run/id", strings.Repeat("x", 129)} {
		r.RunID = bad
		if h.CheckResult(q, nil, *r) == nil {
			t.Fatal("invalid RunID")
		}
	}
}

func TestVerificationFrameSize(t *testing.T) {
	// Two copies of the same proposed inventory can overflow a reply
	// even when every request and the old inventory fit individually.
	q := v1.Inspect{LeaseID: "lease"}
	for i := range 2200 {
		p := strings.Repeat(strings.Repeat("a", 235)+"/", 16) + fmt.Sprint(i)
		q.Files = append(q.Files, workspace.File{Path: p, SHA256: phase1.InputID})
	}
	if _, err := v1.Encode(v1.Frame{Version: 1, Seq: 3, Op: "inspect", Body: &q}); err != nil {
		t.Fatal(err)
	}
	if q.Preflight(nil) == nil {
		t.Fatal("oversize follow-up reply")
	}
}

func TestAddedOperationsNeedTheirCapability(t *testing.T) {
	h := v1.Hello{DeviceID: "pc", Capabilities: []string{"foreground", "live"}}
	target := &v1.Target{Key: contract.Key{DeviceID: "pc", WorkspaceID: "ws", RequestID: "q"}, RunID: "run"}
	stop := v1.Frame{Version: 1, Seq: 2, Op: "stop", Body: target}
	name := v1.Frame{Version: 1, Seq: 2, Op: "label", Body: &v1.Label{Name: "Mac"}}
	if h.CheckRequest(stop, 2) == nil || h.CheckRequest(name, 2) == nil {
		t.Fatal("not negotiated")
	}
	h.Capabilities = []string{"foreground", "live", "force"}
	if h.CheckRequest(stop, 2) != nil || h.CheckRequest(name, 2) == nil {
		t.Fatal("force")
	}
	h.Capabilities = []string{"label"}
	blank := v1.Frame{Version: 1, Seq: 2, Op: "label", Body: &v1.Label{Name: "\u3164"}}
	if h.Accept(h) != nil || h.CheckRequest(name, 2) != nil || h.CheckRequest(blank, 2) == nil || h.CheckRequest(stop, 2) == nil {
		t.Fatal("label")
	}
	pc := v1.Frame{Version: 1, Seq: 2, Op: "name", Body: &v1.Empty{}}
	if h.CheckRequest(pc, 2) == nil {
		t.Fatal("name without its capability")
	}
	reply := v1.Frame{Version: 1, Seq: 2, Op: "name", Reply: true, Body: &v1.Label{Name: "\u202ePC"}}
	if pc.Match(reply) {
		t.Fatal("unsafe PC name")
	}
	page := v1.Frame{Version: 1, Seq: 2, Op: "console", Body: &v1.Empty{}}
	if h.CheckRequest(page, 2) == nil {
		t.Fatal("code page without its capability")
	}
	for _, number := range []uint32{0, 1 << 16} {
		if page.Match(v1.Frame{Version: 1, Seq: 2, Op: "console", Reply: true, Body: &v1.Console{CodePage: number}}) {
			t.Fatal("impossible code page", number)
		}
	}
	for _, op := range []string{"account", "signin"} {
		if h.CheckRequest(v1.Frame{Version: 1, Seq: 2, Op: op, Body: &v1.Empty{}}, 2) == nil {
			t.Fatal(op, "without its capability")
		}
	}
	account := v1.Frame{Version: 1, Seq: 2, Op: "account", Body: &v1.Empty{}}
	for _, name := range []string{"", "demo\u202e", strings.Repeat("a", 65)} {
		if account.Match(v1.Frame{Version: 1, Seq: 2, Op: "account", Reply: true, Body: &v1.Account{Name: name}}) {
			t.Fatalf("unusable account %q", name)
		}
	}
	for _, caps := range [][]string{{"foreground", "tail"}, {"logs", "tail"}, {"workspace", "adopt"}} {
		if h := (v1.Hello{DeviceID: "pc", Capabilities: caps}); h.Accept(h) != nil {
			t.Fatal(caps)
		}
	}
}

func TestValidName(t *testing.T) {
	for _, s := range []string{"M", "정현 Mac", "Kim’s MacBook Pro (2)", strings.Repeat("가", 64)} {
		if !v1.ValidName(s) {
			t.Error("refused", s)
		}
	}
	for _, s := range []string{"", " ", " Mac", "Mac ", "a\nb", "a\tb", "a\x00b", "\xff", "Mac\u202e", "Mac\u200b", "a\u2028b", "a\u00a0b", "\u3164", "Mac\u3164", "\u115f", "\u1160", "\uffa0", "\u2800", "Mac\u034f", "\u17b4", "Mac\u180b", "Mac\ufe0f", "Mac\U000e0100", "\U0001d159", "\U00016fe4", "\U00013441", "\U00013442", strings.Repeat("가", 65)} {
		if v1.ValidName(s) {
			t.Errorf("accepted %q", s)
		}
	}
}
