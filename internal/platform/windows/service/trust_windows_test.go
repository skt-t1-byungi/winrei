package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func aces(t *testing.T, h windows.Handle) (out []windows.ACCESS_ALLOWED_ACE, sids []string) {
	t.Helper()
	sd, err := windows.GetSecurityInfo(h, windows.SE_KERNEL_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	acl, _, err := sd.DACL()
	if err != nil || acl == nil {
		t.Fatal("no process DACL", err)
	}
	for i := range uint32(acl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(acl, i, &ace); err != nil {
			t.Fatal(err)
		}
		out = append(out, *ace)
		sids = append(sids, (*windows.SID)(unsafe.Pointer(&ace.SidStart)).String())
	}
	return
}

// A disposable suspended child is changed, never the test process or a
// service. The synthetic reader is an unregistered service SID.
func TestExposeRights(t *testing.T) {
	me, session := syntheticSession(t)
	reader, err := windows.StringToSid("S-1-5-80-1-2-3-4-5")
	if err != nil {
		t.Fatal(err)
	}
	self, err := pinProcess(windows.CurrentProcess())
	if err != nil {
		t.Fatal(err)
	}
	defer self.Close()
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	checked := false
	_, err = startWorker(t.Context(), path, []string{"-test.run=^$"}, self, func(_ PinnedPeer, h windows.Handle) bool {
		var token windows.Token
		if e := windows.OpenProcessToken(h, windows.READ_CONTROL|windows.WRITE_DAC, &token); e != nil {
			t.Error(e)
			return false
		}
		defer token.Close()
		for _, bad := range []struct {
			owner   *windows.SID
			session uint32
		}{{reader, session}, {me, session + 1}, {nil, session}} {
			if expose(h, bad.owner, bad.session, reader) == nil {
				t.Error("exposed a mismatched process")
			}
		}
		for i, object := range []windows.Handle{h, windows.Handle(token)} {
			want := []windows.ACCESS_MASK{peerRights, windows.TOKEN_QUERY}[i]
			before, _ := aces(t, object)
			for range 2 { // repeating must not widen or duplicate
				if e := expose(h, me, session, reader); e != nil {
					t.Error("expose", e)
					return false
				}
			}
			after, sids := aces(t, object)
			granted := 0
			for j, sid := range sids {
				if sid == reader.String() {
					granted++
					if after[j].Mask != want || after[j].Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
						t.Errorf("rights %#x, want %#x", after[j].Mask, want)
					}
				}
			}
			if granted != 1 || i == 0 && len(after) != len(before)+1 || i == 1 && len(after) != len(before) {
				t.Error("entries", granted, len(before), len(after))
			}
		}
		checked = true
		return false // roll back
	})
	if !checked || !errors.Is(err, ErrHelper) {
		t.Fatal("child not checked or not rolled back", err)
	}
}

func TestSpecificAccount(t *testing.T) {
	me, _ := syntheticSession(t)
	if !specificAccount(me) || specificAccount(nil) {
		t.Fatal("account classification")
	}
	for _, kind := range []windows.WELL_KNOWN_SID_TYPE{windows.WinWorldSid, windows.WinInteractiveSid, windows.WinBuiltinUsersSid, windows.WinBuiltinAdministratorsSid, windows.WinLocalSystemSid, windows.WinAuthenticatedUserSid, windows.WinLocalServiceSid} {
		sid, err := windows.CreateWellKnownSid(kind)
		if err != nil {
			t.Fatal(err)
		}
		if specificAccount(sid) {
			t.Fatal("group or shared identity accepted", kind)
		}
	}
	unknown, _ := windows.StringToSid("S-1-5-21-1-2-3-513")
	if specificAccount(unknown) {
		t.Fatal("unresolved account accepted")
	}
}

func TestPinIDChanges(t *testing.T) {
	me, session := syntheticSession(t)
	own := windows.GetCurrentProcessId()
	good, err := pinRunning(func() (uint32, error) { return own, nil }, me, session)
	if err != nil {
		t.Fatal(err)
	}
	good.Close()
	calls := 0
	for name, query := range map[string]func() (uint32, error){
		"replaced": func() (uint32, error) { calls++; return own + uint32(calls-1)*4, nil },
		"stopped": func() (uint32, error) {
			calls++
			if calls > 1 {
				return 0, ErrHelper
			}
			return own, nil
		},
		"none": func() (uint32, error) { return 0, nil },
	} {
		calls = 0
		if p, err := pinRunning(query, me, session); err == nil {
			p.Close()
			t.Fatal("accepted", name)
		}
	}
	if p, err := pinRunning(func() (uint32, error) { return own, nil }, me, session+1); err == nil {
		p.Close()
		t.Fatal("wrong session")
	}
	// No WinRei service is registered here, so nothing may be pinned.
	if servicePresent(t) {
		t.Skip("a WinReiHost service exists; its owner must test PinService")
	}
	if p, err := PinService(); err == nil {
		p.Close()
		t.Fatal("pinned an absent service")
	}
}

func servicePresent(t *testing.T) bool {
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseServiceHandle(m)
	h, err := windows.OpenService(m, windows.StringToUTF16Ptr(serviceName), windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return false
	}
	windows.CloseServiceHandle(h)
	return true
}

// Launcher role in a separate process of the same login. Only the account
// split and the fixed production image are synthetic.
func TestEndpointLauncher(t *testing.T) {
	if len(os.Args) != 5 || os.Args[2] != "--" {
		return
	}
	me, session := syntheticSession(t)
	name, mode := os.Args[3], os.Args[4]
	parent := func() (uint32, error) { return uint32(os.Getppid()), nil }
	broker, err := pinRunning(parent, me, session)
	if err != nil {
		t.Fatal(err)
	}
	defer broker.Close()
	var conn io.ReadWriteCloser
	for range 200 {
		if conn, err = dialNamed(t.Context(), name, broker, me, session); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	path, _ := os.Executable()
	ask := WorkerMode
	if mode == "panel-in-job" {
		// What a command started by a Mac would look like to the service.
		job, err := windows.CreateJobObject(nil, nil)
		if err != nil || windows.AssignProcessToJobObject(job, windows.CurrentProcess()) != nil {
			t.Fatal("job", err)
		}
		ask = PanelMode
	}
	if mode == "other-image" {
		// The launcher runs the installed image, but its child doesn't.
		b, err := os.ReadFile(path)
		if err == nil {
			path = filepath.Join(t.TempDir(), "other.exe")
			err = os.WriteFile(path, b, 0o700)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	w, err := request(conn, ask, func(digest [sha256.Size]byte, bootstrap string, admit func(windows.Handle) error) (*Worker, error) {
		if digest != [32]byte{7} {
			t.Error("digest changed")
		}
		return startWorker(t.Context(), path, []string{"-test.run=^TestEndpointWorker$", "--", bootstrap}, broker, func(_ PinnedPeer, h windows.Handle) bool {
			switch mode {
			case "abandon":
				return false
			case "other":
				// Name the launcher instead of the new child.
				return admit(windows.CurrentProcess()) == nil
			case "reused-id":
				// Right ID, wrong creation time.
				id, _ := windows.GetProcessId(h)
				if writeAll(conn, binary.BigEndian.AppendUint64(binary.BigEndian.AppendUint32(nil, id), creation(h)+1)) != nil {
					return false
				}
				var b [1]byte
				_, err := io.ReadFull(conn, b[:])
				return err == nil
			case "service":
				ok := false
				broker.WithHandle(func(b uintptr) { ok = admit(windows.Handle(b)) == nil })
				return ok
			}
			return admit(h) == nil
		})
	})
	if (err == nil) != (mode == "good" || mode == "other") {
		t.Fatal("launch result", mode, err)
	}
	if err == nil {
		defer w.Close()
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		if err := w.Wait(ctx); (err == nil) != (mode == "good") {
			t.Fatal("worker", mode, err)
		}
	}
}

func TestEndpointWorker(t *testing.T) {
	if len(os.Args) != 5 || os.Args[2] != "--" {
		return
	}
	me, session := syntheticSession(t)
	broker, err := inheritedBroker(os.Args[4], me, session)
	if err != nil {
		t.Fatal(err)
	}
	defer broker.Close()
	c, err := dial(t.Context(), os.Args[3], broker, me, session)
	if err != nil {
		os.Exit(3)
	}
	defer c.Close()
	var b [1]byte
	if writeAll(c, []byte("up")) != nil {
		os.Exit(3)
	}
	if _, err := io.ReadFull(c, b[:]); err != nil {
		os.Exit(3) // expected when another process was named
	}
}

func TestEndpointHandoff(t *testing.T) {
	me, session := syntheticSession(t)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"good", "other", "abandon", "service", "reused-id", "wrong-image", "other-image", "panel-in-job"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			image := func() (string, func(), error) {
				if mode == "wrong-image" {
					return self + "x", func() {}, nil
				}
				return self, func() {}, nil
			}
			e, err := newEndpoint(pipePrefix+"test-"+rand.Text(), me, me, [32]byte{7}, session, image)
			if err != nil {
				t.Fatal(err)
			}
			type outcome struct {
				l   *Launched
				err error
			}
			done := make(chan outcome, 1)
			go func() { l, err := e.Next(ctx); done <- outcome{l, err} }()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestEndpointLauncher$", "--", e.name, mode)
			cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			r := <-done
			switch mode {
			case "good":
				if r.err != nil || r.l.Mode != WorkerMode || r.l.Session != session {
					t.Fatal("launch", r.err)
				}
				defer r.l.Close()
				c, err := r.l.Pipe.Accept(ctx, r.l.Peer, r.l.Session)
				if err != nil {
					t.Fatal(err)
				}
				defer c.Close()
				var b [2]byte
				if _, err := io.ReadFull(c, b[:]); err != nil || string(b[:]) != "up" {
					t.Fatal(err)
				}
				if err := writeAll(c, b[:1]); err != nil {
					t.Fatal(err)
				}
			case "other":
				// The named process is a real peer, but the private channel is
				// opened by a different one and must be refused.
				if r.err != nil {
					t.Fatal(r.err)
				}
				defer r.l.Close()
				if c, err := r.l.Pipe.Accept(ctx, r.l.Peer, r.l.Session); err == nil {
					c.Close()
					t.Fatal("accepted a process that was not verified")
				}
			default:
				if r.err == nil {
					r.l.Close()
					t.Fatal("unverified helper admitted")
				}
			}
			if err := cmd.Wait(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// The launcher dies while its child is still suspended.
func TestAbandonedChildEnds(t *testing.T) {
	me, session := syntheticSession(t)
	if len(os.Args) == 4 && os.Args[2] == "--" {
		self, err := pinProcess(windows.CurrentProcess())
		if err != nil {
			t.Fatal(err)
		}
		path, _ := os.Executable()
		startWorker(t.Context(), path, []string{"-test.run=^$"}, self, func(_ PinnedPeer, h windows.Handle) bool {
			id, _ := windows.GetProcessId(h)
			binary.Write(os.Stdout, binary.BigEndian, id)
			io.ReadFull(os.Stdin, make([]byte, 1))
			windows.TerminateProcess(windows.CurrentProcess(), 9)
			return false
		})
		return
	}
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestAbandonedChildEnds$", "--", "launcher")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var id uint32
	if err := binary.Read(out, binary.BigEndian, &id); err != nil {
		t.Fatal(err)
	}
	child, err := pinID(func() (uint32, error) { return id, nil }, func(p Peer, id uint32) bool { return matchesProcess(p, id, session, me) })
	if err != nil {
		t.Fatal(err)
	}
	defer child.Close()
	in.Write([]byte{1})
	cmd.Wait()
	for until := time.Now().Add(3 * time.Second); LivePeer(child); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(until) {
			t.Fatal("suspended child outlived its launcher")
		}
	}
}

// The right process, but an object that another identity owns.
func TestPipeOwner(t *testing.T) {
	me, session := syntheticSession(t)
	p, err := listen(me, me, session)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	system, err := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	if err != nil {
		t.Fatal(err)
	}
	if !ownedBy(p.handle, me) || ownedBy(p.handle, system) || ownedBy(0, me) {
		t.Fatal("pipe owner")
	}
}
