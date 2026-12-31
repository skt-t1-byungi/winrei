// WinRei keeps project commands as argv from the Mac shell to the selected Host.
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/client"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/setup"
)

const help = `winrei runs your project on a paired Windows PC.

  winrei run -- dotnet test            Send your edits and run a command

Everyday
  run --background -- PROGRAM ...      Start it and come back later
  run --gui -- '.\out\App.exe'         Open an app on the PC
  screenshot --out FILE.png ID         Capture the window of that app
  pull --out FILE PATH                 Bring one file back
  status ID · logs ID · cancel ID      Check, read or stop a command

When something is in the way
  preview                              See what is sent and what is left out
  conflict ID · resolve ID             Settle files that changed on the PC
  list · default NAME                  See your PCs and choose one

winrei help all                        Every command and option
`

// A usage error quotes the line of its command from here.
const helpAll = `Run
  run [OPTIONS] -- PROGRAM ...                    Send your edits and run a command
  exec [OPTIONS] -- PROGRAM ...                   Run it without sending edits
    --dir DIR            Start in this directory of the project
    --background         Start it and come back later
    --gui [--replace]    run only: open an app, or replace the copy that is open
    --allow-once PATH    run only: send one withheld file this time
    --exclude GLOB       run only: leave files out this time
    --raw                Show the output unchanged, secrets included
    --no-retain          Keep no log on the PC
  status ID                                       See how a command is doing
  logs [--raw] ID                                 Read its whole output
  cancel [--force] ID                             Ask it to close, or end it and its children
  jobs                                            Recent commands and their IDs

Windows of an app
  windows ID                                      List them
  screenshot [--window W] --out FILE ID           Capture one
  place --window W [--x X] [--y Y] --width W --height H ID
                                                  Move and resize one

Files
  preview [--exclude GLOB]                        See what is sent and what is not
  pull --out FILE PATH                            Bring one file back
  allow --target NAME PATH                        Always send a withheld file to this PC
  forget --target NAME PATH                       Stop sending it
  conflict ID                                     See the files that differ on the PC
  resolve (--mac | --pc) (PATH | all) ... ID      Choose one side for every file
  diff --out FILE ID [PATH]                       Save the differences
  recover --out FILE ID [PATH]                    Save the version of the PC

PCs
  list                                            Your PCs
  inspect                                         Check a PC now
  default NAME                                    Use this PC unless a command says otherwise
  map NAME                                        Always use this PC for this project
  desktop                                         Open the PC in Windows App
  discover                                        Find PCs on this network
  pair --code-stdin ADDRESS                       Connect a PC with the code from its screen
  revoke NAME                                     Disconnect a PC

This Mac
  setup                                           State of the command and the agent skills
  link [--cli] [--codex] [--claude]               Install from WinRei.app/Contents/Resources/winrei
  unlink [--cli] [--codex] [--claude]             Remove selected tools

Options come before other arguments.
  --target NAME    Use this PC
  --project DIR    Use this project instead of the current directory
  --json           Answer for programs

The first six characters of an ID are enough.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := execute(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr, nil)
	stop()
	os.Exit(code)
}

var newClient = client.New // replaced in a test

func execute(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer, injected *client.Client) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		if len(args) > 1 {
			fmt.Fprint(out, fullHelp())
		} else {
			fmt.Fprint(out, help)
		}
		return 0
	}
	cmd := args[0]
	args = args[1:]
	c := &console{out: out, err: stderr, cmd: cmd, width: func() int { return terminalColumns(stderr) }}
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.BoolVar(&c.json, "json", false, "structured output")
	if v1.ControlEnabled && cmd == "mark" {
		return c.mark(fs, args)
	}
	cli := client.Client{Root: "."}
	if injected != nil {
		cli = *injected
	}
	var opt client.Options
	var ui interactionOptions
	var dest, window string
	var rect client.Rect
	var region v1.Rect
	var plain, watch bool
	var codeIn, force bool
	var toolCLI, toolCodex, toolClaude bool
	choices := map[client.Side][]string{}
	least, most := 0, 0 // arguments
	switch cmd {
	case "list", "discover", "jobs", "setup", "link", "unlink", "pair", "default", "revoke":
	case "map":
		fs.StringVar(&cli.Root, "project", cli.Root, "Mac source directory")
	default:
		fs.StringVar(&cli.Root, "project", cli.Root, "Mac source directory")
		fs.StringVar(&cli.Target, "target", cli.Target, "paired PC")
	}
	if cmd == "run" || cmd == "preview" {
		fs.Func("exclude", "exclude a path pattern", func(s string) error { opt.Exclude = append(opt.Exclude, s); return nil })
	}
	if cmd == "run" || cmd == "exec" || cmd == "logs" {
		fs.BoolVar(&c.raw, "raw", false, "return unfiltered data")
	}
	switch cmd {
	case "run", "exec":
		opt.Exec = cmd == "exec"
		if i := slices.Index(args, "--"); i >= 0 {
			args, c.argv = args[:i], args[i+1:]
		}
		fs.StringVar(&opt.Dir, "dir", ".", "workspace-relative working directory")
		fs.BoolVar(&opt.Background, "background", false, "return a managed run")
		fs.BoolVar(&opt.NoRetain, "no-retain", false, "do not retain logs")
		if cmd == "run" || v1.ControlEnabled {
			fs.BoolVar(&opt.GUI, "gui", false, "launch in the interactive session")
		}
		if v1.ControlEnabled {
			fs.BoolVar(&opt.Control, "control", false, "allow UI Automation in this run")
			fs.BoolVar(&opt.Input, "input", false, "permit physical input for this controlled run")
		}
		if cmd == "run" && v1.SyncEnabled {
			fs.BoolVar(&opt.Live, "live", false, "allow updates to this running copy")
		}
		if v1.ControlEnabled || cmd == "run" && v1.SyncEnabled {
			for _, key := range []string{"control", "input", "gui", "target", "project", "live"} {
				if f := fs.Lookup(key); f != nil {
					f.Value = &onceFlag{Value: f.Value}
				}
			}
		}
		if cmd == "run" {
			fs.BoolVar(&opt.Replace, "replace", false, "replace an identified managed instance")
			fs.Func("allow-once", "allow one specific sensitive file", func(s string) error { opt.Allow = append(opt.Allow, s); return nil })
		}
	case "sync":
		if !v1.SyncEnabled {
			c.json = slices.Contains(args, "--json")
			return c.usage("This build has no live sync.")
		}
		least, most = 1, 1
		fs.BoolVar(&watch, "watch", false, "keep sending edits until stopped")
		oncePerFlag(fs)
	case "link", "unlink":
		fs.BoolVar(&toolCLI, "cli", false, "select the CLI")
		fs.BoolVar(&toolCodex, "codex", false, "select the Codex skill")
		fs.BoolVar(&toolClaude, "claude", false, "select the Claude Code skill")
	case "cancel":
		least, most = 1, 1
		fs.BoolVar(&force, "force", false, "end the run and its children if it does not close")
	case "pair":
		least, most = 1, 1
		fs.BoolVar(&codeIn, "code-stdin", false, "read code from pipe")
	case "place":
		least, most = 1, 1
		fs.StringVar(&window, "window", "", "window ID")
		fs.IntVar(&rect.X, "x", 0, "left")
		fs.IntVar(&rect.Y, "y", 0, "top")
		fs.IntVar(&rect.Width, "width", 0, "width")
		fs.IntVar(&rect.Height, "height", 0, "height")
	case "screenshot", "recover", "diff", "pull":
		least, most = 1, 1
		fs.StringVar(&dest, "out", "", "new local file")
		switch cmd {
		case "screenshot":
			fs.StringVar(&window, "window", "", "window ID")
			if v1.ControlEnabled {
				fs.BoolVar(&plain, "plain", false, "capture without a coordinate reference")
				fs.Func("region", "crop the visible PNG to X,Y,W,H", pixels(&region.X, &region.Y, &region.Width, &region.Height))
				oncePerFlag(fs)
			}
		case "recover", "diff":
			most = 2
		}
	case "resolve":
		least, most = 1, 1
		for _, side := range []client.Side{client.KeepMac, client.KeepPC} {
			fs.Func(string(side), "keep this version of a file or of all", func(s string) error { choices[side] = append(choices[side], s); return nil })
		}
	case "elements", "set", "invoke", "click", "hover", "drag", "scroll", "press", "type", "status":
		if !v1.ControlEnabled && cmd != "status" {
			c.json = slices.Contains(args, "--json")
			return c.usage("This build has no UI Automation.")
		}
		least, most = 1, 1
		if cmd == "press" {
			least, most = 2, 2
		}
		if v1.ControlEnabled {
			ui.flags(fs)
		}
	case "logs", "windows", "conflict", "default", "map", "revoke", "allow", "forget":
		least, most = 1, 1
	case "preview", "jobs", "setup", "discover", "list", "inspect", "desktop":
	default:
		c.json = slices.Contains(args, "--json")
		return c.stop("usage", notice{text: fmt.Sprintf("There is no command %s.", label(cmd)), hints: []string{"See: winrei help"}})
	}
	c.options = args
	c.json = slices.Contains(args, "--json")
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(out, fullHelp())
		return 0
	}
	if err != nil {
		return c.usage(sentence(err.Error()))
	}
	given := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
	c.target = cli.Target
	id := fs.Arg(0)
	if cmd == "press" {
		ui.q.Value, id = fs.Arg(0), fs.Arg(1)
	}
	switch {
	case (cmd == "run" || cmd == "exec") && (len(c.argv) == 0 || c.argv[0] == "" || fs.NArg() > 0):
		return c.usage("Put -- and the program after the options.")
	case fs.NArg() < least || least > 0 && id == "":
		return c.usage("Something is missing.")
	case fs.NArg() > most:
		return c.usage(fmt.Sprintf("%s is one argument too many. Options come first.", label(fs.Arg(most))))
	case c.raw && c.json:
		return c.usage("--raw and --json exclude each other.")
	case ui.q.Physical() && !v1.ValidRun(id):
		return c.usage("Give a run ID after the options and any key.")
	case given["live"] && (!opt.Live || !(opt.GUI || opt.Background) || len(opt.Allow)+len(opt.Exclude) > 0):
		return c.usage("Use --live with --background or --gui and without --allow-once or --exclude.")
	case cmd == "sync" && (!v1.ValidRun(id) || given["watch"] && !watch):
		return c.usage("Use sync [--watch] ID.")
	case (cmd == "sync" || opt.Live || opt.Control || ui.q.Physical() || v1.ControlEnabled && cmd == "screenshot") && given["target"] && cli.Target == "":
		return c.usage("Give a nonempty target.")
	case given["input"] && (!opt.Input || !opt.Control || !opt.GUI):
		return c.usage("--input needs --gui --control.")
	case given["control"] && (!opt.Control || !opt.GUI):
		return c.usage("--control needs --gui.")
	case opt.Exec && opt.GUI && !opt.Control:
		return c.usage("Use exec --gui with --control.")
	case opt.Replace && !opt.GUI:
		return c.usage("--replace needs --gui.")
	case opt.GUI && opt.Background:
		return c.usage("--gui already returns while the app runs. Leave out --background.")
	case fs.Lookup("dir") != nil && !validDir(opt.Dir):
		return c.usage("--dir takes a directory inside the project.")
	case cmd == "resolve" && len(choices) == 0:
		return c.usage("Choose --mac or --pc for each file.")
	case cmd == "place" && (window == "" || rect.Width <= 0 || rect.Height <= 0):
		return c.usage("Give --window and a positive --width and --height.")
	case (cmd == "link" || cmd == "unlink") && !toolCLI && !toolCodex && !toolClaude:
		return c.usage("Choose at least one of --cli, --codex or --claude.")
	case (cmd == "allow" || cmd == "forget") && c.target == "":
		return c.stop("operation", notice{text: "Name the PC with --target. The choice is saved for that PC alone."})
	case given["plain"] && (!plain || given["region"]):
		return c.usage("Use --plain alone or choose --region X,Y,W,H.")
	case given["region"] && (region == (v1.Rect{}) || !(v1.Snapshot{Region: region}).ValidRegion()):
		return c.usage("Give --region X,Y,W,H with a positive size within 32768 × 32768 pixels.")
	case cmd == "screenshot" && v1.ControlEnabled && given["window"] && !v1.ValidRun(window):
		return c.usage("Give a current window ID.")
	case fs.Lookup("out") != nil:
		if dest == "" {
			return c.usage("Give the new file a name with --out.")
		}
		// Say it before anything else can fail. The client checks it again.
		if _, err := os.Lstat(dest); err == nil {
			return c.stop("operation", notice{text: label(dest) + " already exists on this Mac. Nothing was changed.", hints: []string{"Choose another name for --out."}})
		}
	}
	if ui.q.Kind != "" || given["action"] {
		if problem := ui.check(ctx, in, given); problem != "" {
			return c.usage(problem)
		}
		cmd = "interact" // c.cmd keeps the verb as typed for messages.
	}
	if len(c.argv) > 0 {
		opt.Program, opt.Args = c.argv[0], c.argv[1:]
	}
	switch cmd {
	case "link":
		return c.tools(setup.Install(toolCLI, toolCodex, toolClaude))
	case "unlink":
		return c.tools(setup.Uninstall(toolCLI, toolCodex, toolClaude))
	case "setup":
		return c.tools(setup.Inspect())
	case "jobs":
		return c.jobs()
	case "discover":
		return c.discover(ctx)
	}
	store, err := devices.Open("")
	if err != nil {
		return c.fail("settings", err)
	}
	var job activity.Entry
	switch cmd {
	case "sync", "interact", "status", "logs", "cancel", "windows", "screenshot", "place", "conflict", "resolve", "diff", "recover":
		if id, job, err = c.locate(&cli, id, given); err != nil {
			return c.fail("wrong-scope", err)
		}
	}
	if cli.Registry == nil { // for the PC and project of the ID, if there is one
		cli = newClient(store, cli.Root, cli.Target)
	}
	if r, ok := cli.Registry.(interface{ Tidy(context.Context) }); ok {
		switch cmd {
		case "run", "exec":
			go r.Tidy(ctx)
		case "inspect":
			// Allow two silent 10s dials, Bonjour and a final dial. Run
			// alongside the check and print its result before waiting.
			cleanup, cancel := context.WithTimeout(ctx, 40*time.Second)
			defer cancel()
			done := make(chan struct{})
			go func() { defer close(done); r.Tidy(cleanup) }()
			defer c.waitForRemovals(cleanup, done)
		}
	}
	switch cmd {
	case "list":
		return c.list(store)
	case "pair":
		if !codeIn {
			return c.usage("Connect a PC in the WinRei app, or pipe the code with --code-stdin.")
		}
		return c.pair(ctx, store, id, in)
	case "default", "map", "revoke":
		return c.choosePC(ctx, store, id, cli.Root)
	}
	// One choice for the whole command. It never moves on to another PC.
	c.pc, err = cli.Registry.Resolve(cli.Target, cli.Root)
	switch {
	case err == nil:
		cli.Target = c.pc.ID
	case cmd == "preview" && c.target == "":
		// Nothing is sent, so show it for a PC without saved permissions.
	default:
		return c.fail("device", err)
	}
	c.page = sync.OnceValue(func() uint32 { return cli.CodePage(ctx) })
	switch cmd {
	case "sync", "interact", "status", "logs", "cancel", "windows", "screenshot", "place":
		if job.State == "conflict" || job.State == "resolved" {
			return c.stop("wrong-scope", notice{text: "This command never ran, because files had changed on the PC.", hints: []string{"See them: winrei conflict " + short(id)}})
		}
	case "conflict", "resolve", "diff", "recover":
		if len(pending(job)) == 0 {
			return c.stop("wrong-scope", notice{text: "This command did not stop at changed files.", hints: []string{"Recent commands: winrei jobs"}})
		}
		if job.State != "conflict" {
			return c.stop("operation", notice{text: "This conflict is already settled. Run your command again."})
		}
	}
	switch cmd {
	case "sync":
		return c.syncFiles(ctx, cli, id, watch)
	case "preview":
		return c.preview(ctx, cli, opt.Exclude, errors.Is(err, devices.ErrNoDefault) || errors.Is(err, devices.ErrAmbiguous))
	case "allow", "forget":
		n := notice{text: fmt.Sprintf("%s is sent to %s from now on.", label(id), pcName(c.pc))}
		if cmd == "forget" {
			n.text = fmt.Sprintf("%s is no longer sent to %s.", label(id), pcName(c.pc))
		}
		if err := cli.Permission(ctx, id, cmd == "allow"); err != nil {
			return c.fail("operation", err)
		}
		return c.answer("local input permission updated", n)
	case "inspect":
		return c.inspect(ctx, cli)
	case "desktop":
		return c.desktop(ctx, cli, store.OpenDesktop)
	case "run", "exec":
		stop := c.progress(&cli)
		o, err := cli.Run(ctx, opt)
		stop()
		return c.receipt(ctx, o, err, opt)
	case "interact":
		return c.interact(ctx, cli, id, ui)
	case "status":
		o, err := cli.Report(ctx, id)
		return c.receipt(ctx, o, err, client.Options{Live: job.LiveSelection != ""})
	case "cancel":
		return c.cancel(ctx, cli, id, force)
	case "logs":
		return c.logs(ctx, cli, id)
	case "conflict":
		return c.showConflict(ctx, cli, job)
	case "resolve":
		return c.resolve(ctx, cli, job, choices)
	case "diff", "recover":
		return c.save(ctx, cli, job, fs.Arg(1), dest)
	case "pull":
		return c.pull(ctx, cli, id, dest)
	case "windows":
		list, err := cli.Windows(ctx, id)
		if err != nil {
			return c.window(ctx, cli, id, dest, err)
		}
		n := notice{text: count(len(list), "window"), rows: windowRows(list)}
		if len(list) == 0 {
			n.text = noWindow
		}
		return c.answer(list, n)
	case "place":
		if err := cli.WindowAction(ctx, id, window, "", &rect); err != nil {
			return c.window(ctx, cli, id, dest, err)
		}
		return c.answer("placement requested", notice{text: "Asked the window to move."})
	case "screenshot":
		if v1.ControlEnabled && !plain && (job.Input || given["region"]) {
			return c.snapshot(ctx, cli, id, window, dest, region)
		}
		c.plainCapture = plain
		return c.screenshot(ctx, cli, id, window, dest)
	}
	return 1
}

// usage shows how to write the command.
func (c *console) usage(text string) int {
	n := notice{text: text}
	for line := range strings.Lines(fullHelp()) {
		if strings.HasPrefix(line, "  "+c.cmd+" ") {
			form, _, _ := strings.Cut(strings.TrimSpace(line), "   ")
			n.hint("Use: winrei %s", form)
		}
	}
	n.hint("See: winrei help all")
	return c.stop("usage", n)
}

func (c *console) waitForRemovals(ctx context.Context, done <-chan struct{}) {
	notice := time.After(time.Second)
	for {
		select {
		case <-done:
			return
		case <-ctx.Done():
			return
		case <-notice:
			if !c.json {
				fmt.Fprintln(c.err, "winrei: Checking pending PC removals. Unconfirmed ones are tried again later.")
			}
		}
	}
}

func validDir(dir string) bool {
	dir = strings.ReplaceAll(dir, `\`, "/")
	return filepath.IsLocal(dir) && !strings.Contains(dir, ":") && !slices.Contains(strings.Split(dir, "/"), "..")
}

func (c *console) pair(ctx context.Context, store *devices.Store, address string, in io.Reader) int {
	if file, ok := in.(*os.File); ok {
		if fi, err := file.Stat(); err != nil || fi.Mode()&os.ModeNamedPipe == 0 {
			return c.usage("The code has to come from a pipe.")
		}
	}
	// Say it before the code is read. A caller can still stop here.
	old, err := store.Stored(address)
	if err != nil {
		return c.fail("pairing", err)
	}
	mac, err := store.MacName()
	if err != nil {
		return c.fail("pairing", err)
	}
	list, err := store.List()
	if err != nil {
		return c.fail("pairing", err)
	}
	shown := distinct(old, list)
	describe(mac, shown).print(c.err)
	code, err := readCode(ctx, in)
	defer clear(code)
	if ctx.Err() != nil {
		return c.fail("pairing", ctx.Err())
	}
	if err != nil || len(code) > 8 {
		return c.fail("pairing", devices.ErrCode)
	}
	digits := strings.TrimSuffix(strings.TrimSuffix(string(code), "\n"), "\r")
	pc, err := store.Pair(ctx, address, digits, old)
	c.pc = pc.Device
	n := report(pc, shown, err)
	if err != nil {
		if pc.ID != "" {
			n.print(c.err)
		}
		return c.fail("operation", err)
	}
	if c.json && len(n.hints) > 0 {
		n.print(c.err)
	}
	return c.answer(pc.Device, n)
}

// distinct adds the ID to the name of a stored PC if another one has that name
// too. The user decides by it which PC gives up its place.
func distinct(old *devices.Former, list []devices.Device) *devices.Former {
	if old == nil || !slices.ContainsFunc(list, func(d devices.Device) bool { return d.ID != old.ID && d.Alias == old.Alias }) {
		return old
	}
	named := *old
	named.Alias = fmt.Sprintf("%s (%s)", old.Alias, old.ID)
	return &named
}

// describe tells how to recognize this Mac on the PC, and names the stored PC
// that a new one may replace.
func describe(mac string, old *devices.Former) notice {
	n := notice{text: fmt.Sprintf("The PC will show this Mac as %s.", label(mac))}
	if old == nil {
		return n
	}
	n.hint("%s is stored at this address. If it was installed again, the new connection takes its place.", pcName(old.Device))
	if old.Default {
		n.hint("Moves along: default PC")
	}
	for _, root := range old.Projects {
		n.hint("Moves along: %s", label(root))
	}
	if old.NoKey {
		n.hint("This copy of WinRei cannot use its key for the stored PC, so any PC that answers takes its place.")
		n.hint("If it is a different PC, stop and pair the stored one again first.")
		n.hint("If it is the same PC and still lists this Mac, remove it there first.")
	} else {
		n.hint("If it is a different PC, stop and pair again once winrei discover lists the stored one at another address. Then both stay.")
	}
	return n
}

// report tells what a new connection did to the stored PCs. The PC is stored
// by then, even if the first check failed or was interrupted.
func report(pc devices.Paired, old *devices.Former, err error) notice {
	n := notice{text: title(pc.Device) + " is connected."}
	if pc.Kept {
		n.text = title(pc.Device) + " was already connected. Nothing changed."
	} else if err != nil {
		n.text = title(pc.Device) + " is connected, but its check did not finish."
		n.hint("Undo it: %s", command("revoke", cmp.Or(pc.Alias, pc.ID)))
	}
	if pc.Replaced {
		n.hint("It took the place of %s.", pcName(old.Device))
	} else if old != nil && old.ID != pc.ID {
		n.hint("%s, which was stored at this address, stays as well.", pcName(old.Device))
	}
	if pc.Twice {
		n.hint("If the PC lists this Mac twice, remove the older entry there.")
	}
	return n
}

// A producer can keep stdin open indefinitely. The CLI process must still
// exit on interrupt without submitting any digits or logging the input.
func readCode(ctx context.Context, in io.Reader) ([]byte, error) {
	return readLimited(ctx, in, 9)
}

func readLimited(ctx context.Context, in io.Reader, limit int64) ([]byte, error) {
	type input struct {
		code []byte
		err  error
	}
	done := make(chan input)
	go func() {
		code, err := io.ReadAll(io.LimitReader(in, limit))
		select {
		case done <- input{code, err}:
		case <-ctx.Done():
			clear(code)
		}
	}()
	select {
	case v := <-done:
		return v.code, v.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
