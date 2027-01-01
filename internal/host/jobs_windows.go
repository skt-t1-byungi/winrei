// Package host coordinates authorized Windows operations. No endpoint is
// enabled by default. Derive each principal from a verified local grant.
package host

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"unicode/utf8"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/local"
	"github.com/skt-t1-byungi/winrei/internal/host/process"
	"github.com/skt-t1-byungi/winrei/internal/host/tree"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/desktop"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"golang.org/x/sys/windows"
)

var (
	ErrBusy     = errors.New("workspace in use or previous execution requires reconciliation")
	ErrLookup   = errors.New("request already recorded or uncertain; look up the original key")
	ErrInstance = errors.New("no matching active managed instance")
)

type Host struct {
	shared    *sync.Map // same worker, distinct authenticated observers
	authority Authority // service-backed checks in a delegated worker
	Policy    access.Policy
	active    sync.Map                // workspace directory -> *Job, one per workspace
	record    func(string, any) error // internal persistence seam for crash tests
}

func (h *Host) write(path string, value any) error {
	if h.record != nil {
		return h.record(path, value)
	}
	return local.Write(path, value)
}

// Input is a local harness convenience. Use the client's existing manifest
// calculation to exercise input checks without defining a transport.
type Input struct {
	Files   []workspace.File
	Payload map[string][]byte
	// Streams are caller-owned, EOF-delimited alternatives to Payload. Omit
	// unchanged files from both maps. An empty reader supplies an empty file.
	Streams  map[string]io.Reader
	Reviewed []tree.Conflict
}

// A job keeps its original pause generation, even when it was the empty
// string. A new channel must prove its own authority for that generation.
type syncGrant struct {
	watch    tree.Watch
	auditing sync.Mutex // one audit across all control channels for this job
	epoch    string
	tree     *tree.Tree
}

type Options struct {
	syncGrant     *syncGrant
	control       *controlRun
	GUI, NoRetain bool
	Tail          bool // the result keeps the end of long output, not its start
	// Existing verifies the last accepted input without changing the workspace.
	Existing bool
	Replace  *Job
}

type Job struct {
	syncGrant  *syncGrant
	control    *controlRun
	targets    *windowSet
	child      *process.Child
	key        contract.Key
	id         string
	who        access.Principal
	gui        bool
	done       chan struct{}
	directDone chan struct{}
	directErr  error
	result     contract.Result
	err        error
}

func (j *Job) ID() string { return j.id }

func (j *Job) Done() <-chan struct{} { return j.done }

func (j *Job) Wait() (contract.Result, error) { <-j.done; return j.result, j.err }

func token(parts ...string) string {
	b, _ := json.Marshal(parts)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

func (h *Host) base(who access.Principal, k contract.Key) string {
	return filepath.Join(h.Policy.Dir, "workspaces", token(k.DeviceID, who.Mac, who.Generation, k.WorkspaceID))
}

func receipt(base string, k contract.Key) string {
	return filepath.Join(base, token(k.RequestID)+".job")
}

func (h *Host) check(who access.Principal, k contract.Key, fn func() error) error {
	if who.Device != k.DeviceID || k.WorkspaceID == "" || k.RequestID == "" {
		return access.ErrDenied
	}
	return h.grants().Admit(who, fn)
}

// plan checks the manifest and inline bytes without consuming any streams.
func (in Input) plan(id string) ([]tree.File, map[string]int64, error) {
	sizes := make(map[string]int64)
	if workspace.InputID(in.Files) != id {
		return nil, nil, errors.New("manifest differs from requested input")
	}
	files := make([]tree.File, 0, len(in.Files))
	sent := 0
	for _, f := range in.Files {
		digest, err := hex.DecodeString(f.SHA256)
		if err != nil || len(digest) != 32 || hex.EncodeToString(digest) != f.SHA256 || f.Size < 0 {
			return nil, nil, errors.New("invalid file identity")
		}
		data, ok := in.Payload[f.Path]
		if ok {
			sent++
			if data == nil || int64(len(data)) != f.Size {
				return nil, nil, errors.New("incomplete file")
			}
		}
		sizes[f.Path] = f.Size
		files = append(files, tree.File{Name: f.Path, Digest: [32]byte(digest), Data: data})
	}
	if sent != len(in.Payload) {
		return nil, nil, errors.New("unexpected payload")
	}
	if err := tree.CheckManifest(files); err != nil {
		return nil, nil, err
	}
	return files, sizes, nil
}

// start holds a cross-process workspace lease from transfer through Wait.
// An accepted but unconfirmed start leaves a durable fence. After a Host
// crash only a restart of Windows frees that workspace. A Mac's requests go
// through a Lease instead. Both end in launch.
func (h *Host) start(ctx context.Context, who access.Principal, req contract.Request, in Input, opts Options) (*Job, contract.Result, error) {
	res := contract.Result{Key: req.Key, State: contract.Denied, Reason: "Access denied."}
	if err := res.Validate(req); err != nil {
		return nil, res, err
	}
	base := h.base(who, req.Key)
	if err := h.check(who, req.Key, func() error { return os.MkdirAll(base, 0700) }); err != nil {
		return nil, res, err
	}
	path := receipt(base, req.Key)
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		return nil, contract.Result{}, ErrLookup
	}
	// Serialize all writers, including a replacement staging privately
	// while the exact incumbent still holds workspace.lock. The reservation
	// remains held across graceful shutdown and acquisition of that lock.
	writer, err := local.Lock(filepath.Join(base, "writer.lock"), false)
	if err != nil {
		return nil, res, ErrBusy
	}
	defer writer.Close()
	if _, err = os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		return nil, contract.Result{}, ErrLookup
	}
	if err := ctx.Err(); err != nil {
		res.State, res.Reason = contract.TransportFailed, "Disconnected before submission."
		return nil, res, err
	}

	var lease *os.File
	var job *Job
	defer func() {
		if job == nil && lease != nil {
			lease.Close()
		}
	}()
	acquire := func() error {
		var err error
		lease, err = h.takeWorkspace(who, base)
		return err
	}
	if opts.Replace != nil {
		if err := h.checkReplacement(who, req, opts); err != nil {
			return nil, res, err
		}
	} else if err := acquire(); err != nil {
		return nil, res, err
	}

	var release func()
	defer func() {
		if release != nil {
			release()
		}
	}()
	manifest := filepath.Join(base, "accepted.dat")
	var t *tree.Tree
	err = h.check(who, req.Key, func() error {
		res.State, res.Reason = contract.TransferFailed, "Verify workspace input and resolve conflicts."
		if opts.Existing {
			if in.Payload != nil || in.Streams != nil || in.Files != nil || in.Reviewed != nil {
				return errors.New("existing input cannot include edits")
			}
			if err = local.Read(manifest, &in.Files); err != nil {
				return err
			}
		}
		t, err = tree.Open(base)
		return err
	})
	if err != nil {
		return nil, res, err
	}
	// A stalled source must not block pause, revocation or another workspace.
	files, sizes, err := in.plan(req.InputID)
	if err != nil {
		return nil, res, err
	}
	streams := in.Streams
	if opts.Replace != nil && len(in.Payload) != 0 {
		// Flush inline edits privately too. No source is consumed twice or
		// trusted to remain readable after the incumbent receives WM_CLOSE.
		streams = make(map[string]io.Reader, len(in.Streams)+len(in.Payload))
		maps.Copy(streams, in.Streams)
		for i, f := range files {
			if f.Data == nil {
				continue
			}
			if _, dup := streams[f.Name]; dup {
				return nil, res, errors.New("duplicate file payload")
			}
			streams[f.Name] = bytes.NewReader(f.Data)
			files[i].Data = nil
		}
	}
	transfer, err := t.Stage(files, sizes, streams)
	if err != nil {
		return nil, res, err
	}
	if opts.Replace != nil {
		err = h.replace(ctx, who, req, opts, transfer, in.Reviewed, nil)
		if err == nil {
			err = acquire()
		}
		if err != nil {
			if errors.Is(err, access.ErrDenied) {
				res.State, res.Reason = contract.Denied, "Access denied."
			}
			return nil, res, errors.Join(err, transfer.Close())
		}
	}
	var dir string
	res.State, res.Reason = contract.Denied, "Access denied."
	err = h.check(who, req.Key, func() error {
		res.State, res.Reason = contract.TransferFailed, "Verify workspace input and resolve conflicts."
		if err := ctx.Err(); err != nil {
			return err
		}
		if !opts.Existing {
			if err = transfer.Resolve(in.Reviewed...); err != nil {
				return err
			}
		}
		release, err = t.Pin(files, sizes)
		if err != nil {
			return err
		}
		if !opts.Existing {
			if err = h.write(manifest, in.Files); err != nil {
				return err
			}
		}
		dir, err = t.Dir(req.Dir)
		return err
	})
	if cleanup := transfer.Close(); cleanup != nil {
		return nil, res, errors.Join(err, cleanup)
	}
	if err != nil {
		return nil, res, err
	}
	release = sync.OnceFunc(release)
	res.State, res.Reason = contract.Denied, "Access denied."
	err = h.check(who, req.Key, func() error {
		var e error
		job, res, e = h.launch(ctx, who, req, opts, dir, lease, release)
		return e
	})
	return job, res, err
}

// launch runs under the caller's current policy check. The workspace lock
// is transferred directly to the job. The caller releases it on failure.
func (h *Host) launch(ctx context.Context, who access.Principal, req contract.Request, opts Options, dir string, lease *os.File, release func()) (*Job, contract.Result, error) {
	base := h.base(who, req.Key)
	path := receipt(base, req.Key)
	fence := filepath.Join(base, "active")
	res := contract.Result{Key: req.Key, State: contract.Denied, Reason: "Access denied."}
	var job *Job
	err := func() error {
		if opts.GUI {
			if err := desktop.Ready(); err != nil {
				return err
			}
		}
		// A disconnect before admission must not turn a completed upload into
		// an unattended launch. Once intent is committed, only lookup is safe.
		if err := ctx.Err(); err != nil {
			res.State, res.Reason = contract.TransportFailed, "Disconnected before submission."
			return err
		}
		// Commit intent before CreateProcess. Losing the acknowledgement can
		// never turn this request into a second launch.
		res.State, res.Reason, res.VerifiedInputID = contract.Unknown, "Look up the original request.", req.InputID
		id := rand.Text()
		if err := h.write(path, pendingReceipt{res, id}); err != nil {
			return err
		}
		record := executionFence{Key: req.Key, RunID: id, InputID: req.InputID, Reserved: true, Boot: bootSequence(), Uptime: windows.DurationSinceBoot()}
		if err := h.write(fence, record); err != nil {
			return err
		}
		child, err := process.Start(dir, req.Program, !opts.NoRetain, func() error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if d, ok := h.authority.(*delegated); ok {
				if err := d.confirmStart(); err != nil {
					return err
				}
			}
			release()
			release = nil
			return ctx.Err()
		}, req.Args...)
		if err != nil {
			res.State, res.Reason = contract.LaunchFailed, launchReason(err)
			return errors.Join(err, h.write(path, pendingReceipt{res, id}), os.Remove(fence))
		}
		job = &Job{syncGrant: opts.syncGrant, control: opts.control, child: child, key: req.Key, id: id, who: who, gui: opts.GUI, done: make(chan struct{}), directDone: make(chan struct{})}
		if job.gui {
			job.targets = &windowSet{}
		}
		h.registry().Store(base, job)
		res.RunID = id
		// Persist the live identity before acknowledging it. Even if this
		// write fails, keep supervising the child and report the error at Wait.
		job.err = h.write(path, res)
		go h.finish(job, base, lease, res, opts)
		return nil
	}()
	return job, res, err
}

// The detail stays local, because it can name paths and accounts.
func launchReason(err error) string {
	switch {
	case errors.Is(err, process.ErrBatch):
		return contract.BatchFile
	case errors.Is(err, process.ErrNotFound):
		return contract.ProgramNotFound
	}
	return contract.NotStarted
}

type Logs struct{ Stdout, Stderr Log }

// Log is a retained stream. A Mac asks for its start or its end, so keep both.
// Stream is the start, which is all that earlier Hosts stored and can read.
type Log struct {
	contract.Stream
	End []byte `json:",omitempty"` // the last bytes after the start
}

func retained(o process.Output) Log {
	return Log{contract.Stream{Bytes: o.Bytes, Truncated: len(o.End) > 0, Incomplete: o.Err != nil}, o.End}
}

// excerpt copies up to limit bytes from the start of the output, or from its
// end for a Mac that negotiated tail.
func (l Log) excerpt(limit int, tail bool) contract.Stream {
	s := l.Stream
	if !tail {
		s.Bytes = slices.Clone(l.Bytes[:min(len(l.Bytes), limit)])
		s.Truncated = l.Truncated || len(l.Bytes) > limit
		return s
	}
	end := l.End[max(0, len(l.End)-limit):]
	start := l.Bytes[max(0, len(l.Bytes)-(limit-len(end))):]
	s.Bytes = slices.Concat(start, end)
	s.Truncated = len(l.Bytes)+len(l.End) > limit
	if s.Truncated {
		for range utf8.UTFMax - 1 { // begin with a whole character
			if !utf8.RuneStart(s.Bytes[0]) {
				s.Bytes = s.Bytes[1:]
			}
		}
	} else if l.Truncated {
		// An earlier Host dropped the end. Nothing is missing at the start.
		s.Incomplete = true
	}
	return s
}

func (h *Host) finish(j *Job, base string, lease *os.File, r contract.Result, opts Options) {
	// Publish a direct exit as soon as we know a descendant is still
	// keeping the workspace busy. In the common case release the lease first.
	publish := sync.OnceFunc(func() { j.result = r; j.directErr = j.err; close(j.directDone) })
	defer close(j.done)
	defer publish()
	defer lease.Close()
	defer h.registry().Delete(base)
	p, err := j.child.Wait()
	if j.syncGrant != nil {
		j.syncGrant.watch.Close()
	}
	if j.targets != nil {
		j.targets.close()
		if j.control != nil {
			j.control.close()
		}
	}
	j.err = errors.Join(j.err, err)

	if p.State == nil {
		j.child.WaitFamily(publish)
		return
	}
	r.State, r.Reason = contract.Exited, ""
	logs := Logs{retained(p.Stdout), retained(p.Stderr)}
	r.Exit = &contract.Exit{Code: uint32(p.State.ExitCode()), Elapsed: p.Elapsed, Stdout: logs.Stdout.excerpt(v1.MaxExcerpt, opts.Tail), Stderr: logs.Stderr.excerpt(v1.MaxExcerpt, opts.Tail)}
	if !opts.NoRetain {
		if err = saveLogs(base, j.id, logs); err == nil {
			r.Exit.LogRef = j.id
		} else {
			j.err = errors.Join(j.err, err)
		}
	}
	// Receipts survive log eviction and never contain raw output.
	saved := r
	exit := *r.Exit
	for _, s := range []*contract.Stream{&exit.Stdout, &exit.Stderr} {
		s.Truncated = s.Truncated || len(s.Bytes) > 0
		s.Bytes = nil
	}
	saved.Exit = &exit
	if err = h.write(receipt(base, j.key), saved); err != nil {
		j.err = errors.Join(j.err, err)
		j.child.WaitFamily(publish)
		return
	}
	if err = j.child.WaitFamily(publish); err != nil {
		j.err = errors.Join(j.err, err)
		return
	}
	j.err = errors.Join(j.err, os.Remove(filepath.Join(base, "active")))
}

// Keep the most recent eight bounded log pairs per workspace.
func saveLogs(base, id string, logs Logs) error {
	dir := filepath.Join(base, "logs")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	path := filepath.Join(dir, id+".log")
	if fi, err := os.Lstat(dir); err != nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		return os.ErrPermission
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		return os.ErrExist
	}
	if err := pruneLogs(dir); err != nil {
		return err
	}
	return local.Create(path, logs)
}

// Serialize eviction against readers. The workspace lease serializes writers.
// A suffix or a run-shaped filename alone never proves ownership.
func pruneLogs(dir string) error {
	lock, err := local.Lock(filepath.Join(dir, "records.lock"), true)
	if err != nil {
		return err
	}
	defer lock.Close()
	files, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var old []os.FileInfo
	for _, f := range files {
		if !f.Type().IsRegular() || filepath.Ext(f.Name()) != ".log" {
			continue
		}
		info, err := f.Info()
		if err != nil {
			return err
		}
		old = append(old, info)
	}
	if len(old) < 8 {
		return nil
	}
	slices.SortFunc(old, func(a, b os.FileInfo) int { return b.ModTime().Compare(a.ModTime()) })
	kept := 0
	for _, info := range old {
		file, err := local.PinRemoval(filepath.Join(dir, info.Name()))
		if err != nil {
			continue
		}
		if local.Protected(file) {
			if kept < 7 {
				kept++
			} else {
				err = local.DeletePinned(file)
			}
		}
		if err = errors.Join(err, file.Close()); err != nil {
			return err
		}
	}
	return nil
}

// Lookup returns only confirmed results or explicit uncertainty. A live
// handle is separate from the draft foreground observation.
func (h *Host) Lookup(who access.Principal, k contract.Key) (r contract.Result, live *Job, err error) {
	err = h.check(who, k, func() error {
		base := h.base(who, k)
		if e := local.Read(receipt(base, k), &r); e != nil {
			return e
		}
		if r.Key != k {
			return ErrLookup
		}
		// A confirmed direct exit can coexist with a leased process family.
		if v, ok := h.registry().Load(base); ok && v.(*Job).key == k {
			live = v.(*Job)
			r.RunID = live.id
		}
		if r.Exit != nil && r.Exit.LogRef != "" {
			if _, e := os.Stat(filepath.Join(base, "logs", r.RunID+".log")); e != nil {
				r.Exit.LogRef = ""
			}
		}
		return nil
	})
	return
}

func (h *Host) Logs(who access.Principal, k contract.Key, id string) (out Logs, err error) {
	err = h.check(who, k, func() error {
		base := h.base(who, k)
		var r contract.Result
		if local.Read(receipt(base, k), &r) != nil || r.Key != k || r.Exit == nil || id == "" || id != r.Exit.LogRef {
			return ErrInstance
		}
		return local.Read(filepath.Join(base, "logs", id+".log"), &out)
	})
	return
}

func (h *Host) Pull(who access.Principal, k contract.Key, name string) (out []byte, err error) {
	err = h.check(who, k, func() error {
		base := h.base(who, k)
		t, e := tree.Open(base)
		if e != nil {
			return e
		}
		out, e = t.Read(name)
		return e
	})
	return
}

func (h *Host) registry() *sync.Map {
	if h.shared != nil {
		return h.shared
	}
	return &h.active
}
