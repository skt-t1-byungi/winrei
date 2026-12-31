package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/skt-t1-byungi/winrei/internal/client"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
)

func fullHelp() string {
	all := helpAll
	if v1.SyncEnabled {
		all = strings.Replace(all, "  status ID ", `    --live               run only: let sync update a --background or --gui job
  sync [--watch] ID                               Send edits once or keep watching
    Ctrl-C stops watching. The program continues. --json writes one line per update.
  status ID `, 1)
	}
	if !v1.ControlEnabled {
		return all
	}
	return strings.NewReplacer(
		"  status ID               ", "  status [--action A] ID  ",
		"run only: open an app, or replace the copy that is open", "Open an app. exec needs --control and cannot replace.",
		"screenshot [--window W] --out FILE ID           Capture one", "screenshot [--window W] [--region X,Y,W,H | --plain] --out FILE ID",
		"The first six characters of an ID are enough.", "You can shorten a run ID. Give full window, element, capture and action IDs.",
		"\nFiles\n", `
UI Automation (development builds)
  --gui --control                                 Allow UI Automation for this run or exec
  elements [--window W] [--role ROLE] [--name TEXT] [--automation-id KEY] ID
  set TARGET (--value-stdin | --checked on|off) [WATCH] ID
  invoke TARGET [WATCH] ID
    TARGET   [--window W] --element E    or    --window W --automation-id KEY
    WATCH    --watch E --wait D          Observe a change for 1ms to 5s

Physical input (development builds)
  --gui --control --input                         Also allow mouse and keyboard input
  mark --at X,Y --out COPY FILE                  Preview a point on a local PNG
  click [--window W] POINT [--button left|right|double] ID
  hover [--window W] POINT ID
  scroll [--window W] POINT (--down N | --up N) ID
  drag [--window W] --capture C --from X,Y --to X,Y ID
  press [--window W] KEY ID
  type [--window W] --element E --value-stdin ID
    POINT    --element E    or    --capture C --at X,Y in the original PNG
    KEY      Ctrl+S, Ctrl+A, Enter, Escape, Tab, Left, Right, Up, Down, Backspace, Space
    N        1 to 10 wheel steps
    type     1 to 256 UTF-8 bytes without control characters, focused edit only
    screenshot --json gives a capture ID on input runs or with --region on
    controlled runs. A capture lasts at most 60 seconds. A new snapshot
    or action replaces it. Use --plain for inspection without a capture ID.
    The target must already be in front. Leave the test desktop idle.
    Stop with Host Pause. A dispatch receipt does not verify the result.

Files
`).Replace(all)
}

// The flag package otherwise accepts a second target and silently drops
// the first. Repeated --exclude and --allow-once still work on run.
type onceFlag struct {
	flag.Value
	set bool
}

func (f *onceFlag) Set(s string) error {
	if f.set {
		return errors.New("give this option once")
	}
	f.set = true
	return f.Value.Set(s)
}

func (f *onceFlag) IsBoolFlag() bool {
	v, ok := f.Value.(interface{ IsBoolFlag() bool })
	return ok && v.IsBoolFlag()
}

type interactionOptions struct {
	q                        v1.Interaction
	role, name, automationID string
	stdin                    bool
	wait                     time.Duration
}

func (u *interactionOptions) flags(fs *flag.FlagSet) {
	q := &u.q
	if fs.Name() == "status" {
		fs.StringVar(&q.ActionID, "action", "", "check delivery of this action")
		f := fs.Lookup("action")
		f.Value = &onceFlag{Value: f.Value}
		return
	}
	q.Kind = fs.Name()
	fs.StringVar(&q.Selection.WindowID, "window", "", "window ID")
	if !q.Physical() {
		fs.StringVar(&u.automationID, "automation-id", "", "exact automation ID")
	}
	switch q.Kind {
	case "elements":
		fs.StringVar(&u.role, "role", "", "exact role")
		fs.StringVar(&u.name, "name", "", "exact name")
	case "set", "invoke":
		fs.StringVar(&q.Watch, "watch", "", "observe changes to this element")
		fs.DurationVar(&u.wait, "wait", 0, "how long to watch")
		if q.Kind == "set" {
			fs.StringVar(&q.Value, "checked", "", "on or off")
		}
	case "click", "hover", "scroll", "drag":
		fs.StringVar(&q.Input.CaptureID, "capture", "", "capture ID")
		if q.Kind == "drag" {
			fs.Func("from", "start pixel", pixels(&q.Input.X, &q.Input.Y))
			fs.Func("to", "end pixel", pixels(&q.Input.ToX, &q.Input.ToY))
		} else {
			fs.Func("at", "pixel in the original PNG", pixels(&q.Input.X, &q.Input.Y))
		}
		switch q.Kind {
		case "click":
			fs.StringVar(&q.Value, "button", "left", "left, right or double")
		case "scroll":
			fs.StringVar(&q.Value, "up", "", "wheel steps up")
			fs.StringVar(&q.Value, "down", "", "wheel steps down")
		}
	}
	switch q.Kind {
	case "set", "invoke", "type", "click", "hover", "scroll":
		fs.StringVar(&q.Element, "element", "", "observed element ID")
	}
	if q.Kind == "set" || q.Kind == "type" {
		fs.BoolVar(&u.stdin, "value-stdin", false, "read a UTF-8 value")
	}
	oncePerFlag(fs)
}

func oncePerFlag(fs *flag.FlagSet) {
	fs.VisitAll(func(f *flag.Flag) {
		f.Value = &onceFlag{Value: f.Value}
	})
}

func (u *interactionOptions) check(ctx context.Context, in io.Reader, given map[string]bool) string {
	q := &u.q
	if given["action"] {
		if !v1.ValidRun(q.ActionID) {
			return "Give a full action ID."
		}
		q.Kind = "status"
		return ""
	}
	if given["window"] && !v1.ValidRun(q.Selection.WindowID) {
		return "Give a current window ID."
	}
	if q.Physical() {
		return u.checkInput(ctx, in, given)
	}
	if given["automation-id"] && (u.automationID == "" || len(u.automationID) > 256 || !utf8.ValidString(u.automationID)) {
		return "Give an automation ID of 1 to 256 bytes."
	}
	if q.Kind == "elements" {
		if given["name"] && u.name == "" || given["role"] && u.role == "" {
			return "Give a nonempty name or role."
		}
		return ""
	}
	if given["element"] == given["automation-id"] || given["element"] && !v1.ValidRun(q.Element) {
		return "Choose one --element or --automation-id."
	}
	if given["automation-id"] && !given["window"] {
		return "--automation-id needs --window for an action."
	}
	q.AutomationID = u.automationID
	if given["watch"] != given["wait"] || given["watch"] && (!v1.ValidRun(q.Watch) || u.wait < time.Millisecond || u.wait > 5*time.Second || u.wait%time.Millisecond != 0) {
		return "Use --watch with --wait from 1ms to 5s in whole milliseconds."
	}
	q.WaitMS = int(u.wait.Milliseconds())
	if q.Kind == "set" {
		if given["checked"] == given["value-stdin"] || !u.stdin && q.Value != "on" && q.Value != "off" {
			return "Give --value-stdin or --checked on|off."
		}
		q.Kind = "checked"
		if u.stdin {
			q.Kind = "value"
			return u.readValue(ctx, in, 4096)
		}
	}
	return ""
}

func (u *interactionOptions) readValue(ctx context.Context, in io.Reader, limit int64) string {
	if f, ok := in.(*os.File); ok {
		if info, err := f.Stat(); err != nil || info.Mode()&os.ModeCharDevice != 0 {
			return "Pipe the value or redirect a file."
		}
	}
	b, err := readLimited(ctx, in, limit+1)
	defer clear(b)
	if err != nil || int64(len(b)) > limit || !utf8.Valid(b) || strings.ContainsRune(string(b), 0) {
		return fmt.Sprintf("Pipe up to %d bytes of UTF-8 without NUL.", limit)
	}
	u.q.Value = string(b)
	return ""
}

func pixels(fields ...*int32) func(string) error {
	return func(s string) error {
		for i, p := range fields {
			part, rest, more := strings.Cut(s, ",")
			n, err := strconv.ParseUint(part, 10, 31)
			if err != nil || more != (i < len(fields)-1) {
				return fmt.Errorf("give %d comma-separated nonnegative pixel counts", len(fields))
			}
			*p, s = int32(n), rest
		}
		return nil
	}
}

func (u *interactionOptions) checkInput(ctx context.Context, in io.Reader, given map[string]bool) string {
	q := &u.q
	switch q.Kind {
	case "type":
		if !u.stdin || !v1.ValidRun(q.Element) {
			return "Give --element and --value-stdin for a focused edit."
		}
		if problem := u.readValue(ctx, in, 256); problem != "" {
			return problem
		}
		if !q.ValidInput() {
			return "Pipe 1 to 256 bytes of UTF-8 without control characters."
		}
	case "press":
		if !q.ValidInput() {
			return "Give one supported key before the run ID."
		}
	case "drag":
		if !given["from"] || !given["to"] || !q.ValidInput() {
			return "Give --capture with distinct --from and --to pixels in the original PNG."
		}
	default:
		if given["element"] == given["capture"] || given["capture"] != given["at"] {
			return "Choose --element or --capture with --at."
		}
		if q.Kind == "scroll" {
			if given["up"] == given["down"] || strings.HasPrefix(q.Value, "-") {
				return "Give --up or --down with 1 to 10 wheel steps."
			}
			if given["down"] {
				q.Value = "-" + q.Value
			}
		}
		if !q.ValidInput() {
			return "Check the target ID, pixel coordinates (0 to 32767) and action options."
		}
	}
	return ""
}

func controlHint(err error) string {
	fault, _ := errors.AsType[sshwire.Fault](err)
	switch fault {
	case "busy":
		return "Another UI Automation request is in progress. Wait for it to finish, then inspect the window with winrei elements."
	case "conflict":
		return "Control stopped. Input on the PC may have changed. Leave the app open for its user."
	case "unavailable", "stale":
		return "The target may have changed, be protected or be ambiguous. Inspect it with winrei elements before continuing."
	}
	return ""
}

func (c *console) interact(ctx context.Context, cli client.Client, id string, u interactionOptions) int {
	r, err := cli.Interact(ctx, id, u.q)
	if err != nil && r.ActionID == "" {
		if u.q.Kind == "status" && (errors.Is(err, sshwire.Fault("stale")) || errors.Is(err, sshwire.Fault("not-found"))) {
			return c.stop("action-unknown", notice{
				text:  "No live record confirms delivery.",
				facts: map[string]any{"actionId": u.q.ActionID, "state": "unknown"},
				hints: []string{"Do not repeat the action. Check independent evidence such as the saved file."},
			})
		}
		if errors.Is(err, client.ErrReceipt) {
			return c.stop("receipt", notice{text: "Could not reserve this action. Nothing was sent.", hints: []string{"Check pendingAction in winrei jobs --json."}})
		}
		if errors.Is(err, client.ErrDesktop) {
			return c.stop("desktop-unavailable", notice{text: "The desktop is unavailable. No action was sent.", hints: []string{"Inspect the app after unlocking the PC."}})
		}
		if u.q.Kind == "elements" {
			if hint := controlHint(err); hint != "" {
				return c.stop("observation-unavailable", notice{text: "Cannot inspect the window.", hints: []string{hint}})
			}
		}
		return c.window(ctx, cli, id, "", err)
	}
	n := notice{text: title(c.pc) + " · " + r.State}
	facts := map[string]any{"pc": c.name(), "run": r.Selection.Target.RunID, "state": r.State}
	n.facts = facts
	if r.Selection.WindowID != "" {
		facts["window"] = r.Selection.WindowID
	}
	if r.ActionID != "" {
		facts["actionId"] = r.ActionID
		// A pending action or status lookup does not identify the original verb.
		if r.Selection.WindowID != "" && u.q.Kind != "status" {
			facts["kind"], facts["method"] = u.q.Kind, "uia"
			if u.q.Physical() {
				facts["method"] = "input"
			}
		}
	}
	if r.Change != "" {
		facts["change"] = r.Change
		n.text += " · " + r.Change
	}
	switch {
	case errors.Is(err, client.ErrReceipt):
		n.hint("This Mac could not finish its record. Do not repeat the action. Check: %s", command("status", "--action", r.ActionID, short(id)))
		return c.stop("receipt", n)
	case r.State == "unknown":
		n.hint("Do not repeat the action. Check: %s", command("status", "--action", r.ActionID, short(id)))
		return c.stop("action-unknown", n)
	case r.State == "rejected":
		if u.q.Input.CaptureID != "" && (errors.Is(err, sshwire.Fault("stale")) || errors.Is(err, sshwire.Fault("unavailable"))) {
			n.hint("The target may have changed or be covered. Discard these coordinates and inspect a fresh screenshot.")
		} else if hint := controlHint(err); hint != "" {
			n.hint("%s", hint)
		} else if err != nil {
			n.hint("%s", sentence(err.Error()))
		}
		return c.stop("action-rejected", n)
	case r.Change == "mismatch":
		n.hint("The checkbox did not reach the requested state. Do not toggle again. Inspect it with winrei elements %s", short(id))
		return c.stop("observation-mismatch", n)
	case r.Change == "timeout", r.Change == "unavailable":
		n.hint("Check the app before continuing: winrei elements %s", short(id))
		return c.stop("observation-"+r.Change, n)
	}
	if r.State == "observed" || len(r.Elements) > 0 {
		elements := []map[string]any{}
		for _, e := range r.Elements {
			e.Role, _ = hide(printable([]byte(e.Role)))
			e.Name, _ = hide(printable([]byte(e.Name)))
			// Never offer a transformed automation ID as an actionable selector.
			if clean, _ := hide(printable([]byte(e.AutomationID))); clean != e.AutomationID {
				e.AutomationID, e.Omitted = "", true
			}
			e.Value, _ = hide(printable([]byte(e.Value)))
			if _, secrets := hide(e.Name + "=" + e.Value + "\n" + e.AutomationID + "=" + e.Value); secrets > 0 && e.Value != "" {
				// Some providers mirror edit contents in the accessible name.
				e.Name = strings.ReplaceAll(e.Name, e.Value, hidden)
				e.Value = hidden
			}
			if r.State == "observed" && (u.role != "" && u.role != e.Role || u.name != "" && u.name != e.Name || u.automationID != "" && u.automationID != e.AutomationID) {
				continue
			}
			elements = append(elements, map[string]any{
				"id": e.ID, "role": e.Role, "name": e.Name, "automationId": e.AutomationID, "value": e.Value,
				"omitted": e.Omitted, "checked": e.Checked, "enabled": e.Enabled, "canSet": e.CanSet, "canToggle": e.CanToggle, "canInvoke": e.CanInvoke,
			})
			if len(n.rows) < 24 {
				n.rows = append(n.rows, elementRow(e))
			}
		}
		facts["elements"] = elements
		if r.State == "observed" {
			n.text = title(c.pc) + " · " + count(len(elements), "element")
		}
		if more := len(elements) - len(n.rows); more > 0 {
			n.hint("… %d more. Use --json or narrow the search.", more)
		}
	}
	return c.answer(facts, n)
}

func elementRow(e v1.Element) []string {
	var props []string
	if e.Omitted {
		props = append(props, "content-omitted")
	}
	if !e.Enabled {
		props = append(props, "disabled")
	}
	if e.Checked != "" {
		props = append(props, "checked="+e.Checked)
	}
	if e.CanSet {
		props = append(props, "set-value")
	}
	if e.CanToggle {
		props = append(props, "set-checked")
	}
	if e.CanInvoke {
		props = append(props, "invoke")
	}
	if e.AutomationID != "" {
		props = append(props, "automation-id="+strconv.Quote(e.AutomationID))
	}
	if utf8.RuneCountInString(e.Name) > 80 {
		e.Name = fmt.Sprintf("%.80s…", e.Name)
	}
	return []string{e.ID, label(e.Role), strconv.Quote(e.Name), strings.Join(props, " ")}
}

func (c *console) snapshot(ctx context.Context, cli client.Client, id, window, dest string, region v1.Rect) int {
	shot, err := cli.Snapshot(ctx, id, window, dest, region)
	if err != nil {
		if hint := controlHint(err); hint != "" || errors.Is(err, sshwire.Fault("unsupported")) {
			n := notice{text: "Cannot obtain a capture ID for this window."}
			if hint != "" {
				n.hint("%s", hint)
			}
			n.hint("For inspection only, use winrei screenshot --plain if the full window is in scope.")
			return c.stop("observation-unavailable", n)
		}
		if _, choose := errors.AsType[client.Choose](err); choose && region != (v1.Rect{}) {
			// The plain screenshot example in window would discard the crop.
			return c.fail("operation", err)
		}
		return c.window(ctx, cli, id, dest, err)
	}
	b := shot.Bounds
	n := notice{text: fmt.Sprintf("Saved %s · %s · capture %s", label(dest), size(int(b.Width), int(b.Height)), shot.CaptureID)}
	return c.answer(map[string]any{
		"pc": c.name(), "run": shot.Selection.Target.RunID, "window": shot.Selection.WindowID,
		"path": dest, "captureId": shot.CaptureID,
		"scalePercent": shot.ScalePercent, "lifetimeMs": v1.CaptureLifetime.Milliseconds(), "sha256": shot.PNG.SHA256,
		"bounds": map[string]int32{"x": b.X, "y": b.Y, "width": b.Width, "height": b.Height},
	}, n)
}

// mark stays local even when no PC has ever been paired.
func (c *console) mark(fs *flag.FlagSet, args []string) int {
	var x, y int32
	var dest string
	fs.Func("at", "original PNG pixel", pixels(&x, &y))
	fs.StringVar(&dest, "out", "", "new PNG")
	at := &onceFlag{Value: fs.Lookup("at").Value}
	fs.Lookup("at").Value = at
	fs.Lookup("out").Value = &onceFlag{Value: fs.Lookup("out").Value}
	c.json = slices.Contains(args, "--json")
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(c.out, fullHelp())
		return 0
	}
	if err != nil || !at.set || dest == "" || fs.NArg() != 1 {
		return c.usage("Choose a pixel, an original PNG and a new file.")
	}
	if err := client.Mark(fs.Arg(0), dest, image.Pt(int(x), int(y))); err != nil {
		return c.fail("preview", err)
	}
	return c.answer(map[string]any{"path": dest, "x": x, "y": y}, notice{text: fmt.Sprintf("Marked %d,%d in %s", x, y, label(dest))})
}
