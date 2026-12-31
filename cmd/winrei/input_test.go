package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/client"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
)

func TestInputOptions(t *testing.T) {
	r, h := controlled(t)
	for _, args := range []string{
		"run --input --", "exec --gui --input --", "run --control --input --",
		"run --gui --control --input=false --", "exec --gui --control --input --input --",
		"run --gui --control --input --background --",
		"click", "click --capture C", "click --at 0,0", "click --element E --at 0,0",
		"click --element E --capture C --at 0,0", "click --capture= --at 1,1", "click --element=",
		"click --element E --window=", "click --element E --target=", "click --element E --button middle",
		"click --capture C --at 0,0 --at 1,1", "click --capture C --capture D --at 1,1",
		"click --element E --watch W --wait 1s", "hover --automation-id item --window target",
		"hover --element E --button right", "hover --capture C --at 1,-1",
		"click --capture C --at 0,32768", "click --capture C --at 4294967296,0",
		"click --capture C --at 0,0,", "click --capture C --at 1", "click --capture C --at ,0",
		"drag --capture C --to 2,3", "drag --capture C --from 2,3",
		"drag --capture C --from 1,1 --to 1,1", "drag --element E --from 1,2 --to 2,3",
		"drag --capture C --from 1,1 --to 0,32768", "scroll --element E", "scroll --element E --up 0",
		"scroll --element E --down 11", "scroll --element E --up -1", "scroll --element E --down -1",
		"scroll --element E --up 1 --down 2", "scroll --element E --up 1 --up 2",
		"press", "press Ctrl+s", "press Alt+Tab", "press Tab Enter", "press --element E Enter",
		"press Enter --json", "press --window target --window other Enter",
		"type --element E", "type --value-stdin", "type --element E --value-stdin=false",
		"type --element E --value-stdin --value-stdin", "type --capture C --value-stdin",
		"screenshot --out new.png --region 0,0,0,0", "screenshot --out new.png --region 1,2,-1,4",
		"screenshot --out new.png --region 32767,0,2,1", "screenshot --out new.png --region 0,0,1,1 --plain",
		"screenshot --out new.png --window=", "screenshot --out new.png --region 1,2,3,4 --region 5,6,7,8",
	} {
		r.call(2, append(strings.Fields(args), "job-1")...)
	}
	if len(h.requests)+len(h.starts)+h.lookups != 0 {
		t.Fatal("invalid input reached a PC")
	}
}

func TestPhysicalInput(t *testing.T) {
	r, h := controlled(t)
	out, _ := r.call(0, "exec", "--gui", "--control", "--input", "--json", "--", "app")
	if !h.starts[0].Input || !h.starts[0].Control || !strings.Contains(out, `"mode":"input"`) || !strings.Contains(out, `"input":"existing"`) {
		t.Fatal(out)
	}
	seen := map[string]bool{}
	for i, tc := range []struct {
		args, element, value string
		input                v1.Input
	}{
		{"click --element E", "E", "left", v1.Input{}},
		{"click --element E --button double", "E", "double", v1.Input{}},
		{"click --capture C --at 0,0 --button right", "", "right", v1.Input{CaptureID: "C"}},
		{"hover --capture C --at 32767,9", "", "", v1.Input{CaptureID: "C", X: 32767, Y: 9}},
		{"scroll --window target --element E --down 10", "E", "-10", v1.Input{}},
		{"scroll --up 2 --capture C --at 120,21", "", "2", v1.Input{CaptureID: "C", X: 120, Y: 21}},
		{"drag --capture C --from 10,20 --to 0,0", "", "", v1.Input{CaptureID: "C", X: 10, Y: 20}},
		{"press --window target Ctrl+S", "", "Ctrl+S", v1.Input{}},
	} {
		words := strings.Fields(tc.args)
		args := append([]string{words[0], "--json"}, words[1:]...)
		out, _ := r.call(0, append(args, "job-1")...)
		q := h.requests[i]
		if !q.Valid() || q.Kind != words[0] || q.Element != tc.element || q.Value != tc.value || q.Input != tc.input || q.Selection.WindowID != "target" || seen[q.ActionID] || len(h.requests) != i+1 {
			t.Errorf("unexpected dispatch for %s", tc.args)
		}
		seen[q.ActionID] = true
		var result struct{ Kind, Method, Run, Window, ActionID, State string }
		if json.Unmarshal([]byte(out), &result) != nil || result.Kind != q.Kind || result.Method != "input" || result.ActionID != q.ActionID || result.Run != "job-1" || result.Window != "target" || result.State != "dispatched" {
			t.Fatal(out)
		}
	}
	h.windows = []client.Window{{ID: "target"}, {ID: "other"}}
	r.call(1, "press", "Tab", "job-1")
	r.call(1, "press", "--window", "gone", "Enter", "job-1")
	if len(h.requests) != len(seen) {
		t.Fatal("ambiguous or stale window received input")
	}
}

func TestLiteralInput(t *testing.T) {
	r, h := controlled(t)
	r.call(0, "run", "--gui", "--control", "--input", "--", "app")
	args := strings.Fields("type --element edit --value-stdin --json job-1")
	for _, value := range []string{"", "a\n", "a\x00", "\x80", "a\u0085", strings.Repeat("a", 257)} {
		if code := execute(t.Context(), args, strings.NewReader(value), io.Discard, io.Discard, r.cli); code != 2 || len(h.requests) > 0 {
			t.Fatal("invalid typed text reached job", code)
		}
	}
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	if code := execute(t.Context(), args, null, io.Discard, io.Discard, r.cli); code != 2 || len(h.requests) > 0 {
		t.Fatal("character device accepted")
	}
	value := strings.Repeat("봄", 85) + " "
	var b bytes.Buffer
	if code := execute(t.Context(), args, strings.NewReader(value), &b, &b, r.cli); code != 0 || len(h.requests) != 1 || h.requests[0].Value != value || h.requests[0].Kind != "type" {
		t.Fatal("literal text delivery failed", code)
	}
	jobs, _ := r.call(0, "jobs", "--json")
	if strings.Contains(b.String()+jobs, "봄") || !strings.Contains(jobs, `"physicalInput":true`) {
		t.Fatal("unexpected input receipt")
	}
}

func TestInputDelivery(t *testing.T) {
	r, h := controlled(t)
	r.call(0, "run", "--gui", "--control", "--input", "--", "app")
	out, _ := r.call(1, "click", "--capture", "old", "--at", "3,4", "--json", "job-1")
	if len(h.requests) != 1 || !strings.Contains(out, "fresh screenshot") || !strings.Contains(out, `"state":"rejected"`) {
		t.Fatal(out)
	}
	h.lost = true
	out, _ = r.call(1, "press", "--json", "Ctrl+S", "job-1")
	id := h.requests[1].ActionID
	if !strings.Contains(out, "status --action "+id) || !strings.Contains(out, `"state":"unknown"`) {
		t.Fatal(out)
	}
	h.lost = false
	for _, command := range []string{"invoke --element E", "click --element E", "press Ctrl+S"} {
		args := strings.Fields(command)
		out, _ = r.call(1, append([]string{args[0], "--json"}, append(args[1:], "job-1")...)...)
		if !strings.Contains(out, id) || strings.Contains(out, `"method"`) {
			t.Fatal(out)
		}
	}
	h.change = "stale"
	r.call(1, "status", "--action", id, "job-1")
	r.call(1, "press", "Ctrl+S", "job-1")
	h.change = "wrong"
	r.call(0, "status", "--action", id, "job-1")
	out, _ = r.call(1, "click", "--element", "E", "--json", "job-1")
	list, err := activity.Recent()
	if err != nil || len(h.requests) != 5 || h.requests[2].Kind != "status" || h.requests[3].Kind != "status" || !strings.Contains(out, `"state":"unknown"`) || list[0].PendingAction != h.requests[4].ActionID {
		t.Fatal("lost or repeated action", err)
	}
}

type shotHost struct {
	*uiHost
	requestsShot []v1.Snapshot
}

func (h *shotHost) Snapshot(ctx context.Context, q v1.Snapshot) (v1.Shot, []byte, error) {
	h.requestsShot = append(h.requestsShot, q)
	if h.change == "conflict" {
		return v1.Shot{}, nil, sshwire.Fault("conflict")
	}
	img, _ := h.fake.Capture(ctx, q.Selection.Target.Key, q.Selection.Target.RunID, q.Selection.WindowID)
	r := v1.Shot{Selection: q.Selection, ScalePercent: 125, CaptureID: "shot", Bounds: v1.Rect{X: -45, Y: 12, Width: 2, Height: 2}, PNG: v1.Slot{Token: "AAAAAAAAAAAAAAAAAAAAAA", Size: int64(len(img.PNG)), SHA256: fmt.Sprintf("%x", sha256.Sum256(img.PNG))}}
	switch h.change {
	case "stale":
		r.Selection.Target.RunID = "another"
	case "wrong":
		r.Bounds.Width = 1
	case "truncated":
		img.PNG = img.PNG[:len(img.PNG)-1]
		r.PNG.Size--
	}
	return r, img.PNG, nil
}

func TestScreenshotScope(t *testing.T) {
	r, ui := controlled(t)
	h := &shotHost{uiHost: ui}
	r.cli.Host = h
	r.call(0, "run", "--gui", "--", "app")
	r.call(0, "run", "--gui", "--control", "--", "app")
	r.call(0, "run", "--gui", "--control", "--input", "--", "app")
	dir := t.TempDir()
	for _, id := range []string{"job-1", "job-2"} {
		dest := filepath.Join(dir, id)
		out, _ := r.call(0, "screenshot", "--json", "--out", dest, id)
		if !strings.Contains(out, dest) || strings.Contains(out, "captureId") || len(h.requestsShot) != 0 {
			t.Fatal(out)
		}
		r.call(1, "click", "--element", "E", id)
	}
	dest := filepath.Join(dir, "region")
	region := []string{"screenshot", "--window", "target", "--region", "1,2,2,2", "--out", dest, "--json"}
	r.call(1, append(region, "job-1")...)
	h.windows = append(h.windows, client.Window{ID: "other"})
	_, hint := r.call(1, "screenshot", "--region", "1,2,2,2", "--out", dest, "job-2")
	if !strings.Contains(hint, "--window") || strings.Contains(hint, "winrei screenshot --window") {
		t.Fatal("unsafe full-window example for ambiguous crop", hint)
	}
	out, _ := r.call(0, append(region, "job-2")...)
	_, hint = r.call(1, "screenshot", "--plain", "--out", filepath.Join(dir, "plain-new"), "job-3")
	if !strings.Contains(hint, "--plain") {
		t.Fatal("lost inspection mode", hint)
	}
	r.call(1, "mark", "--at", "0,0", "--out", filepath.Join(dir, "tiny"), dest)
	h.windows = h.windows[:1]
	if len(h.requestsShot) != 1 || h.requestsShot[0].Region != (v1.Rect{X: 1, Y: 2, Width: 2, Height: 2}) || !strings.Contains(out, `"captureId":"shot"`) || !strings.Contains(out, `"x":-45`) || strings.Contains(out, "Token") {
		t.Fatal(out)
	}
	r.call(1, "click", "--capture", "shot", "--at", "1,1", "job-2")
	if len(h.requests) != 0 {
		t.Fatal("capture ID granted input")
	}
	dest = filepath.Join(dir, "full")
	out, _ = r.call(0, "screenshot", "--out", dest, "--json", "job-3")
	var result struct {
		Path, Run, Window, CaptureID string
		Bounds                       v1.Rect
	}
	if json.Unmarshal([]byte(out), &result) != nil || result.Path != dest || result.Run != "job-3" || result.Window != "target" || result.CaptureID != "shot" || result.Bounds != (v1.Rect{X: -45, Y: 12, Width: 2, Height: 2}) || len(h.requestsShot) != 2 || h.requestsShot[1].Region != (v1.Rect{}) {
		t.Fatal(out)
	}
	r.call(1, "screenshot", "--out", dest, "job-3")
	dest = filepath.Join(dir, "failed")
	for i, fault := range []string{"stale", "wrong", "truncated", "conflict"} {
		h.change = fault
		out, _ = r.call(1, "screenshot", "--out", dest, "--json", "job-3")
		if _, err := os.Stat(dest); !errors.Is(err, os.ErrNotExist) || strings.Contains(out, `"captureId"`) || len(h.requestsShot) != 3+i {
			t.Fatal("published blocked snapshot or retried", out)
		}
	}
	if !strings.Contains(out, "--plain") {
		t.Fatal(out)
	}
	r.call(0, "screenshot", "--plain", "--out", dest, "job-3")
	if len(h.requestsShot) != 6 {
		t.Fatal("plain inspection requested input capability")
	}
}

func TestInputMark(t *testing.T) {
	r, h := controlled(t)
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "current.png"), filepath.Join(dir, "preview.png")
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 42, 42))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	r.call(0, "mark", "--help")
	response, _ := r.call(2, "mark", "--at", "-3,3", "--json", src)
	if !json.Valid([]byte(response)) {
		t.Fatal(response)
	}
	r.call(2, "mark", "--at", "4,3", "--at", "5,6", "--out", dst, src)
	r.call(1, "mark", "--at", "42,1", "--out", dst, src)
	r.call(0, "mark", "--at", "20,20", "--out", dst, src)
	r.call(1, "mark", "--at", "20,20", "--out", src, src)
	marked, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(marked))
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, alpha := img.At(20, 29).RGBA()
	original, _ := os.ReadFile(src)
	if alpha == 0 || !bytes.Equal(original, b.Bytes()) || h.lookups != 0 {
		t.Fatal("wrong local preview")
	}
}
