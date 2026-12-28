// WinRei keeps project commands as argv from the Mac shell to the selected Host.
package main

import (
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
	"time"

	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/client"
	"github.com/skt-t1-byungi/winrei/internal/contract"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/setup"
)

const help = `winrei · Mac development preview
  preview [--project DIR] [--target ID]       Include saved grants only with target
  list | discover | jobs | setup              Devices, nearby hosts, receipts, setup
  unlink [--cli] [--codex] [--claude]         Remove selected managed links only
  pair --code-stdin ADDRESS                  Pair a PC that shows a code
  default ID | map ID | revoke ID             Select or revoke a paired PC
  (allow | forget) --target ID PATH            Remember or remove one exact input
  inspect | desktop                           Check PC or open Windows App
  run [--background | --gui [--replace]] -- PROGRAM [ARG...]
  exec [--background] -- PROGRAM [ARG...]     Use the existing workspace
  status ID | logs ID | cancel [--force] ID   Use a request ID or run ID
  conflict [--list] ID | diff --out FILE ID            Review hashes or save a private patch
  recover --out FILE ID                       Save the Windows copy
  pull --out FILE PATH                        Retrieve a single artifact
  windows ID | screenshot --window W --out FILE ID
  place --window W --x X --y Y --width W --height H ID

Options precede positional arguments. Use --target ID, --project DIR and --json.
Pairing codes are accepted only via "pair --code-stdin ADDRESS" from a pipe.
It connects at once and first names a stored PC that the new one may replace.
Run supports --allow-once PATH, --exclude GLOB and --resolve CONFLICT_ID.
Use conflict --list REQUEST to get one ID per file. Repeat --resolve per choice.
Use --dir DIR for the remote working directory. --raw requests sensitive bytes.
--no-retain disables retained Host logs. Never retry an unknown run.
Cancel asks a program to close. --force then ends that run and its children.
Every new PC needs the code from its screen.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := execute(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr, nil)
	stop()
	os.Exit(code)
}

type console struct {
	out, err  io.Writer
	json, raw bool
}

func execute(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer, injected *client.Client) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprint(out, help)
		return 0
	}
	cmd := args[0]
	args = args[1:]
	c := console{out: out, err: stderr}
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.BoolVar(&c.json, "json", false, "structured output")
	cli := client.Client{Root: "."}
	if injected != nil {
		cli = *injected
	}
	var opt client.Options
	var dest, window string
	var rect client.Rect
	var codeIn, force bool
	var unlinkCLI, unlinkCodex, unlinkClaude, listConflicts bool
	var argv []string
	count := 0
	switch cmd {
	case "list", "discover", "jobs", "setup", "unlink", "pair", "default", "revoke":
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
			args, argv = args[:i], args[i+1:]
		}
		fs.StringVar(&opt.Dir, "dir", ".", "workspace-relative working directory")
		fs.BoolVar(&opt.Background, "background", false, "return a managed run")
		fs.BoolVar(&opt.NoRetain, "no-retain", false, "do not retain logs")
		if cmd == "run" {
			fs.BoolVar(&opt.GUI, "gui", false, "launch in the interactive session")
			fs.BoolVar(&opt.Replace, "replace", false, "replace an identified managed instance")
			fs.Func("resolve", "use the reviewed Mac copy (repeat per conflict)", func(s string) error { opt.Resolve = append(opt.Resolve, s); return nil })
			fs.Func("allow-once", "allow one specific sensitive file", func(s string) error { opt.Allow = append(opt.Allow, s); return nil })
		}
	case "unlink":
		fs.BoolVar(&unlinkCLI, "cli", false, "unlink the CLI")
		fs.BoolVar(&unlinkCodex, "codex", false, "unlink the Codex skill")
		fs.BoolVar(&unlinkClaude, "claude", false, "unlink the Claude Code skill")
	case "cancel":
		count = 1
		fs.BoolVar(&force, "force", false, "end the run and its children if it does not close")
	case "pair":
		count = 1
		fs.BoolVar(&codeIn, "code-stdin", false, "read code from pipe")
	case "place":
		count = 1
		fs.StringVar(&window, "window", "", "window ID")
		fs.IntVar(&rect.X, "x", 0, "left")
		fs.IntVar(&rect.Y, "y", 0, "top")
		fs.IntVar(&rect.Width, "width", 0, "width")
		fs.IntVar(&rect.Height, "height", 0, "height")
	case "screenshot", "recover", "diff", "pull":
		count = 1
		fs.StringVar(&dest, "out", "", "new local file")
		if cmd == "screenshot" {
			fs.StringVar(&window, "window", "", "window ID")
		}
	case "conflict":
		count = 1
		fs.BoolVar(&listConflicts, "list", false, "list pending conflict IDs and paths")
	case "status", "logs", "windows", "default", "map", "revoke", "allow", "forget":
		count = 1
	case "preview", "jobs", "setup", "discover", "list", "inspect", "desktop":
	default:
		return c.fail("usage", errors.New("unknown command; use winrei help"))
	}
	c.json = slices.Contains(args, "--json")
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(out, help)
		return 0
	}
	id := fs.Arg(0)
	if err != nil || fs.NArg() != count || count == 1 && id == "" || c.raw && c.json {
		return c.fail("usage", errors.New("invalid arguments; use winrei help"))
	}
	switch cmd {
	case "run", "exec":
		if len(argv) == 0 || argv[0] == "" || opt.Replace && !opt.GUI || opt.GUI && opt.Background || !validDir(opt.Dir) {
			return c.fail("usage", errors.New("use run [--gui [--replace]] -- PROGRAM [ARG...] with a relative directory"))
		}
		opt.Program, opt.Args = argv[0], argv[1:]
	case "pull", "recover", "diff", "screenshot":
		if dest == "" {
			return c.fail("usage", errors.New("supply --out with a new file name"))
		}
	case "place":
		if window == "" || rect.Width <= 0 || rect.Height <= 0 {
			return c.fail("usage", errors.New("supply --window and positive --width and --height"))
		}
	case "preview":
		if cli.Target != "" && cli.Registry == nil {
			store, e := devices.Open("")
			if e != nil {
				return c.fail("settings", e)
			}
			cli.Registry = store
		}
		m, e := cli.Preview(ctx, opt.Exclude)
		if e != nil {
			return c.fail("selection", e)
		}
		if c.json {
			return c.value(m, nil)
		}
		if cli.Target == "" {
			fmt.Fprintln(out, "Base policy only · use preview --target ID to include saved grants")
		}
		fmt.Fprintf(out, "%d selected · %d excluded · input %.12s\n", len(m.Files), len(m.Excluded), m.InputID)
		for _, file := range m.Excluded {
			fmt.Fprintf(out, "  %q · %s\n", file.Path, file.Reason)
		}
		return 0
	case "unlink":
		if !unlinkCLI && !unlinkCodex && !unlinkClaude {
			return c.fail("usage", errors.New("select --cli, --codex or --claude to unlink"))
		}
		return c.value(setup.Uninstall(unlinkCLI, unlinkCodex, unlinkClaude))
	case "setup":
		return c.value(setup.Inspect())
	case "jobs":
		return c.value(activity.Recent())
	case "discover":
		return c.value(devices.Browse(ctx))
	}
	store, e := devices.Open("")
	if e != nil {
		return c.fail("settings", e)
	}
	if cli.Registry == nil {
		cli = client.New(store, cli.Root, cli.Target)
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
		return c.value(store.List())
	case "pair":
		if !codeIn {
			return c.fail("usage", errors.New("use the WinRei app or pipe the code with --code-stdin"))
		}
		if file, ok := in.(*os.File); ok {
			if fi, e := file.Stat(); e != nil || fi.Mode()&os.ModeNamedPipe == 0 {
				return c.fail("usage", errors.New("use a pipe for the code"))
			}
		}
		// Say it before the code is read. A caller can still stop here.
		old, e := store.Stored(id)
		if e != nil {
			return c.fail("pairing", e)
		}
		mac, e := store.MacName()
		if e != nil {
			return c.fail("pairing", e)
		}
		describe(stderr, mac, old)
		code, e := readCode(ctx, in)
		defer clear(code)
		if ctx.Err() != nil {
			return c.fail("pairing", ctx.Err())
		}
		if e != nil || len(code) > 8 {
			return c.fail("pairing", devices.ErrCode)
		}
		digits := strings.TrimSuffix(strings.TrimSuffix(string(code), "\n"), "\r")
		pc, e := store.Pair(ctx, id, digits, old)
		report(stderr, pc, old, e)
		return c.value(pc.Device, e)
	case "allow", "forget":
		return c.value("local input permission updated", cli.Permission(ctx, id, cmd == "allow"))
	case "default":
		return c.value("default updated", store.SetDefault(id))
	case "map":
		return c.value("project mapping updated", store.Map(cli.Root, id))
	case "revoke":
		e := store.Revoke(ctx, id)
		if errors.Is(e, devices.ErrPending) || errors.Is(e, devices.ErrLocalRemoval) {
			return c.value(e.Error(), nil)
		}
		return c.value("revoked", e)
	case "desktop", "inspect":
		d, e := cli.Registry.Resolve(cli.Target, cli.Root)
		if e != nil {
			return c.fail("device", e)
		}
		if cmd == "desktop" {
			return c.value("Windows App handoff requested", devices.OpenDesktop(ctx, d))
		}
		return c.value(cli.Registry.Check(ctx, d.ID))
	case "run", "exec":
		result, e := cli.Run(ctx, opt)
		return c.receipt(result, e)
	case "status":
		r, e := cli.Status(ctx, id)
		return c.receipt(client.Outcome{Result: r}, e)
	case "cancel":
		r, err := cli.Cancel(ctx, id, force)
		if err != nil {
			return c.fail("cancel", err)
		}
		info := map[string]any{"state": r.State, "request": r.RequestID, "run": r.RunID}
		if r.Exit != nil {
			info["exitCode"] = r.Exit.Code
		}
		if r.State == contract.Running {
			info["message"] = "still running and maybe closing; check status, or end it with cancel --force"
		}
		return c.value(info, nil)
	case "logs":
		if c.raw {
			if e := cli.Logs(ctx, id, out); e != nil {
				return c.fail("logs", e)
			}
			return 0
		}
		var b prefix
		if e := cli.Logs(ctx, id, &b); e != nil {
			return c.fail("logs", e)
		}
		return c.value(struct {
			Excerpt   string
			Truncated bool
		}{clean(b.data), b.truncated}, nil)
	case "diff":
		return c.value(dest, cli.Diff(ctx, id, dest))
	case "conflict", "recover":
		if listConflicts {
			return c.value(cli.ConflictList(id))
		}
		return c.value(cli.Conflict(ctx, id, dest))
	case "pull":
		return c.value(dest, cli.Pull(ctx, id, dest))
	case "windows":
		return c.value(cli.Windows(ctx, id))
	case "place":
		return c.value("placement requested", cli.WindowAction(ctx, id, window, "", &rect))
	case "screenshot":
		return c.value(dest, cli.WindowAction(ctx, id, window, dest, nil))
	}
	return 1
}

func (c console) waitForRemovals(ctx context.Context, done <-chan struct{}) {
	notice := time.After(time.Second)
	for {
		select {
		case <-done:
			return
		case <-ctx.Done():
			return
		case <-notice:
			if !c.json {
				fmt.Fprintln(c.err, "Checking pending PC removals. Unconfirmed removals will be retried later.")
			}
		}
	}
}

func validDir(dir string) bool {
	dir = strings.ReplaceAll(dir, `\`, "/")
	return filepath.IsLocal(dir) && !strings.Contains(dir, ":") && !slices.Contains(strings.Split(dir, "/"), "..")
}

// describe tells how to recognize this Mac on the PC, and names the stored PC
// that a new one may replace. Every Host starts with the same name, so the ID
// and the choices have to tell them apart.
func describe(w io.Writer, mac string, old *devices.Former) {
	fmt.Fprintf(w, "The PC will show this Mac as %s.\n", mac)
	if old == nil {
		return
	}
	fmt.Fprintf(w, "%q (%s) is stored at this address. If it was installed again, the new\nconnection takes its place.\n", old.Alias, old.ID)
	if old.Default {
		fmt.Fprintln(w, "  Moves along: default PC")
	}
	for _, root := range old.Projects {
		fmt.Fprintf(w, "  Moves along: %s\n", root)
	}
	if old.NoKey {
		fmt.Fprintln(w, "This copy of WinRei cannot use its key for the stored PC, so any PC that answers\ntakes its place. If it is a different PC, stop and pair the stored one again\nfirst. If it is the same PC and still lists this Mac, remove it there first.")
	} else {
		fmt.Fprintln(w, "If it is a different PC, stop and pair again once winrei discover lists the\nstored one at another address. Then both stay.")
	}
}

// report tells what a new connection did to the stored PCs. It speaks even if
// the first check failed or was interrupted, because the PC is stored by then.
func report(w io.Writer, pc devices.Paired, old *devices.Former, err error) {
	if pc.ID == "" {
		return
	}
	if err != nil && !pc.Kept {
		fmt.Fprintf(w, "%q (%s) is connected, but its check did not finish. To undo it, use winrei revoke.\n", pc.Alias, pc.ID)
	}
	if pc.Kept && err == nil {
		fmt.Fprintln(w, "Kept the existing pairing with this PC.")
	}
	if pc.Replaced {
		fmt.Fprintf(w, "It took the place of %q (%s).\n", old.Alias, old.ID)
	} else if old != nil && old.ID != pc.ID {
		fmt.Fprintf(w, "The stored %q (%s) stays as well.\n", old.Alias, old.ID)
	}
	if pc.Twice {
		fmt.Fprintln(w, "If the PC lists this Mac twice, remove the older entry there.")
	}
}

// A producer can keep stdin open indefinitely. The CLI process must still
// exit on interrupt without submitting any digits or logging the input.
func readCode(ctx context.Context, in io.Reader) ([]byte, error) {
	type input struct {
		code []byte
		err  error
	}
	done := make(chan input)
	go func() {
		code, err := io.ReadAll(io.LimitReader(in, 9))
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
