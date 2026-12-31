package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/skt-t1-byungi/winrei/internal/client"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
)

func fullHelp() string {
	if !v1.ControlEnabled {
		return helpAll
	}
	s := strings.Replace(helpAll, "  status ID               ", "  status [--action A] ID  ", 1)
	return strings.Replace(s, "\nFiles\n", `
UI Automation (development builds)
  --gui --control                                 Allow interaction for this run or exec
  elements [--window W] [--role ROLE] [--name TEXT] [--automation-id KEY] ID
  set TARGET (--value-stdin | --checked on|off) [WATCH] ID
  invoke TARGET [WATCH] ID
    TARGET   [--window W] --element E    or    --window W --automation-id KEY
    WATCH    --watch E --wait D          Observe a change for 1ms to 5s

Files
`, 1)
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
	} else {
		q.Kind = fs.Name()
		fs.StringVar(&q.Selection.WindowID, "window", "", "window ID")
		fs.StringVar(&u.automationID, "automation-id", "", "exact automation ID")
		if q.Kind == "elements" {
			fs.StringVar(&u.role, "role", "", "exact role")
			fs.StringVar(&u.name, "name", "", "exact name")
		} else {
			fs.StringVar(&q.Element, "element", "", "observed element ID")
			fs.StringVar(&q.Watch, "watch", "", "observe changes to this element")
			fs.DurationVar(&u.wait, "wait", 0, "how long to watch")
			if q.Kind == "set" {
				fs.StringVar(&q.Value, "checked", "", "on or off")
				fs.BoolVar(&u.stdin, "value-stdin", false, "read a UTF-8 value")
			}
		}
	}
	fs.VisitAll(func(f *flag.Flag) {
		if fs.Name() != "status" || f.Name == "action" {
			f.Value = &onceFlag{Value: f.Value}
		}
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
			if f, ok := in.(*os.File); ok {
				if info, err := f.Stat(); err != nil || info.Mode()&os.ModeCharDevice != 0 {
					return "Pipe the value or redirect a file."
				}
			}
			b, err := readLimited(ctx, in, 4097)
			defer clear(b)
			if err != nil || len(b) > 4096 || !utf8.Valid(b) || strings.ContainsRune(string(b), 0) {
				return "Pipe up to 4096 bytes of UTF-8 without NUL."
			}
			q.Kind, q.Value = "value", string(b)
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
		if hint := controlHint(err); hint != "" {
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
