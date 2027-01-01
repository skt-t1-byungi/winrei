// Package client coordinates one selected Mac workspace and authenticated Host.
// Interfaces here are client dependencies. The wire adapter needs joint review.
package client

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

// Registry holds the paired PCs. Check may run a probe and save its result.
// Live and Authorize only ask for the current access.
type Registry interface {
	Resolve(explicit, project string) (devices.Device, error)
	MacID() (string, error)
	Check(context.Context, string) (devices.Device, error)
	Live(context.Context, string) (devices.Device, error)
	Authorize(context.Context, devices.Device) error
}

type Launch struct {
	contract.Request
	GUI, Control, Input, Background, NoRetain, Live bool
	ReplaceRun, RequestedArch                       string
}

// Every operation must authorize the exact key against live Host state.
// Start must compare the input identity and atomically validate replacement
// ownership. It must never kill by program name.
type Host interface {
	workspace.Peer
	CurrentInput(context.Context, contract.Key) (string, error)
	Start(context.Context, Launch) (contract.Result, error)
	Lookup(context.Context, contract.Key) (contract.Result, error)
	// Cancel with force also ends the processes that ignore a graceful close.
	Cancel(_ context.Context, _ contract.Key, run string, force bool) (contract.Result, error)
	// Logs returns what the PC kept, also with ErrLogStart or ErrLogEnd.
	Logs(context.Context, contract.Key, string) (v1.Logs, error)
	CodePage(context.Context, contract.Key) (uint32, error)
	Pull(context.Context, contract.Key, string, io.Writer) (string, error)
	Windows(context.Context, contract.Key, string) ([]Window, error)
	Place(context.Context, contract.Key, string, string, Rect) error
	Capture(context.Context, contract.Key, string, string) (Image, error)
}

type Client struct {
	Registry     Registry
	Host         Host
	Root, Target string
	// Trash moves a folder to the Trash of this Mac and returns its new path.
	// Without it, Settle replaces nothing that would be lost.
	Trash func(dir string) (string, error)
	// Progress, if set, hears each step of Run before it starts.
	Progress func(devices.Device, Step)
	// WatchOutput protects a redirected receipt stream from being uploaded.
	WatchOutput os.FileInfo
}

// Step is what Run waits for.
type Step string

const (
	StepConnect Step = "connecting"
	StepSend    Step = "sending files"
	StepRun     Step = "running"
)

type Options struct {
	Program, Dir                                                   string
	Args, Allow, Exclude                                           []string
	Exec, GUI, Control, Input, Replace, Background, NoRetain, Live bool
}

type Outcome struct {
	contract.Result
	Sent, Deleted       int
	Arch, RequestedArch string
	PC                  string   // the name that this Mac shows for it
	Withheld            []string // sensitive files that were not sent
	// NoTail means that an older Host kept the start of long output, so a
	// truncated stream lacks its end.
	NoTail bool
}

var (
	ErrUnavailable = errors.New("Host connection unavailable; no command submitted")
	ErrScope       = errors.New("select a unique receipt from this device and workspace")
	ErrUnknown     = errors.New("outcome unknown; use status with the original request ID, do not resubmit")
	ErrDesktop     = errors.New("desktop not ready; unlock or reconnect and retry only the visual check")
	ErrClosed      = errors.New("the app has closed; its windows are gone")
	// Logs writes everything that the PC kept before it returns one of these.
	ErrLogStart   = errors.New("the PC kept only the end of this log")
	ErrLogEnd     = errors.New("the end of this log may be missing")
	ErrOldHost    = fmt.Errorf("an earlier version of WinRei on the PC keeps only the start: %w", ErrLogEnd)
	ErrReceipt    = errors.New("could not persist job receipt")
	ErrNoForce    = errors.New("WinRei on this PC cannot force a stop; update it there")
	ErrNotStopped = errors.New("forced stop not confirmed; some of its processes may remain, also when status shows an exit")
	ErrReplace    = errors.New("replacement requires a unique live managed GUI instance in this workspace")
)

// Leftover is a project that stays busy although its last command has ended.
// Something that the command started probably still runs.
type Leftover struct {
	RunID string
	Cause error
}

func (e Leftover) Error() string { return e.Cause.Error() }
func (e Leftover) Unwrap() error { return e.Cause }

// leftover explains a busy project by the last command that this Mac sent.
func leftover(k contract.Key, err error) error {
	if !errors.Is(err, sshwire.Fault("busy")) {
		return err
	}
	list, _ := activity.Recent()
	i := slices.IndexFunc(list, func(e activity.Entry) bool {
		return e.DeviceID == k.DeviceID && e.WorkspaceID == k.WorkspaceID && e.State != "conflict" && e.State != "resolved"
	})
	if i < 0 || list[i].State != string(contract.Exited) || list[i].RunID == "" {
		return err
	}
	return Leftover{list[i].RunID, err}
}

func (c Client) scope() (workspace.Options, contract.Key, error) {
	d, e := c.Registry.Resolve(c.Target, c.Root)
	if e != nil {
		return workspace.Options{}, contract.Key{}, e
	}
	return c.deviceScope(d)
}

// A fresh approval cannot inherit a prior pairing's grants or run identities.
func (c Client) deviceScope(d devices.Device) (workspace.Options, contract.Key, error) {
	mac, e := c.Registry.MacID()
	if e != nil {
		return workspace.Options{}, contract.Key{}, e
	}
	if mac == "" || d.Enrollment == "" {
		return workspace.Options{}, contract.Key{}, devices.ErrIdentity
	}
	opts := workspace.Options{Root: c.Root, MacID: mac + "." + d.Enrollment, DeviceID: d.ID}
	id, e := workspace.ID(opts)
	return opts, contract.Key{DeviceID: d.ID, WorkspaceID: id}, e
}

func (c Client) ready(ctx context.Context, key contract.Key, desktop bool) (devices.Device, error) {
	d, err := c.Registry.Live(ctx, key.DeviceID)
	if err != nil {
		return d, err
	}
	_, current, err := c.deviceScope(d)
	if err != nil {
		return d, err
	}
	if d.ID != key.DeviceID || current.WorkspaceID != key.WorkspaceID {
		return d, devices.ErrIdentity
	}
	if d.State != "ready" {
		return d, devices.ErrDenied
	}
	if desktop && d.Desktop != "ready" {
		return d, ErrDesktop
	}
	if c.Host == nil {
		return d, ErrUnavailable
	}
	return d, nil
}

func find(key contract.Key, id string) (activity.Entry, error) {
	entries, e := activity.Recent()
	if e != nil {
		return activity.Entry{}, e
	}
	var found activity.Entry
	for _, entry := range entries {
		if id == "" || entry.DeviceID != key.DeviceID || entry.WorkspaceID != key.WorkspaceID || (entry.RunID != id && entry.RequestID != id) {
			continue
		}
		if found.RequestID != "" {
			return activity.Entry{}, ErrScope
		}
		found = entry
	}
	if found.RequestID == "" {
		return found, ErrScope
	}
	return found, nil
}

func (c Client) Conflict(ctx context.Context, id, dest string) (*workspace.Conflict, error) {
	opts, k, e := c.scope()
	if e != nil {
		return nil, e
	}
	conflict, e := conflictAt(k, id)
	if e != nil {
		return nil, e
	}
	if dest != "" {
		if e = checkNewOutput(dest); e != nil {
			return nil, e
		}
		if _, e = c.ready(ctx, k, false); e != nil {
			return nil, e
		}
		opts.CheckAccess = func() error { return c.checkScope(ctx, k) }
		e = workspace.Recover(ctx, opts, c.Host, *conflict, dest)
		if link, ok := errors.AsType[*os.LinkError](e); ok && errors.Is(link, os.ErrExist) {
			return nil, errNewOutput
		}
	}
	return conflict, e
}

// Permission changes are local and require the explicit stable device ID.
func (c Client) Permission(ctx context.Context, name string, allow bool) error {
	w, k, err := c.scope()
	if err != nil {
		return err
	}
	if c.Target == "" || c.Target != k.DeviceID {
		return errors.New("supply the exact paired device ID with --target")
	}
	return workspace.Remember(ctx, w, name, allow)
}

func (c Client) Preview(ctx context.Context, exclude []string) (workspace.Manifest, error) {
	w := workspace.Options{Root: c.Root, Exclude: exclude}
	if c.Target != "" {
		scoped, _, err := c.scope()
		if err != nil {
			return workspace.Manifest{}, err
		}
		w.MacID, w.DeviceID = scoped.MacID, scoped.DeviceID
		w.Grants, err = workspace.Remembered(ctx, w)
		if err != nil {
			return workspace.Manifest{}, err
		}
	}
	return workspace.Preview(ctx, w)
}

// Re-resolve the selected pairing after lease waits, then check live access.
// A cached ready state alone never authorizes a read or write.
func (c Client) checkScope(ctx context.Context, k contract.Key) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	d, err := c.Registry.Resolve(c.Target, c.Root)
	if err != nil {
		return err
	}
	_, current, err := c.deviceScope(d)
	if err != nil {
		return err
	}
	if current.DeviceID != k.DeviceID || current.WorkspaceID != k.WorkspaceID {
		return devices.ErrIdentity
	}
	switch d.State {
	case "paused":
		return devices.ErrPaused
	case "identity-changed":
		return devices.ErrIdentity
	case "offline":
		return devices.ErrOffline
	case "ready":
	default:
		return devices.ErrDenied
	}
	if c.Host == nil {
		return ErrUnavailable
	}
	if h, ok := c.Host.(*remote); ok && h.lease != nil && h.lease.conn != nil {
		_, err := h.lease.authorize(ctx, false)
		return err
	}
	return c.Registry.Authorize(ctx, d)
}

func (c Client) prepare(ctx context.Context, w *workspace.Options, k contract.Key) error {
	stored, err := workspace.Remembered(ctx, *w)
	if err != nil {
		return err
	}
	w.Grants = append(w.Grants, stored...)
	w.CheckAccess = func() error {
		if err := c.checkScope(ctx, k); err != nil {
			return err
		}
		return workspace.CheckGrants(*w, k.WorkspaceID, stored)
	}
	return nil
}

func (c Client) Run(ctx context.Context, opt Options) (out Outcome, _ error) {
	if opt.Program == "" || opt.Dir == "" || opt.Replace && (!opt.GUI || opt.Exec) ||
		opt.Input && !opt.Control || opt.Control && (!v1.ControlEnabled || !opt.GUI || opt.Background) ||
		(opt.Exec || opt.Live) && len(opt.Allow)+len(opt.Exclude) > 0 ||
		opt.Live && (!v1.SyncEnabled || opt.Exec || opt.GUI == opt.Background) {
		return out, errors.New("invalid launch options")
	}
	dir := strings.ReplaceAll(opt.Dir, "\\", "/")
	opt.Dir = path.Clean(dir)
	if slices.Contains(strings.Split(dir, "/"), "..") || !v1.ValidDir(opt.Dir) {
		return out, errors.New("invalid working directory")
	}
	invalid := func(s string) bool { return !utf8.ValidString(s) || strings.IndexByte(s, 0) >= 0 }
	if invalid(opt.Program) || slices.ContainsFunc(opt.Args, invalid) {
		return out, errors.New("invalid command or argument")
	}
	d, e := c.Registry.Resolve(c.Target, c.Root)
	if e != nil {
		return out, e
	}
	out.PC = d.Alias
	w, k, e := c.deviceScope(d)
	if e != nil {
		return out, e
	}
	root, e := filepath.Abs(w.Root)
	if e != nil {
		return out, e
	}
	k.RequestID = rand.Text()
	out.Key = k
	step := func(d devices.Device, s Step) {
		if c.Progress != nil {
			c.Progress(d, s)
		}
	}
	step(d, StepConnect)
	d, e = c.ready(ctx, k, opt.GUI)
	if e != nil {
		return out, e
	}
	out.Arch = d.Arch
	var transaction *remote
	if base, ok := c.Host.(*remote); ok {
		transaction = &remote{open: base.open}
		c.Host = transaction
		defer func() {
			if transaction.lease != nil {
				transaction.lease.Close()
			}
		}()
	}
	defer func() { out.NoTail = transaction != nil && transaction.noTail.Load() }()
	w.Exclude = opt.Exclude
	w.GrantLive = opt.Live
	if !opt.Exec {
		if err := c.prepare(ctx, &w, k); err != nil {
			return out, err
		}
	}
	for _, path := range opt.Allow {
		w.Grants = append(w.Grants, workspace.Grant{WorkspaceID: k.WorkspaceID, Path: path})
	}
	cmd := Launch{Live: opt.Live, Key: k, Dir: opt.Dir, Program: opt.Program, Args: opt.Args, GUI: opt.GUI, Control: opt.Control, Input: opt.Input, Background: opt.Background || opt.GUI, NoRetain: opt.NoRetain}
	if opt.Replace {
		cmd.ReplaceRun, e = c.replacement(ctx, k, opt.Dir, opt.Program)
		if e != nil {
			return out, e
		}
	}
	if transaction != nil {
		transaction.launch = &cmd
		w.Replacing = opt.Replace
	}
	var selection string
	w.CheckInput = func(m workspace.Manifest) error {
		if opt.Live {
			selection = m.SelectionID
		}
		out.Withheld = m.Withheld()
		if transaction == nil {
			return nil
		}
		if m.Architecture != "" && m.Architecture != d.Arch {
			return fmt.Errorf("requested %s requires a matching PC (selected %s)", m.Architecture, d.Arch)
		}
		return transaction.preflight(m.InputID, m.Architecture)
	}
	submitted := false
	launch := func(v workspace.Verified) error {
		if v.WorkspaceID != k.WorkspaceID || v.InputID == "" {
			return ErrScope
		}
		cmd.InputID = v.InputID
		cmd.RequestedArch = v.Architecture
		out.RequestedArch = v.Architecture
		out.Sent, out.Deleted = v.Sent, v.Deleted
		if transaction != nil && transaction.lease != nil {
			if err := c.checkScope(ctx, k); err != nil {
				return err
			}
			if opt.GUI {
				if _, err := transaction.lease.authorize(ctx, true); err != nil {
					return err
				}
			}
		} else if _, err := c.ready(ctx, k, opt.GUI); err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		entry := activity.Entry{LiveSelection: selection, DeviceID: k.DeviceID, WorkspaceID: k.WorkspaceID, RequestID: k.RequestID, InputID: v.InputID, State: "submitting", GUI: opt.GUI, Control: opt.Control, Input: opt.Input, Background: opt.Background, ProjectRoot: root, Withheld: out.Withheld}
		if opt.GUI {
			entry.ProgramHash = programHash(opt.Dir, opt.Program)
		}
		if activity.Save(entry) != nil {
			return ErrReceipt
		}
		submitted = true
		step(d, StepRun)
		reply, err := c.Host.Start(ctx, cmd)
		// The first call may have had side effects even on a transport error.
		// Only a scoped lookup is safe. Preserve any observed run ID.
		if err != nil || !valid(reply, entry) || reply.State == contract.Unknown {
			if valid(reply, entry) && reply.RunID != "" {
				// The client might quit while the recovery lookup is pending.
				entry.State, entry.RunID = string(contract.Unknown), reply.RunID
				if activity.Update(entry) != nil {
					out.Result = uncertain(entry)
					return errors.Join(ErrUnknown, ErrReceipt)
				}
			}
			if _, check := c.ready(ctx, k, false); check == nil && ctx.Err() == nil {
				reply, err = c.lookup(ctx, entry)
				if reply.State == contract.Running && !opt.Background && !opt.GUI {
					entry.RunID = reply.RunID
					reply = uncertain(entry) // its result was not observed
				}
			} else {
				err = ErrUnknown
			}
		}
		out.Result, err = record(entry, reply, err)
		return err
	}
	if opt.Exec {
		id, err := c.Host.CurrentInput(ctx, k)
		if err != nil {
			return out, err
		}
		if transaction != nil {
			if err := transaction.preflight(id, ""); err != nil {
				return out, err
			}
		}
		e = launch(workspace.Verified{InputID: id, WorkspaceID: k.WorkspaceID})
	} else {
		step(d, StepSend)
		e = workspace.Sync(ctx, w, c.Host, launch)
	}
	if e != nil && !submitted {
		var conflicts workspace.Conflicts
		if errors.As(e, &conflicts) && len(conflicts) > 0 {
			conflict := &conflicts[0]
			entry := activity.Entry{DeviceID: k.DeviceID, WorkspaceID: k.WorkspaceID, RequestID: k.RequestID, State: "conflict", Path: conflict.Path, Conflict: conflict, ProjectRoot: root, Conflicts: conflicts}
			for _, f := range conflicts {
				if slices.Contains(opt.Allow, f.Path) {
					entry.Once = append(entry.Once, f.Path)
				}
			}
			if activity.Save(entry) != nil {
				return out, ErrReceipt
			}
		}
		out.State = contract.TransferFailed
		e = leftover(k, e)
	}
	return out, e
}

func keyFor(r activity.Entry) contract.Key {
	return contract.Key{DeviceID: r.DeviceID, WorkspaceID: r.WorkspaceID, RequestID: r.RequestID}
}

func valid(r contract.Result, entry activity.Entry) bool {
	if r.Key != keyFor(entry) || entry.InputID == "" || entry.RunID != "" && r.RunID != entry.RunID {
		return false
	}
	if r.RunID != "" && !v1.ValidRun(r.RunID) {
		return false
	}
	if r.State == contract.Running || r.State == contract.Cancelled || r.State == contract.Interrupted {
		return r.RunID != "" && r.Exit == nil && r.VerifiedInputID == entry.InputID
	}
	// The original command is deliberately absent from persisted receipts.
	req := contract.Request{Key: r.Key, InputID: entry.InputID, Program: "redacted", Dir: "."}
	return r.Validate(req) == nil
}

func uncertain(entry activity.Entry) contract.Result {
	return contract.Result{Key: keyFor(entry), VerifiedInputID: entry.InputID, State: contract.Unknown, RunID: entry.RunID, Reason: ErrUnknown.Error()}
}

// Failure to look up a possible submission cannot establish that the original
// command never reached the Host. Keep the key and any verified run identity.
func (c Client) lookup(ctx context.Context, entry activity.Entry) (contract.Result, error) {
	r, err := c.Host.Lookup(ctx, keyFor(entry))
	if err != nil {
		// A partial reply may confirm the run but cannot prove its exit.
		// Pass the validated identity to record, which persists uncertainty.
		if entry.RunID == "" && r.RunID != "" && valid(r, entry) {
			entry.RunID = r.RunID
			return uncertain(entry), nil
		}
		if entry.State == string(contract.Running) && errors.Is(err, sshwire.Fault("not-found")) {
			return uncertain(entry), nil // record must not leave it running
		}
		return uncertain(entry), ErrUnknown
	}
	switch r.State {
	case contract.Denied, contract.Unsupported, contract.TransportFailed, contract.TransferFailed:
		if entry.State != string(r.State) {
			return uncertain(entry), ErrUnknown
		}
	}
	return r, nil
}

func record(entry activity.Entry, r contract.Result, cause error) (contract.Result, error) {
	return recordTo(activity.Update, entry, r, cause)
}

func recordTo(save func(activity.Entry) error, entry activity.Entry, r contract.Result, cause error) (contract.Result, error) {
	var e error
	previousRun := entry.RunID
	if cause == nil && valid(r, entry) && r.State == contract.Unknown {
		entry.RunID = r.RunID
	}
	if cause != nil || !valid(r, entry) || r.State == contract.Unknown {
		r = uncertain(entry)
		e = ErrUnknown
	}
	entry.State, entry.RunID = string(r.State), r.RunID
	if r.Exit != nil {
		entry.ExitCode = &r.Exit.Code
	}
	if err := save(entry); errors.Is(err, activity.ErrChanged) {
		// A different observer won the race. Do not expose the stale reply.
		entry.RunID = previousRun
		return uncertain(entry), ErrUnknown
	} else if err != nil {
		e = errors.Join(e, ErrReceipt)
	}
	return r, e
}

func (c Client) Status(ctx context.Context, id string) (contract.Result, error) {
	o, err := c.report(ctx, id)
	return o.Result, err
}

// Report is Status with the output of an ended command.
func (c Client) Report(ctx context.Context, id string) (Outcome, error) {
	out, err := c.report(ctx, id)
	x := out.Exit
	if err != nil || x == nil || x.LogRef == "" || len(x.Stdout.Bytes)+len(x.Stderr.Bytes) > 0 || !x.Stdout.Truncated && !x.Stderr.Truncated {
		return out, err
	}
	// The PC keeps output only in the log. Without it the outcome still counts.
	logs, err := c.Host.Logs(ctx, out.Key, out.RunID)
	if err == nil || errors.Is(err, ErrLogStart) || errors.Is(err, ErrLogEnd) {
		exit := *x
		ending(&exit.Stdout, logs.Stdout, out.NoTail)
		ending(&exit.Stderr, logs.Stderr, out.NoTail)
		out.Exit = &exit
	}
	return out, nil
}

// ending puts as much of a log into s as the reply to a run has. From an older
// Host, Truncated says that the end is missing, so it stays as it is.
func ending(s *contract.Stream, log contract.Stream, old bool) {
	if log.Incomplete && !s.Incomplete {
		return // an earlier version stored only the start of it
	}
	if from := len(log.Bytes) - v1.MaxExcerpt; from > 0 && !old {
		log.Bytes, log.Truncated = log.Bytes[from:], true
	}
	*s = log
}

func (c Client) report(ctx context.Context, id string) (out Outcome, err error) {
	d, err := c.Registry.Resolve(c.Target, c.Root)
	if err != nil {
		return out, err
	}
	out.PC, out.Arch = d.Alias, d.Arch
	_, k, err := c.deviceScope(d)
	if err != nil {
		return out, err
	}
	if base, ok := c.Host.(*remote); ok {
		host := &remote{open: base.open}
		c.Host = host
		defer func() { out.NoTail = host.noTail.Load() }()
	}
	if r, e := find(k, id); e == nil {
		out.Withheld = r.Withheld
	}
	out.Result, err = c.status(ctx, k, id)
	return out, err
}

func (c Client) status(ctx context.Context, k contract.Key, id string) (contract.Result, error) {
	r, e := find(k, id)
	if e != nil || r.InputID == "" {
		return contract.Result{}, ErrScope
	}
	if _, e = c.ready(ctx, k, false); e != nil {
		return contract.Result{}, e
	}
	result, e := c.lookup(ctx, r)
	if e != nil {
		return result, e
	}
	if r.ExitCode != nil && (result.Exit == nil || *r.ExitCode != result.Exit.Code || !valid(result, r)) {
		return contract.Result{}, ErrScope
	}
	return record(r, result, nil)
}

// Cancel asks the exact run to close. With force the Host then ends what is
// left of it, including children that outlive an already completed command.
func (c Client) Cancel(ctx context.Context, id string, force bool) (contract.Result, error) {
	r, e := c.Status(ctx, id)
	if e != nil {
		return r, e
	}
	if r.State != contract.Running && !(force && r.State == contract.Exited) {
		return r, fmt.Errorf("cannot cancel a job that is %s", r.State)
	}
	entry, e := find(r.Key, r.RequestID)
	if e != nil || entry.State != string(r.State) || entry.RunID != r.RunID {
		return contract.Result{}, ErrScope
	}
	after, e := c.Host.Cancel(ctx, r.Key, r.RunID, force)
	if force && errors.Is(e, sshwire.Fault("unsupported")) {
		return r, ErrNoForce // refused before the request, so nothing changed
	}
	if force && (e != nil || !valid(after, entry) || after.State != contract.Exited) {
		// An exit alone cannot show that the children ended too. Report the
		// missing confirmation even when a lookup then finds that exit.
		return r, ErrNotStopped
	}
	if e != nil || !valid(after, entry) || after.State == contract.Unknown {
		// Cancel is never replayed. A new observation can confirm an exit,
		// but a still-running instance is not proof of cancellation.
		if _, err := c.ready(ctx, r.Key, false); err != nil {
			return uncertain(entry), ErrUnknown
		}
		after, e = c.lookup(ctx, entry)
	}
	return record(entry, after, e)
}

// CodePage returns the code page of the console on the PC, or 0 if the PC does
// not say, as an older Host. Only output that is not UTF-8 needs it.
func (c Client) CodePage(ctx context.Context) uint32 {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second) // the output waits
	defer cancel()
	_, k, err := c.scope()
	if err != nil {
		return 0
	}
	number, err := c.Host.CodePage(ctx, k)
	if err != nil {
		return 0
	}
	return number
}

func (c Client) Logs(ctx context.Context, id string, w io.Writer) error {
	_, k, e := c.scope()
	if e != nil {
		return e
	}
	r, e := find(k, id)
	if e != nil || r.RunID == "" {
		return ErrScope
	}
	if _, e = c.ready(ctx, k, false); e != nil {
		return e
	}
	logs, e := c.Host.Logs(ctx, keyFor(r), r.RunID)
	for _, s := range []contract.Stream{logs.Stdout, logs.Stderr} {
		if _, err := w.Write(s.Bytes); err != nil {
			return err
		}
	}
	return e
}
