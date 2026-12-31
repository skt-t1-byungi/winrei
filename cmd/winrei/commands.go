package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"image/png"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/client"
	"github.com/skt-t1-byungi/winrei/internal/contract"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/setup"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

// locate finds the job of an ID. Its record names the PC and the project, so
// the user can give the ID alone and from any directory.
func (c *console) locate(cli *client.Client, id string, given map[string]bool) (string, activity.Entry, error) {
	id, err := activity.Expand(id)
	if err != nil {
		return id, activity.Entry{}, err
	}
	list, err := activity.Recent()
	if err != nil {
		return id, activity.Entry{}, err
	}
	i := slices.IndexFunc(list, func(e activity.Entry) bool { return e.RequestID == id || e.RunID == id })
	if i < 0 {
		return id, activity.Entry{}, nil
	}
	if !given["target"] {
		cli.Target, c.ran = list[i].DeviceID, true
	}
	if !given["project"] && list[i].ProjectRoot != "" {
		cli.Root = list[i].ProjectRoot
	}
	return id, list[i], nil
}

func (c *console) list(store *devices.Store) int {
	list, err := store.List()
	if err != nil {
		return c.fail("operation", err)
	}
	if len(list) == 0 && !c.json {
		_, n := c.explain("", devices.ErrNoDevices)
		return c.answer(nil, n)
	}
	main, err := store.Default()
	if err != nil {
		return c.fail("operation", err)
	}
	return c.answer(list, notice{text: "Your PCs", rows: table(list, main)})
}

// choosePC changes how this Mac uses one PC, given by name or ID.
func (c *console) choosePC(ctx context.Context, store *devices.Store, name, root string) int {
	c.target = name
	d, err := store.Resolve(name, "")
	if c.cmd == "revoke" && err != nil && !errors.Is(err, devices.ErrAmbiguous) {
		d, err = devices.Device{ID: name}, nil // may finish an earlier removal
	}
	if err != nil {
		return c.fail("operation", err)
	}
	c.pc = d
	var n notice
	done := map[string]string{"default": "default updated", "map": "project mapping updated", "revoke": "revoked"}[c.cmd]
	switch c.cmd {
	case "default":
		err = store.SetDefault(d.ID)
		n.text = pcName(d) + " is the default PC now."
	case "map":
		err = store.Map(root, d.ID)
		n.text = "This project always uses " + pcName(d) + " now."
	case "revoke":
		err = store.Revoke(ctx, d.ID)
		n.text = pcName(d) + " is disconnected."
		switch {
		case errors.Is(err, devices.ErrPending):
			done, err = err.Error(), nil
			n.hint("The PC has not confirmed it yet. WinRei will ask again.")
		case errors.Is(err, devices.ErrLocalRemoval):
			done, err = err.Error(), nil
			n.hint("The PC confirmed it. This Mac still has to delete its key.")
		}
	}
	if err != nil {
		return c.fail("operation", err)
	}
	return c.answer(done, n)
}

func (c *console) inspect(ctx context.Context, cli client.Client) int {
	d, err := cli.Registry.Check(ctx, c.pc.ID)
	if err != nil {
		return c.fail("operation", err)
	}
	n := notice{text: title(d) + " · " + deviceState(d.State)}
	desktop := map[string]string{"ready": "unlocked", "locked": "locked", "disconnected": "nobody is using it", "unavailable": "nobody is signed in", "unsupported": "not available", "disabled": "turned off in WinRei Host"}[d.Desktop]
	n.rows = [][]string{{"Windows desktop", cmp.Or(desktop, "not known")}, {"Remote Desktop", remoteDesktop(d.RDP)}, {"Address", label(d.Address)}}
	return c.answer(d, n)
}

func remoteDesktop(state string) string {
	return cmp.Or(map[string]string{"ready": "ready", "unavailable": "turned on, but it did not answer", "disabled": "turned off", "unsupported": "not part of this Windows edition"}[state], "not known")
}

func (c *console) desktop(ctx context.Context, cli client.Client, open func(context.Context, *devices.Device) error) int {
	d := c.pc
	if d.RDP != "ready" { // it may have been turned on since the last check
		var err error
		if d, err = cli.Registry.Check(ctx, d.ID); err != nil {
			return c.fail("device", err)
		}
	}
	var err error
	if d.RDP == "ready" {
		if !c.json {
			notice{text: "The PC usually stays locked after the Remote Desktop session. Unlock it before capturing a window."}.print(c.err)
		}
		switch err = open(ctx, &d); {
		case errors.Is(err, devices.ErrRDPNoAnswer):
			d.RDP = "unavailable"
		case errors.Is(err, devices.ErrRDPOff):
			d.RDP = "disabled"
		case errors.Is(err, devices.ErrRDPUnsupported):
			d.RDP = "unsupported"
		}
	}
	if d.RDP != "ready" {
		n := notice{text: fmt.Sprintf("Remote Desktop on %s: %s.", pcName(d), remoteDesktop(d.RDP))}
		switch d.RDP {
		case "disabled":
			n.hint("Turn it on there: Settings > System > Remote Desktop.")
		case "unavailable":
			n.hint("Check the firewall of the PC and the network.")
		}
		n.hint("Commands and file transfer work without it.")
		return c.stop("operation", n)
	}
	if errors.Is(err, devices.ErrDesktop) {
		n := notice{text: "Windows App did not open."}
		n.hint("Open Windows App from Applications. If it is missing, install it from the App Store.")
		n.hint("To add the PC manually, use %s.", label(d.Address))
		return c.stop("operation", n)
	} else if err != nil {
		return c.fail("operation", err)
	}
	n := notice{text: fmt.Sprintf("Asked Windows App to open %s. Sign in there.", pcName(d))}
	// Agents read this, so it tells nothing about the account.
	n.hint("Use the password of the Windows account, not the PIN.")
	return c.answer("Windows App handoff requested", n)
}

func (c *console) cancel(ctx context.Context, cli client.Client, id string, force bool) int {
	ended := false // what it started can still run
	if force {
		before, err := cli.Status(ctx, id)
		ended = err == nil && before.State == contract.Exited
	}
	r, err := cli.Cancel(ctx, id, force)
	switch {
	case errors.Is(err, client.ErrNoForce), errors.Is(err, client.ErrNotStopped):
		return c.fail("cancel", err)
	case err != nil && (r.State == contract.Exited || r.State == contract.Cancelled):
		return c.stop("cancel", notice{text: "This command had already ended. There was nothing to cancel.", hints: []string{"Its result: winrei status " + short(id)}})
	case err != nil:
		return c.fail("cancel", err)
	}
	info := map[string]any{"state": r.State, "request": r.RequestID, "run": r.RunID, "pc": c.name()}
	n := notice{text: title(c.pc) + " · canceled"}
	if r.Exit != nil {
		info["exitCode"] = r.Exit.Code
	}
	switch {
	case ended:
		n.text = "This command had already ended. What it had left running has ended too."
	case force || r.State == contract.Cancelled:
	case r.State == contract.Exited: // it closed when asked, or was done just then
		n.text = fmt.Sprintf("%s · ended (exit %d)", title(c.pc), r.Exit.Code)
	case r.State != contract.Running:
		n = c.outcome(ctx, r, client.Options{})
	default:
		n.text = fmt.Sprintf("Still running on %s. It was asked to close and has not yet.", pcName(c.pc))
		n.hint("End it now, unsaved work is lost: winrei cancel --force %s", short(id))
		info["message"] = n.message()
	}
	return c.answer(info, n)
}

// streams keeps the two parts of a log apart. Each write is one of them.
type streams [][]byte

func (s *streams) Write(b []byte) (int, error) {
	*s = append(*s, slices.Clone(b))
	return len(b), nil
}

// whole drops the line that the limit of the PC may have cut, since half a
// secret looks like nothing special.
func (s streams) whole(err error) string {
	const limit = 4<<20 - (utf8.UTFMax - 1) // per stream, which starts with a whole character
	start, end := errors.Is(err, client.ErrLogStart), errors.Is(err, client.ErrLogEnd)
	full := slices.ContainsFunc(s, func(b []byte) bool { return len(b) >= limit })
	var text strings.Builder
	for _, b := range s {
		if cut := len(b) >= limit || !full; cut && start {
			b = withoutCutStart(b)
		} else if cut && end {
			b = withoutCutEnd(b)
		}
		text.Write(b)
		if len(b) > 0 && b[len(b)-1] != '\n' {
			text.WriteByte('\n')
		}
	}
	return text.String()
}

func (c *console) logs(ctx context.Context, cli client.Client, id string) int {
	if c.raw {
		if err := cli.Logs(ctx, id, c.out); err != nil {
			return c.fail("logs", err)
		}
		return 0
	}
	var s streams
	err := cli.Logs(ctx, id, &s)
	cut := errors.Is(err, client.ErrLogStart) || errors.Is(err, client.ErrLogEnd)
	if err != nil && len(s) == 0 {
		return c.fail("logs", err)
	}
	text, n := hide(printable(readable([]byte(s.whole(err)), c.page)))
	if c.json {
		if err != nil && !cut {
			return c.fail("logs", err)
		}
		code := c.encode(struct {
			Excerpt   string
			Truncated bool
			PC        string `json:"pc"`
			Hidden    int    `json:"hidden,omitempty"`
		}{text, cut, c.name(), n})
		if cut {
			return 1
		}
		return code
	}
	code := 0
	if errors.Is(err, client.ErrLogStart) { // say it where the rest is missing
		code, err = c.fail("logs", err), nil
	}
	if _, err := io.WriteString(c.out, text); err != nil {
		return 1
	}
	if n > 0 {
		notice{text: c.secrets(n, id, true)}.print(c.err)
	}
	if err != nil {
		code = c.fail("logs", err)
	}
	return code
}

func (c *console) discover(ctx context.Context) int {
	list, err := devices.Browse(ctx)
	if err != nil {
		return c.fail("operation", err)
	}
	n := notice{text: "PCs on this network that run WinRei Host"}
	for _, pc := range list {
		n.rows = append(n.rows, []string{label(pc.Name), label(pc.Arch), label(pc.Address)})
	}
	if len(list) == 0 {
		n.text = "No PC with WinRei Host was found on this network."
		n.hint("Open WinRei Host on the PC and check that both are on the same network.")
	}
	return c.answer(list, n)
}

func (c *console) tools(st setup.Status, err error) int {
	if err != nil && (c.cmd != "link" || st.CLIState == "") {
		return c.fail("operation", err)
	}
	n := notice{text: "WinRei tools on this Mac"}
	for _, tool := range [][2]string{{"winrei command", st.CLIState}, {"Skill for Codex", st.CodexState}, {"Skill for Claude Code", st.ClaudeState}} {
		state := map[string]string{setup.Installed: "installed", setup.Missing: "not installed", setup.Repair: "needs a repair", setup.Update: "update available", setup.Blocked: "another file is in its place"}[tool[1]]
		n.rows = append(n.rows, []string{tool[0], cmp.Or(state, tool[1])})
	}
	if st.CLI && !st.OnPath {
		n.hint("Use ~/.local/bin/winrei in this shell. It is not on PATH.")
	}
	if err != nil {
		// A later link may have failed after another tool was installed.
		n.text = sentence(err.Error())
		n.facts = map[string]any{"setup": st}
		if errors.Is(err, os.ErrPermission) {
			n.hint("Choose the missing tools under Install tools in WinRei.app.")
		}
		return c.stop("operation", n)
	}
	n.hint("Change them in the WinRei app.")
	return c.answer(st, n)
}

// A job in --json also names its PC.
type job struct {
	activity.Entry
	Live bool   `json:"live,omitempty"`
	PC   string `json:"pc,omitempty"`
}

func (c *console) jobs() int {
	list, err := activity.Recent()
	if err != nil {
		return c.fail("operation", err)
	}
	names := map[string]string{}
	if store, err := devices.Open(""); err == nil {
		known, _ := store.List() // without a name the job is still useful
		for _, d := range known {
			names[d.ID] = d.Alias
		}
	}
	if c.json {
		all := make([]job, len(list))
		for i, e := range list {
			live := e.LiveSelection != ""
			e.LiveSelection = ""
			all[i] = job{e, live, names[e.DeviceID]}
		}
		return c.encode(all)
	}
	if len(list) == 0 {
		return c.answer(nil, notice{text: "No command has run yet."})
	}
	const shown = 20
	n := notice{text: "Recent commands", rows: jobRows(list[:min(len(list), shown)], names, false)}
	if more := len(list) - shown; more > 0 {
		n.hint("… %d earlier: winrei jobs --json", more)
	}
	return c.answer(nil, n)
}

func jobRows(list []activity.Entry, names map[string]string, whole bool) (rows [][]string) {
	now := time.Now()
	for _, e := range list {
		at, id, project := e.Updated.Local(), cmp.Or(e.RunID, e.RequestID), "-"
		when := at.Format("15:04")
		if y, m, d := at.Date(); y != now.Year() || m != now.Month() || d != now.Day() {
			when = at.Format("Jan 2 15:04")
		}
		if e.ProjectRoot != "" {
			project = label(filepath.Base(e.ProjectRoot))
		}
		if !whole {
			id = short(id)
		}
		row := []string{when, project}
		if names != nil {
			row = append(row, label(cmp.Or(names[e.DeviceID], "-")))
		}
		rows = append(rows, append(row, jobState(e), id))
	}
	return rows
}

func jobState(e activity.Entry) string {
	if e.ExitCode != nil {
		return verdict(*e.ExitCode)
	}
	switch contract.State(e.State) {
	case contract.Unknown:
		return "result unknown"
	case "submitting": // a command in the foreground, until its result is there
		return label(string(contract.Running))
	case contract.Cancelled:
		return "canceled"
	case contract.LaunchFailed, contract.TransferFailed, contract.TransportFailed, contract.Denied, contract.Unsupported:
		return "not started"
	case "conflict":
		return count(max(1, len(e.Conflicts)), "file") + " in conflict"
	case "resolved":
		return "conflict settled"
	}
	return label(e.State)
}

func (c *console) preview(ctx context.Context, cli client.Client, exclude []string, several bool) int {
	m, err := cli.Preview(ctx, exclude)
	if err != nil {
		return c.fail("selection", err)
	}
	reasons := map[string]string{
		"sensitive input":                           "may hold secrets",
		"authentication material":                   "key or certificate, never sent",
		"metadata or credentials":                   "Git data or credentials, never sent",
		"explicit exclusion":                        "excluded by you",
		"platform dependencies or generated output": "made by tools",
		"platform metadata":                         "made by the system",
	}
	n := notice{text: fmt.Sprintf("%s to send, %d left out", count(len(m.Files), "file"), len(m.Excluded))}
	ignored, sensitive := 0, false
	for _, x := range m.Excluded {
		if x.Reason == "Git ignored" {
			ignored++ // often thousands, and expected
			continue
		}
		sensitive = sensitive || x.Reason == "sensitive input"
		n.rows = append(n.rows, []string{label(x.Path), cmp.Or(reasons[x.Reason], x.Reason)})
	}
	if ignored > 0 {
		n.hint("%d more ignored by Git", ignored)
	}
	if sensitive {
		n.hint("Send one file once: winrei run --allow-once PATH -- PROGRAM ...")
		if several {
			n.hint("Files that you always send to one PC: winrei preview --target NAME")
		}
	}
	return c.answer(m, n)
}

func pending(e activity.Entry) workspace.Conflicts {
	if len(e.Conflicts) == 0 && e.Conflict != nil {
		return workspace.Conflicts{*e.Conflict}
	}
	return e.Conflicts
}

type changed struct {
	Path   string           `json:"path"`
	Change workspace.Change `json:"change"`
}

func changes(list workspace.Conflicts) (rows [][]string, facts []changed) {
	for _, f := range list {
		rows = append(rows, []string{label(f.Path), string(f.Change())})
		facts = append(facts, changed{f.Path, f.Change()})
	}
	return rows, facts
}

func (c *console) differ(list workspace.Conflicts) notice {
	n := notice{text: fmt.Sprintf("%d files were changed on %s since the last run.", len(list), pcName(c.pc))}
	if len(list) == 1 {
		n.text = fmt.Sprintf("1 file was changed on %s since the last run.", pcName(c.pc))
	}
	n.rows, _ = changes(list)
	return n
}

func choose(n *notice, id string, list workspace.Conflicts) {
	n.hint("Compare and choose in the WinRei app, under Activity.")
	if slices.ContainsFunc(list, func(f workspace.Conflict) bool { return f.LeftOut }) {
		n.hint("Or keep the Mac side for all: winrei resolve --mac all %s", short(id))
		return
	}
	n.hint("Or keep one side for all: winrei resolve --mac all %s, or --pc all", short(id))
}

// conflict reports that run stopped before it changed anything.
func (c *console) conflict(id string, list workspace.Conflicts) int {
	n := c.differ(list)
	n.text += " Nothing was sent or run."
	if more := len(list) - 5; more > 0 {
		n.rows = n.rows[:5]
		n.hint("… %d more: winrei conflict %s", more, short(id))
	}
	choose(&n, id, list)
	if c.json {
		_, files := changes(list)
		c.encode(map[string]any{"state": "conflict", "request": id, "path": list[0].Path, "pc": c.name(), "files": files, "message": n.message()})
	} else {
		n.print(c.err)
	}
	return 1
}

func (c *console) showConflict(ctx context.Context, cli client.Client, e activity.Entry) int {
	if _, err := cli.Conflict(ctx, e.RequestID, ""); err != nil {
		return c.fail("operation", err) // from an earlier connection of this PC
	}
	list := pending(e)
	n := c.differ(list)
	choose(&n, e.RequestID, list)
	_, files := changes(list)
	return c.answer(struct {
		workspace.Conflict
		PC    string    `json:"pc"`
		Files []changed `json:"files"`
	}{list[0], c.name(), files}, n)
}

// save writes the differences or the version of the PC into a new local file.
// Neither is shown, because the file may hold secrets.
func (c *console) save(ctx context.Context, cli client.Client, e activity.Entry, name, dest string) int {
	list := pending(e)
	i := 0
	if name != "" {
		i = slices.IndexFunc(list, func(f workspace.Conflict) bool { return f.Path == projectPath(name) })
	} else if len(list) > 1 {
		i = -1
	}
	if i < 0 {
		n := c.differ(list)
		n.hint("Name one of them: %s", command(c.cmd, "--out", dest, short(e.RequestID), list[0].Path))
		return c.stop("usage", n)
	}
	id := fmt.Sprintf("%s:%d", e.RequestID, i+1)
	var saved any = dest
	var err error
	if c.cmd == "diff" {
		err = cli.Diff(ctx, id, dest)
	} else {
		saved, err = cli.Conflict(ctx, id, dest)
	}
	if err != nil {
		return c.fail("operation", err)
	}
	return c.answer(saved, notice{text: fmt.Sprintf("Saved %s. It is not shown here because it may hold secrets.", label(dest))})
}

func projectPath(name string) string { return path.Clean(strings.ReplaceAll(name, `\`, "/")) }

// decide matches the choices with the files, one side for each.
func decide(list workspace.Conflicts, choices map[client.Side][]string) ([]client.Side, error) {
	sides := make([]client.Side, len(list))
	for _, side := range []client.Side{client.KeepMac, client.KeepPC} {
		for _, choice := range choices[side] {
			found := false
			for i, f := range list {
				if choice != "all" && projectPath(choice) != f.Path {
					continue
				}
				if found = true; sides[i] != "" && sides[i] != side {
					return nil, fmt.Errorf("there are two choices for %s", label(f.Path))
				}
				sides[i] = side
			}
			if !found {
				return nil, fmt.Errorf("this conflict has no file %s", label(choice))
			}
		}
	}
	var missing []string
	for i, side := range sides {
		if side == "" {
			missing = append(missing, list[i].Path)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("choose a version for %s too", labels(missing, 5))
	}
	return sides, nil
}

// resolve applies one choice per file, or none at all.
func (c *console) resolve(ctx context.Context, cli client.Client, e activity.Entry, choices map[client.Side][]string) int {
	list := pending(e)
	sides, err := decide(list, choices)
	if err != nil {
		n := c.differ(list)
		n.text = sentence(err.Error()) + " Nothing was changed."
		return c.stop("usage", n)
	}
	if err := cli.Settle(ctx, e.RequestID, sides); err != nil {
		return c.stop(c.unsettled(err))
	}
	if after, err := activity.Recent(); err == nil {
		if i := slices.IndexFunc(after, func(a activity.Entry) bool { return a.RequestID == e.RequestID }); i >= 0 {
			e = after[i]
		}
	}
	n := notice{text: count(len(list), "file") + " settled."}
	if e.Trash != "" {
		n.text += fmt.Sprintf(" The replaced versions are in the Trash of this Mac, in ‘%s’.", label(path.Base(e.Trash)))
	}
	kept := map[string]client.Side{}
	for i, f := range list {
		kept[f.Path] = sides[i]
		n.rows = append(n.rows, []string{label(f.Path), effect(f, sides[i])})
	}
	n.hint("Now run your command again.")
	return c.answer(map[string]any{"state": "resolved", "request": e.RequestID, "pc": c.name(), "kept": kept, "trash": e.Trash}, n)
}

// unsettled explains why resolve failed. An error that wraps its cause says how
// far it came, and the cause alone would sound as if nothing had happened.
func (c *console) unsettled(err error) (string, notice) {
	code, n := c.explain("operation", err)
	const same = " Nothing was replaced."
	left, stuck := errors.AsType[client.NotRestored](err)
	refused, private := errors.AsType[client.Refused](err)
	switch {
	case stuck:
		n = notice{text: "The change failed, and it could not be undone on this Mac for " + labels(left.Paths, 5) + ". The versions from before are in the Trash of this Mac."}
	case private:
		return code, notice{text: fmt.Sprintf("This Mac does not send %s (%s), so it cannot keep the version of the PC.%s", label(refused.Path), refused.Reason, same)}
	case errors.Is(err, client.ErrUnconfirmed):
		n = notice{text: fmt.Sprintf("%s did not confirm the change. What this Mac replaced is in its Trash.", pcName(c.pc))}
	case errors.Is(err, client.ErrNoAdopt):
		return code, notice{text: fmt.Sprintf("WinRei on %s is too old to replace a file that was already there. Update it there.%s", pcName(c.pc), same)}
	case errors.Is(err, client.ErrTrash):
		return code, notice{text: "The files to replace could not be moved to the Trash of this Mac." + same}
	case errors.Is(err, client.ErrNotApplied):
		return code, notice{text: fmt.Sprintf("%s could not replace the files. One of them may be open or read-only there.%s", pcName(c.pc), same)}
	case errors.Is(err, client.ErrReceipt):
		n = notice{text: "The files are settled, but this Mac could not record it."}
	case errors.Is(err, client.ErrReviewIncomplete):
		n = notice{text: "More files changed on the PC since then." + same}
	case errors.Is(err, client.ErrConflictChanged):
		n = notice{text: "The files changed again since then." + same}
	default:
		return code, n
	}
	n.hint("Run your command again to see where the files stand. It stops if they still differ.")
	return "operation", n
}

func effect(f workspace.Conflict, side client.Side) string {
	switch {
	case side == client.KeepMac && f.LeftOut:
		return "deleted on the PC only"
	case side == client.KeepMac && f.Mac == nil:
		return "deleted on the PC too"
	case side == client.KeepMac && f.Windows == nil:
		return "Mac version, created again on the PC"
	case side == client.KeepMac:
		return "Mac version"
	case f.Windows == nil:
		return "deleted on the Mac too"
	case f.Mac == nil:
		return "PC version, created again on the Mac"
	}
	return "PC version"
}

const noWindow = "The app has no window now."

func windowRows(list []client.Window) (rows [][]string) {
	for _, w := range list {
		rows = append(rows, []string{w.ID, caption(w), size(w.Bounds.Width, w.Bounds.Height)})
	}
	return rows
}

// window explains why the windows of an app are not available.
func (c *console) window(ctx context.Context, cli client.Client, id, dest string, err error) int {
	if errors.Is(err, client.ErrClosed) {
		n := notice{text: "The app has closed. There is no window to capture.", facts: map[string]any{}}
		if r, err := cli.Status(ctx, id); err == nil && r.Exit != nil {
			id = r.RunID
			n.text = fmt.Sprintf("The app has closed (exit %d, after %s). There is no window to capture.", r.Exit.Code, took(r.Exit.Elapsed))
			maps.Copy(n.facts, map[string]any{"run": r.RunID, "exitCode": r.Exit.Code, "elapsedMs": r.Exit.Elapsed.Milliseconds()})
		}
		n.hint("Its output: winrei logs %s", short(id))
		return c.stop("closed", n)
	}
	code, n := c.explain("operation", err)
	if choose, ok := errors.AsType[client.Choose](err); ok && len(choose.Windows) > 0 && c.cmd == "screenshot" {
		words := []string{"screenshot", "--window", choose.Windows[0].ID}
		if c.plainCapture {
			words = append(words, "--plain")
		}
		words = append(words, "--out", dest, short(id))
		n.hint("Use: %s", command(words...))
	}
	return c.stop(code, n)
}

func (c *console) screenshot(ctx context.Context, cli client.Client, id, window, dest string) int {
	list, err := cli.Windows(ctx, id)
	var shown client.Window
	if err == nil {
		i := slices.IndexFunc(list, func(w client.Window) bool { return w.ID == window || window == "" && len(list) == 1 })
		if i < 0 {
			err = client.Choose{Windows: list}
		} else {
			shown = list[i]
			err = cli.WindowAction(ctx, id, shown.ID, dest, nil)
		}
	}
	if err != nil {
		return c.window(ctx, cli, id, dest, err)
	}
	n := notice{text: fmt.Sprintf("Saved %s · %s", label(dest), caption(shown))}
	// The picture lacks the invisible border that belongs to the bounds.
	if f, err := os.Open(dest); err == nil {
		defer f.Close()
		if img, err := png.DecodeConfig(f); err == nil {
			n.text += " · " + size(img.Width, img.Height)
		}
	}
	return c.answer(dest, n)
}

func (c *console) pull(ctx context.Context, cli client.Client, name, dest string) int {
	err := cli.Pull(ctx, name, dest)
	if err == nil {
		return c.answer(dest, notice{text: "Saved " + label(dest)})
	}
	clean := strings.TrimRight(strings.ReplaceAll(name, `\`, "/"), "/")
	code, n := c.explain("operation", err)
	info, local := os.Stat(filepath.Join(cli.Root, filepath.FromSlash(clean)))
	folder := local == nil && info.IsDir() || strings.HasSuffix(strings.ReplaceAll(name, `\`, "/"), "/")
	if clean == "." || !filepath.IsLocal(clean) {
		return c.stop(code, notice{text: "pull takes the path of a file inside this project."})
	}
	switch {
	case errors.Is(err, sshwire.Fault("not-found")):
		n.text = fmt.Sprintf("%s was not found in this project on %s.", label(name), pcName(c.pc))
	case folder:
		n.text = fmt.Sprintf("%s is a folder. pull brings back one file.", label(name))
	case errors.Is(err, sshwire.Fault("unavailable")):
		n.text = fmt.Sprintf("%s could not be read on %s. pull brings back one file, not a folder.", label(name), pcName(c.pc))
		folder = true
	}
	if folder {
		n.hint("Pack a folder first: %s", command("exec", "--", "tar", "-a", "-c", "-f", path.Base(clean)+".zip", clean))
	}
	return c.stop(code, n)
}
