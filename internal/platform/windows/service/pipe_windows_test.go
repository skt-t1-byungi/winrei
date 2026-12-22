package service

import (
	"context"
	"io"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func syntheticSession(t *testing.T) (*windows.SID, uint32) {
	t.Helper()
	token := windows.GetCurrentProcessToken()
	me, err := token.GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	var session uint32
	if err := windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &session); err != nil {
		t.Fatal(err)
	}
	if token.IsElevated() || session == 0 {
		t.Skip("run under a standard interactive token")
	}
	return me.User.Sid, session
}

// The synthetic bootstrap inherits only a limited handle to the parent.
// No service or external process is selected by PID.
func TestPipeChild(t *testing.T) {
	if len(os.Args) != 6 || os.Args[2] != "--" {
		return
	}
	owner, session := syntheticSession(t)
	raw, err := strconv.ParseUint(os.Args[3], 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	parent, err := PinPeer(windows.Handle(raw))
	windows.CloseHandle(windows.Handle(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	mode := os.Args[5]
	if mode == "exit" {
		return
	}
	if mode == "other-server" {
		parent, err = pinProcess(windows.CurrentProcess())
		if err != nil {
			t.Fatal(err)
		}
		defer parent.Close()
	}
	c, err := dial(t.Context(), os.Args[4], parent, owner, session)
	if mode == "other-server" {
		if err == nil {
			c.Close()
			t.Fatal("accepted wrong server")
		}
		return
	}
	if err != nil {
		t.Fatal("client", err)
	}
	defer c.Close()
	if mode == "other-helper" {
		return
	}
	// Like the panel: a read is already waiting when the request is written.
	var b [2]byte
	read := make(chan error, 1)
	go func() { _, err := io.ReadFull(c, b[:]); read <- err }()
	time.Sleep(50 * time.Millisecond)
	if _, err := io.WriteString(c, "ready"); err != nil {
		t.Fatal(err)
	}
	if err := <-read; err != nil || string(b[:]) != "ok" {
		t.Fatal("service message", err)
	}
}

func TestHelperPipe(t *testing.T) {
	owner, session := syntheticSession(t)
	self, err := pinProcess(windows.CurrentProcess())
	if err != nil {
		t.Fatal(err)
	}
	defer self.Close()
	for _, mode := range []string{"exchange", "other-server", "other-helper", "exit"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			listener, err := listen(owner, owner, session)
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			var inherited windows.Handle
			here := windows.CurrentProcess()
			if err := windows.DuplicateHandle(here, here, here, &inherited, peerRights, true, 0); err != nil {
				t.Fatal(err)
			}
			defer windows.CloseHandle(inherited)
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestPipeChild$", "--", strconv.FormatUint(uint64(inherited), 10), listener.Name(), mode)
			cmd.SysProcAttr = &syscall.SysProcAttr{AdditionalInheritedHandles: []syscall.Handle{syscall.Handle(inherited)}}
			cmd.Stderr = os.Stderr
			cmd.Stdout = os.Stdout
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if cmd.ProcessState == nil {
					cancel()
					cmd.Wait()
				}
			}()
			var expected Peer = cmd.Process
			if mode == "other-helper" {
				expected = self
			}
			server, err := listener.Accept(ctx, expected, session)
			if mode == "other-helper" || mode == "exit" {
				if ctx.Err() != nil {
					t.Fatal("waited beyond peer lifetime")
				}
				if err == nil {
					server.Close()
					t.Fatal("accepted wrong or dead helper")
				}
			} else if mode == "exchange" {
				if err != nil {
					t.Fatal("server", err)
				}
				defer server.Close()
				var b [5]byte
				if _, err := io.ReadFull(server, b[:]); err != nil || string(b[:]) != "ready" {
					t.Fatal("helper message", err)
				}
				if _, err := io.WriteString(server, "ok"); err != nil {
					t.Fatal(err)
				}
			} else if err == nil {
				server.Close()
			}
			if _, err := listener.Accept(ctx, expected, session); err == nil {
				t.Fatal("reused endpoint")
			}
			if err := cmd.Wait(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestHelperPipeRefusal(t *testing.T) {
	owner, session := syntheticSession(t)
	self, err := pinProcess(windows.CurrentProcess())
	if err != nil {
		t.Fatal(err)
	}
	defer self.Close()
	other, err := windows.CreateWellKnownSid(windows.WinNullSid)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := listen(other, owner, session); err == nil {
		t.Fatal("wrong service owner")
	}
	listener, err := listen(owner, owner, session)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	if _, err := dial(t.Context(), listener.Name(), self, other, session); err == nil {
		t.Fatal("wrong user")
	}
	if _, err := dial(t.Context(), listener.Name(), self, owner, session+1); err == nil {
		t.Fatal("wrong session")
	}
	if _, err := dial(t.Context(), listener.Name()+"/other", self, owner, session); err == nil {
		t.Fatal("invalid name")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := listener.Accept(ctx, self, session); err == nil || ctx.Err() == nil {
		t.Fatal("waiting accept ignored cancellation")
	}
}

func TestHelperPipeCancellation(t *testing.T) {
	owner, session := syntheticSession(t)
	self, err := pinProcess(windows.CurrentProcess())
	if err != nil {
		t.Fatal(err)
	}
	defer self.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	listener, err := listen(owner, owner, session)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	client, err := dial(ctx, listener.Name(), self, owner, session)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	server, err := listener.Accept(ctx, self, session)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	result := make(chan error, 1)
	go func() { _, err := server.Read(make([]byte, 1)); result <- err }()
	cancel()
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("unconfirmed read")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("read not interrupted")
	}
}

// Close must end a read and a full write that are both waiting.
func TestHelperPipeClose(t *testing.T) {
	owner, session := syntheticSession(t)
	self, err := pinProcess(windows.CurrentProcess())
	if err != nil {
		t.Fatal(err)
	}
	defer self.Close()
	listener, err := listen(owner, owner, session)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	accepted := make(chan io.ReadWriteCloser, 1)
	go func() { c, _ := listener.Accept(ctx, self, session); accepted <- c }()
	client, err := dial(ctx, listener.Name(), self, owner, session)
	if err != nil {
		t.Fatal(err)
	}
	server := <-accepted
	if server == nil {
		t.Fatal("not accepted")
	}
	defer server.Close()
	ended := make(chan error, 2)
	go func() { _, err := client.Read(make([]byte, 1)); ended <- err }()
	go func() { _, err := client.Write(make([]byte, 1<<20)); ended <- err }() // nobody reads it
	time.Sleep(50 * time.Millisecond)
	closed := make(chan struct{})
	go func() { client.Close(); close(closed) }()
	for range 2 {
		select {
		case err := <-ended:
			if err == nil {
				t.Fatal("no error after close")
			}
		case <-ctx.Done():
			t.Fatal("still waiting after close")
		}
	}
	select {
	case <-closed:
	case <-ctx.Done():
		t.Fatal("close waits")
	}
	if _, err := io.Copy(io.Discard, server); err != nil && ctx.Err() != nil {
		t.Fatal("the other end does not notice", err)
	}
}
