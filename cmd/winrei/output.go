package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/client"
	"github.com/skt-t1-byungi/winrei/internal/contract"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

type console struct {
	out, err     io.Writer
	width        func() int // of the terminal behind err, 0 without one
	json, raw    bool
	plainCapture bool
	cmd          string
	options      []string       // as typed, for a command to run next
	argv         []string       // the program and its arguments
	target       string         // the PC as named by the user
	ran          bool           // the PC comes from the record of a command
	pc           devices.Device // empty until it is known
	page         func() uint32  // asks the PC for the code page of its console
}

// A notice is what WinRei itself says. Its first line starts with winrei: and
// the others are indented, so that nobody takes them for a program's output.
type notice struct {
	text  string
	rows  [][]string
	hints []string
	facts map[string]any // for --json only
}

func (n notice) print(w io.Writer) {
	fmt.Fprintf(w, "winrei: %s\n", n.text)
	var widths []int
	for _, row := range n.rows {
		for i, cell := range row {
			if i == len(widths) {
				widths = append(widths, 0)
			}
			widths[i] = max(widths[i], columns(cell))
		}
	}
	for _, row := range n.rows {
		var line strings.Builder
		for i, cell := range row {
			line.WriteString(pad(cell, widths[i]) + "   ")
		}
		fmt.Fprintf(w, "  %s\n", strings.TrimRight(line.String(), " "))
	}
	for _, hint := range n.hints {
		fmt.Fprintf(w, "  %s\n", hint)
	}
}

func (n *notice) hint(format string, a ...any) { n.hints = append(n.hints, fmt.Sprintf(format, a...)) }

func (n notice) message() string { return strings.Join(append([]string{n.text}, n.hints...), " ") }

func (c *console) encode(v any) int {
	if json.NewEncoder(c.out).Encode(v) != nil {
		return 1
	}
	return 0
}

// answer gives the result of a command, as v with --json.
func (c *console) answer(v any, n notice) int {
	if c.json {
		return c.encode(v)
	}
	n.print(c.out)
	return 0
}

func (c *console) fail(code string, e error) int {
	code, n := c.explain(code, e)
	return c.stop(code, n)
}

func (c *console) stop(code string, n notice) int {
	if c.json {
		v := map[string]any{"error": code, "message": n.message()}
		if c.pc.ID != "" {
			v["pc"] = c.name()
		}
		maps.Copy(v, n.facts)
		c.encode(v)
	} else {
		n.print(c.err)
	}
	if code == "usage" {
		return 2
	}
	return 1
}

// label shows a name from elsewhere on one line. It stays recognizable if it
// contains characters that a terminal would obey or not show.
func label(s string) string {
	if s == "" || strings.IndexFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 || !utf8.ValidString(s) {
		return strconv.Quote(s)
	}
	return s
}

func pcName(d devices.Device) string {
	if d.Alias == "" && d.ID == "" {
		return "the PC"
	}
	return label(cmp.Or(d.Alias, d.ID))
}

// name is what programs get.
func (c *console) name() string { return cmp.Or(c.pc.Alias, c.pc.ID) }

func title(d devices.Device) string {
	if d.Arch == "" {
		return pcName(d)
	}
	return fmt.Sprintf("%s (%s)", pcName(d), label(d.Arch))
}

// labels names the first files of a list, which can be long.
func labels(names []string, most int) string {
	var shown []string
	for _, name := range names[:min(len(names), most)] {
		shown = append(shown, label(name))
	}
	if more := len(names) - len(shown); more > 0 {
		shown = append(shown, fmt.Sprintf("%d more", more))
	}
	return strings.Join(shown, ", ")
}

// sentence shows an error that has no text of its own here.
func sentence(text string) string {
	text, _ = hide(printable([]byte(text)))
	text = strings.Join(strings.FieldsFunc(text, func(r rune) bool { return r == '\n' }), "; ")
	first, size := utf8.DecodeRuneInString(text)
	return string(unicode.ToUpper(first)) + strings.TrimSuffix(text[size:], ".") + "."
}

var bare = regexp.MustCompile(`^[\w@%+:,./-][\w@%+:,./=-]*$`)

// quote makes one argument for the shell of this Mac.
func quote(s string) string {
	switch {
	case bare.MatchString(s):
		return s
	case strings.IndexFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0:
		q := strconv.Quote(s)
		return "$'" + strings.ReplaceAll(q[1:len(q)-1], "'", `\'`) + "'"
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func command(words ...string) string {
	line := "winrei"
	for _, w := range words {
		line += " " + quote(w)
	}
	return line
}

// short is what the next command needs of an ID.
func short(id string) string {
	for n := 6; n < len(id); n++ {
		if _, err := activity.Expand(id[:n]); !isAmbiguous(err) {
			return id[:n]
		}
	}
	return id
}

func isAmbiguous(err error) bool {
	_, ok := errors.AsType[activity.Ambiguous](err)
	return ok
}

func count(n int, one string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %ss", n, one)
}

func caption(v client.Window) string {
	if v.Title == "" {
		return "no title"
	}
	return label(v.Title)
}

func size(width, height int) string { return fmt.Sprintf("%d × %d", width, height) }

// table lists PCs by name. Equal names need the ID.
func table(list []devices.Device, main string) (rows [][]string) {
	seen := map[string]int{}
	for _, d := range list {
		seen[d.Alias]++
	}
	for _, d := range list {
		row := []string{pcName(d), deviceState(d.State)}
		if d.ID == main {
			row[1] += ", default"
		}
		if seen[d.Alias] > 1 && d.Alias != "" {
			row = append(row, d.ID)
		}
		rows = append(rows, row)
	}
	return rows
}

func deviceState(state string) string {
	switch state {
	case "identity-changed":
		return "another PC answered"
	case "denied":
		return "does not accept this Mac"
	case "", "unknown":
		return "not checked"
	}
	return label(state)
}

// explain says what went wrong and what to do about it. The codes are stable.
func (c *console) explain(code string, e error) (string, notice) {
	var n notice
	name := pcName(c.pc)
	start := name // of a sentence
	if c.pc.ID == "" {
		start = "The PC"
	}
	starts := c.cmd == "run" || c.cmd == "exec"
	say := func(format string, a ...any) {
		n.text = fmt.Sprintf(format, a...)
		if starts {
			n.text += " Nothing ran."
		}
	}
	if many, ok := errors.AsType[activity.Ambiguous](e); ok {
		n.text = "Several commands have an ID that starts like this. Use more of it."
		n.rows = jobRows(many, nil, true)
		var ids []string
		for _, job := range many {
			ids = append(ids, cmp.Or(job.RunID, job.RequestID))
		}
		n.facts = map[string]any{"matches": ids}
		return "wrong-scope", n
	}
	if choose, ok := errors.AsType[client.Choose](e); ok {
		n.facts = map[string]any{"windows": choose.Windows}
		if len(choose.Windows) == 0 {
			n.text = noWindow
			n.hint("It may still be starting. Run this again in a moment.")
			return code, n
		}
		n.text = fmt.Sprintf("The app has %s. Choose one with --window.", count(len(choose.Windows), "window"))
		n.rows = windowRows(choose.Windows)
		return code, n
	}
	if choice, ok := errors.AsType[devices.Choice](e); ok {
		n.rows = table(choice.PCs, "")
		list := []map[string]string{}
		for _, d := range choice.PCs {
			list = append(list, map[string]string{"id": d.ID, "name": d.Alias, "state": d.State})
		}
		n.facts = map[string]any{"pcs": list}
	}
	switch {
	case errors.Is(e, context.Canceled):
		say("Stopped.")
	case errors.Is(e, devices.ErrNoDevices):
		code, n.text = "no-device", "No PC is connected."
		n.hint("Connect one in the WinRei app.")
	case errors.Is(e, devices.ErrAmbiguous) && c.target != "":
		code = "ambiguous"
		say("Several PCs are named %s.", label(c.target))
		n.hint("Use the ID instead, or give one another name in the WinRei app.")
	case errors.Is(e, devices.ErrAmbiguous), errors.Is(e, devices.ErrNoDefault):
		code = "ambiguous"
		say("Several PCs are connected and none is the default.")
		n.hint("Use one now: %s", c.withTarget())
		n.hint("Always use one: winrei default NAME")
	case errors.Is(e, devices.ErrNotFound) && c.ran:
		n.text, n.rows = "The PC that ran this is not connected any more.", nil
	case errors.Is(e, devices.ErrNotFound) && c.target != "":
		say("No connected PC is named %s.", label(c.target))
	case errors.Is(e, devices.ErrNotFound):
		say("The PC chosen for this project is not connected any more.")
		n.hint("Use one now: %s", c.withTarget())
		n.hint("Always use one here: winrei map NAME")
	case errors.Is(e, devices.ErrProtocol):
		code = "host-unavailable"
		say("%s", sentence(e.Error()))
	case errors.Is(e, client.ErrUnavailable):
		code = "host-unavailable"
		say("WinRei cannot reach %s.", name)
	case errors.Is(e, devices.ErrProbeUnknown):
		code = "probe-unknown"
		say("%s", sentence(e.Error()))
	case errors.Is(e, devices.ErrCheckRequired):
		code = "check-required"
		say("%s has not passed its check yet.", start)
		n.hint("Check it: %s", command("inspect", "--target", cmp.Or(c.pc.Alias, "NAME")))
	case errors.Is(e, devices.ErrPairPaused):
		code, n.text = "paused", "Access is paused on the PC."
		n.hint("Press ‘Resume access’ in WinRei Host on that PC and pair again with a new code.")
	case errors.Is(e, devices.ErrPaused):
		code = "paused"
		say("Access is paused on %s.", name)
		n.hint("Press ‘Resume access’ in WinRei Host on that PC.")
	case errors.Is(e, devices.ErrIdentity):
		code, n.text = "identity-changed", fmt.Sprintf("Another PC answered instead of %s. Nothing was sent.", name)
		n.hint("If you reinstalled that PC, reconnect it in the WinRei app.")
	case errors.Is(e, devices.ErrOffline):
		code = "offline"
		say("%s did not answer.", start)
		n.hint("Check that it is on and on the same network as this Mac.")
	case errors.Is(e, devices.ErrNoKey):
		code = "denied"
		say("This copy of WinRei cannot use its key for %s.", name)
		n.hint("Remove this Mac in WinRei Host on that PC. Then connect the PC again in the WinRei app.")
	case errors.Is(e, devices.ErrDenied):
		code = "denied"
		say("%s does not accept this Mac.", start)
		n.hint("Connect it again in the WinRei app.")
	case errors.Is(e, client.ErrDesktop) && starts:
		code, n.text = "desktop-unavailable", fmt.Sprintf("%s is locked or nobody is signed in. The app was not started.", start)
		n.hint("Unlock the PC and run this again. Commands without --gui still work.")
	case errors.Is(e, client.ErrDesktop):
		code, n.text = "desktop-unavailable", fmt.Sprintf("%s is locked, so its windows cannot be captured. The app is still running.", start)
		n.hint("Unlock the PC and run this again.")
	case errors.Is(e, client.ErrScope):
		code = "wrong-scope"
		say("This ID does not belong to a command of this project on %s.", name)
		n.hint("Recent commands: winrei jobs")
	case errors.Is(e, activity.ErrNoRecord):
		code = "wrong-scope"
		say("No command on this Mac has this ID.")
		n.hint("Recent commands: winrei jobs")
	case errors.Is(e, client.ErrReplace):
		code, n.text = "unsafe-replacement", "There is not exactly one running copy of this app to replace. Nothing was started."
		n.hint("Look for it: winrei jobs")
	case errors.Is(e, client.ErrLogStart):
		n.text = "The PC kept only the end of this log."
	case errors.Is(e, client.ErrOldHost):
		n.text = fmt.Sprintf("This is the start of the log. WinRei on %s is too old to keep the end. Update it there.", name)
	case errors.Is(e, client.ErrLogEnd):
		n.text = "The end of this log may be missing."
	case errors.Is(e, client.ErrNoForce):
		n.text = fmt.Sprintf("WinRei on %s is too old to end a command. Nothing was changed. Update it there.", name)
	case errors.Is(e, client.ErrNotStopped):
		n.text = fmt.Sprintf("%s did not confirm that everything ended. Some of its processes may still run.", start)
	case errors.Is(e, client.ErrUnknown):
		n.text = fmt.Sprintf("Lost the connection to %s. The result is not known.", name)
		n.hint("Do not run the command again yet. Check: winrei jobs")
	case starts && errors.Is(e, client.ErrReceipt):
		say("This Mac could not save the job record.")
		n.hint("Check write access to ~/Library/Application Support/WinRei/activity.")
	case errors.As(e, new(client.Leftover)):
		left, _ := errors.AsType[client.Leftover](e)
		say("The last command has ended, but this project is still in use on %s.", name)
		n.hint("Something it started may still run. End that: winrei cancel --force %s", short(left.RunID))
		n.hint("Unsaved work in it is lost.")
	case errors.Is(e, sshwire.Fault("busy")):
		say("Another command still uses this project on %s.", name)
		n.hint("Wait for it, or find and cancel it: winrei jobs")
		n.hint("If its result stays unknown, only a restart of the PC frees the project. Save open work there first.")
	case errors.Is(e, sshwire.Fault("unavailable")) && c.cmd == "screenshot":
		say("%s could not capture this window. The app is still running.", start)
		n.hint("The window may be empty, minimized, protected or not responding, or the display of the PC is off.")
		n.hint("Look at it on the PC and run this again.")
	case errors.Is(e, sshwire.Fault("limit")):
		say("This is more than WinRei transfers at once.")
	case errors.Is(e, sshwire.Fault("unsupported")):
		say("WinRei on %s is too old for this. Update it there.", name)
	case errors.Is(e, sshwire.ErrConnection), errors.Is(e, io.EOF), errors.Is(e, io.ErrUnexpectedEOF):
		say("The connection to %s was lost.", name)
	default:
		if fault, ok := errors.AsType[sshwire.Fault](e); ok {
			say("%s refused this: %s.", start, label(string(fault)))
		} else {
			say("%s", sentence(e.Error()))
		}
	}
	return code, n
}

// withTarget repeats the command of the user with a place for a PC.
func (c *console) withTarget() string {
	words := append([]string{c.cmd, "--target", "NAME"}, c.options...)
	if len(c.argv) > 0 {
		words = append(append(words, "--"), c.argv...)
	}
	return command(words...)
}

func verdict(code uint32) string {
	switch {
	case code == 0:
		return "succeeded"
	case code >= 1<<31: // Windows names its own failures in hexadecimal
		return fmt.Sprintf("failed (exit 0x%X)", code)
	}
	return fmt.Sprintf("failed (exit %d)", code)
}

// tail shows the end of what the PC sent, and says what is missing before it.
func tail(s contract.Stream, keptStart bool, page func() uint32) (text, missing string, secrets int) {
	b := s.Bytes
	if len(b) == 0 {
		return "", "", 0 // the PC keeps the output of an ended command in its log
	}
	cutStart := s.Truncated && !keptStart
	if cutStart {
		b = withoutCutStart(b)
	} else if s.Truncated {
		b = withoutCutEnd(b)
	}
	text, _ = hide(printable(readable(b, page)))
	text, lines, inside := excerpt(text)
	secrets = strings.Count(text, hidden)
	switch {
	case lines == 0 && (inside || cutStart):
		missing = "… the start is not shown"
	case inside || cutStart:
		missing = fmt.Sprintf("… %d+ earlier lines not shown", lines)
	case lines > 0:
		missing = fmt.Sprintf("… %s not shown", count(lines, "earlier line"))
	}
	return text, missing, secrets
}

func (c *console) receipt(ctx context.Context, o client.Outcome, e error, opt client.Options) int {
	r := o.Result
	if conflicts, ok := errors.AsType[workspace.Conflicts](e); ok {
		return c.conflict(r.RequestID, conflicts)
	}
	if r.State == "" || e != nil && r.State == contract.TransferFailed && r.Reason == "" {
		code := cmp.Or(string(r.State), "operation")
		if ctx.Err() != nil {
			e = ctx.Err()
		}
		return c.fail(code, cmp.Or(e, errors.New("missing outcome")))
	}
	status := map[string]any{"state": r.State, "pc": cmp.Or(o.PC, c.name()), "request": r.RequestID, "device": r.DeviceID, "workspace": r.WorkspaceID, "sent": o.Sent, "deleted": o.Deleted}
	for key, value := range map[string]string{"run": r.RunID, "arch": o.Arch, "requestedArch": o.RequestedArch, "input": r.VerifiedInputID} {
		if value != "" {
			status[key] = value
		}
	}
	code := 1
	n := c.outcome(ctx, r, opt)
	if r.State == contract.Running {
		code = 0
		if opt.Live {
			status["live"] = true
			n.hint("Send edits: winrei sync --watch %s", short(r.RunID))
		}
		if opt.Input {
			status["mode"] = "input"
		}
	}
	evidence := false // whether --raw has something to say
	if x := r.Exit; x != nil {
		code = int(x.Code)
		if code > 255 {
			code = 1
		}
		status["exitCode"], status["elapsedMs"] = x.Code, x.Elapsed.Milliseconds()
		if x.LogRef != "" {
			status["logRef"] = x.LogRef
		}
		cut, incomplete, secrets := false, false, 0
		if o.NoTail && (x.Stdout.Truncated || x.Stderr.Truncated) {
			n.hint("The end is missing. WinRei on %s is too old to keep it. Update it there.", pcName(c.pc))
			status["endMissing"] = true
		}
		for _, s := range []struct {
			name   string
			stream contract.Stream
			dst    io.Writer
		}{{"stdout", x.Stdout, c.out}, {"stderr", x.Stderr, c.err}} {
			missing := s.stream.Truncated
			if c.raw {
				if _, err := s.dst.Write(s.stream.Bytes); err != nil {
					return 1
				}
			} else {
				text, note, found := tail(s.stream, o.NoTail, c.page)
				status[s.name], missing, secrets = text, missing || note != "", secrets+found
				if !c.json {
					if note != "" {
						fmt.Fprintf(c.err, "winrei: %s\n", note)
					}
					if text != "" {
						fmt.Fprintln(s.dst, strings.TrimSuffix(text, "\n"))
					}
				}
			}
			if missing {
				status[s.name+"Truncated"], cut = true, true
			}
			if s.stream.Incomplete {
				status[s.name+"Incomplete"], incomplete = true, true
			}
		}
		if cut {
			if x.LogRef == "" {
				n.hint("The PC kept no log of the rest.")
			} else if c.raw {
				n.hint("All output: winrei logs --raw %s", short(r.RunID))
			} else {
				n.hint("All output: winrei logs %s", short(r.RunID))
			}
		}
		if secrets > 0 {
			status["hidden"] = secrets
			n.hint("%s", c.secrets(secrets, r.RunID, x.LogRef != ""))
		}
		if incomplete {
			n.hint("The PC could not read all of the output.")
			code = max(code, 1)
		}
		evidence = cut || incomplete
		if x.Code != 0 && len(o.Withheld) > 0 {
			status["withheld"] = o.Withheld
			n.hint("Not sent, may hold secrets: %s", labels(o.Withheld, 3))
			n.hint("Details: winrei preview")
		}
	}
	if len(opt.Allow) > 0 && r.RunID != "" {
		n.hint("Sent this once: %s", labels(opt.Allow, 3))
	}
	if r.Reason != "" {
		status["reason"], _ = hide(printable([]byte(r.Reason)))
	}
	if e != nil {
		code = 1
		if !errors.Is(e, client.ErrUnknown) || errors.Is(e, client.ErrReceipt) {
			evidence = true
			status["warning"] = "receipt or cleanup incomplete; do not resubmit"
			n.hint("This Mac could not finish its record of this command. Do not run it again.")
		}
	}
	if c.json {
		if r.Exit == nil && r.State != contract.Running {
			status["message"] = n.message()
		}
		if c.encode(status) != 0 {
			return 1
		}
	} else if !c.raw || r.Exit == nil || evidence {
		n.print(c.err)
	}
	return code
}

// secrets says it once. Only a person at a terminal learns how to see them,
// so that agents are not led to the hidden values.
func (c *console) secrets(n int, run string, logged bool) string {
	text := count(n, "secret value") + " hidden."
	if logged && c.width() > 0 {
		text += " Show: winrei logs --raw " + short(run)
	}
	return text
}

// outcome is the result in one line, and what to do unless it is final.
func (c *console) outcome(ctx context.Context, r contract.Result, opt client.Options) (n notice) {
	name, program := pcName(c.pc), "The program"
	if opt.Program != "" {
		program = label(opt.Program)
	}
	switch r.State {
	case contract.Exited:
		n.text = fmt.Sprintf("%s · %s · %s", title(c.pc), verdict(r.Exit.Code), took(r.Exit.Elapsed))
	case contract.Running:
		switch {
		case opt.GUI:
			n.text = title(c.pc) + " · app started"
			if opt.Replace {
				n.text += ", the earlier one was closed"
			}
			if opt.Input {
				n.text += " · physical input enabled"
				n.hint("Inspect it: winrei screenshot --out NEW.png --json %s", short(r.RunID))
			} else if opt.Control {
				n.hint("Inspect it: winrei elements %s", short(r.RunID))
			} else {
				n.hint("Capture it: winrei screenshot --out NEW.png %s", short(r.RunID))
			}
		case opt.Background:
			n.text = title(c.pc) + " · running in the background"
			n.hint("Check: winrei status %s", short(r.RunID))
		default:
			n.text = title(c.pc) + " · running"
		}
	case contract.Cancelled:
		n.text = title(c.pc) + " · canceled"
	case contract.Interrupted:
		n.text = title(c.pc) + " · interrupted, result unknown"
		if r.Reason != "" {
			n.hint("%s", sentence(r.Reason))
		}
	case contract.Unknown:
		id := short(r.RequestID)
		switch {
		case ctx.Err() != nil:
			n.text = fmt.Sprintf("Stopped waiting. The command may still be running on %s.", name)
			n.hint("Check: winrei status %s", id)
			n.hint("End it: winrei cancel %s", id)
			return n
		case opt.Program == "":
			n.text = fmt.Sprintf("%s could not say what became of this command. It may still be running.", name)
		default:
			n.text = fmt.Sprintf("Lost the connection to %s. The command may still be running there.", name)
		}
		n.hint("Do not run it again yet. Check: winrei status %s", id)
	case contract.LaunchFailed:
		switch r.Reason {
		case contract.BatchFile:
			n.text = fmt.Sprintf("%s is a batch file on Windows and needs cmd. Nothing ran.", program)
			if len(c.argv) > 0 {
				line, whole := c.withCmd()
				n.hint("Use: %s", line)
				if !whole {
					n.hint("cmd reads & | < > ^ %% ! and quotes in arguments as its own syntax.")
				}
			}
		case contract.ProgramNotFound:
			n.text = fmt.Sprintf("%s was not found on %s. Nothing ran.", program, name)
			n.hint("Check the name, or install it on the PC.")
		case contract.NotStarted:
			n.text = fmt.Sprintf("Windows on %s could not start %s. Nothing ran.", name, program)
		default:
			n.text = fmt.Sprintf("%s could not be started on %s. Nothing ran.", program, name)
			n.hint("%s", sentence(r.Reason))
		}
	default:
		n.text = fmt.Sprintf("The command did not start on %s.", name)
		n.hint("%s", sentence(cmp.Or(r.Reason, string(r.State))))
	}
	return n
}

// withCmd repeats the command of the user through cmd. It leaves out arguments
// that cmd would not pass on as they are.
func (c *console) withCmd() (line string, whole bool) {
	program := strings.ReplaceAll(c.argv[0], "/", `\`)
	words := append(append([]string{c.cmd}, c.options...), "--", "cmd", "/c")
	if strings.ContainsAny(program, " \t") {
		words = append(words, "call") // or cmd removes the quotes around it
	}
	words = append(words, program)
	if strings.ContainsAny(strings.Join(c.argv, ""), "&|<>^%!\"\r\n") {
		return command(words...) + " ...", false
	}
	return command(append(words, c.argv[1:]...)...), true
}
