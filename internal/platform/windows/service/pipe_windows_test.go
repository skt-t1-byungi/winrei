package service

import (
	"context"
	"io"
	"os"
	"os/exec"
	"strconv"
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

// Only this synthetic child uses the parent test's PID as a fixture.
// Actual calls require an independently trusted handle to the service.
func TestPipeChild(t *testing.T) {
	if len(os.Args) != 6 || os.Args[2] != "--" {
		return
	}
	owner, session := syntheticSession(t)
	pid, err := strconv.Atoi(os.Args[3])
	if err != nil {
		t.Fatal(err)
	}
	mode := os.Args[5]
	if mode == "exit" {
		return
	}
	if mode == "other-server" {
		pid = os.Getpid()
	}
	parent, err := os.FindProcess(pid)
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Release()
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
	if _, err := io.WriteString(c, "ready"); err != nil {
		t.Fatal(err)
	}
	var b [2]byte
	if _, err := io.ReadFull(c, b[:]); err != nil || string(b[:]) != "ok" {
		t.Fatal("service message", err)
	}
}

func TestHelperPipe(t *testing.T) {
	owner, session := syntheticSession(t)
	self, err := os.FindProcess(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	defer self.Release()
	for _, mode := range []string{"exchange", "other-server", "other-helper", "exit"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			listener, err := listen(owner, owner, session)
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestPipeChild$", "--", strconv.Itoa(os.Getpid()), listener.Name(), mode)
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
			expected := cmd.Process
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
	self, err := os.FindProcess(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	defer self.Release()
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
	self, err := os.FindProcess(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	defer self.Release()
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
