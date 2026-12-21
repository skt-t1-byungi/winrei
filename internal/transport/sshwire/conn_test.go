package sshwire

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"golang.org/x/crypto/ssh"
)

func signer(t testing.TB) ssh.Signer {
	t.Helper()
	_, k, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s, err := ssh.NewSignerFromKey(k)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// The loopback peer has no shell, filesystem operations or persistent keys.
func loopback(t testing.TB, none bool, serve func(string, ssh.Channel)) Config {
	t.Helper()
	host, mac := signer(t), signer(t)
	srv := &ssh.ServerConfig{NoClientAuth: none, PublicKeyCallback: func(meta ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
		if meta.User() != "user" || !bytes.Equal(mac.PublicKey().Marshal(), key.Marshal()) {
			return nil, ErrDenied
		}
		return &ssh.Permissions{}, nil
	}}
	srv.AddHostKey(host)
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		raw, err := ln.Accept()
		if err != nil {
			return
		}
		defer raw.Close()
		conn, in, requests, err := ssh.NewServerConn(raw, srv)
		if err != nil {
			return
		}
		defer conn.Close()
		go ssh.DiscardRequests(requests)
		for incoming := range in {
			ch, reqs, err := incoming.Accept()
			if err != nil {
				return
			}
			req, ok := <-reqs
			if !ok {
				return // the connection was cut
			}
			var s struct{ Name string }
			if req.Type != "subsystem" || ssh.Unmarshal(req.Payload, &s) != nil {
				t.Error("unexpected subsystem")
				return
			}
			if serve == nil {
				t.Error("unexpected authentication")
				return
			}
			if err := req.Reply(true, nil); err != nil {
				return
			}
			go ssh.DiscardRequests(reqs)
			go serve(s.Name, ch)
		}
	}()
	t.Cleanup(func() {
		ln.Close()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("SSH connection leaked")
		}
	})
	return Config{Address: ln.Addr().String(), User: "user", HostKey: host.PublicKey().Marshal(), Signer: mac, DeviceID: "pc"}
}

func TestAuthentication(t *testing.T) {
	for _, name := range []string{"wrong pin", "wrong credential", "none", "same key"} {
		t.Run(name, func(t *testing.T) {
			cfg := loopback(t, name == "none", nil)
			key := &credential{Signer: cfg.Signer}
			cfg.Signer = key
			want := ErrDenied
			switch name {
			case "wrong pin":
				cfg.HostKey = signer(t).PublicKey().Marshal()
				want = ErrIdentity
			case "wrong credential":
				cfg.Signer = signer(t)
				want = ErrRefused
			case "same key":
				cfg.HostKey = cfg.Signer.PublicKey().Marshal()
			}
			c, err := Dial(t.Context(), cfg, nil)
			if c != nil {
				c.Close()
			}
			if !errors.Is(err, want) || errors.Is(err, ErrRefused) != (want == ErrRefused) || key.signed {
				t.Fatalf("signed=%t error=%v", key.signed, err)
			}
		})
	}
}

func control(ch ssh.Channel, reply func(*v1.Frame)) {
	for seq := uint32(1); ; seq++ {
		q, err := v1.Read(ch)
		if err != nil || q.Seq != seq || q.Reply {
			return
		}
		q.Reply = true
		if q.Op != "hello" {
			reply(&q)
		}
		b, err := v1.Encode(q)
		if err != nil {
			ch.Close()
			return
		}
		if _, err = ch.Write(b); err != nil {
			return
		}
	}
}

func TestControl(t *testing.T) {
	for _, mode := range []string{"fault", "bad reply", "cancel", "invalid result"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			cfg := loopback(t, false, func(_ string, ch ssh.Channel) {
				control(ch, func(f *v1.Frame) {
					switch mode {
					case "fault":
						f.Fault = "paused"
					case "bad reply":
						f.Seq++
						f.Body = &v1.Status{Access: "allowed", Desktop: "ready", RDP: "disabled"}
					case "cancel":
						cancel()
					case "invalid result":
						req := f.Body.(*v1.Lookup)
						f.Body = &contract.Result{State: contract.Exited, Key: req.Key, VerifiedInputID: req.InputID}
					}
				})
			})
			c, err := Dial(ctx, cfg, []string{"foreground"})
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			var status v1.Status
			want := v1.ErrFrame
			if mode == "invalid result" {
				q := &v1.Lookup{Key: contract.Key{DeviceID: "pc", WorkspaceID: "ws", RequestID: "id"}, InputID: workspace.InputID(nil)}
				err = c.Call(ctx, "lookup", q, &contract.Result{})
			} else {
				if mode == "fault" {
					want = Fault("paused")
				}
				if mode == "cancel" {
					want = context.Canceled
				}
				err = c.Call(ctx, "status", &v1.Empty{}, &status)
			}
			if !errors.Is(err, want) || status.Access != "" {
				t.Fatalf("status=%v err=%v", status, err)
			}
		})
	}
}

func TestBusyWorkspace(t *testing.T) {
	for _, tc := range []struct {
		op         string
		busy, sent int // refusals given, requests expected
		want       error
	}{
		{"acquire", 3, 4, nil},
		{"acquire", 1000, 0, Fault("busy")},
		{"start", 1000, 1, Fault("busy")}, // never repeat a command
	} {
		t.Run(fmt.Sprint(tc.op, tc.busy), func(t *testing.T) {
			t.Parallel()
			var sent atomic.Int32
			c, err := Dial(t.Context(), loopback(t, false, func(_ string, ch ssh.Channel) {
				control(ch, func(f *v1.Frame) {
					if int(sent.Add(1)) <= tc.busy {
						f.Fault, f.Body = "busy", &v1.Empty{}
						return
					}
					f.Body = &v1.Lease{LeaseID: token}
				})
			}), []string{"workspace", "foreground"})
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			var lease v1.Lease
			var q, r any = &v1.Acquire{DeviceID: "pc", WorkspaceID: "ws"}, &lease
			if tc.op == "start" {
				q, r = &v1.Start{LeaseID: token, Mode: "foreground", Request: contract.Request{Key: contract.Key{DeviceID: "pc", WorkspaceID: "ws", RequestID: "id"},
					InputID: workspace.InputID(nil), Dir: ".", Program: "cmd.exe"}}, &contract.Result{}
			}
			began := time.Now()
			err = c.Call(t.Context(), tc.op, q, r)
			if err != tc.want || (tc.want == nil) != (lease.LeaseID == token) || tc.sent != 0 && int(sent.Load()) != tc.sent {
				t.Fatalf("sent=%d lease=%v err=%v", sent.Load(), lease, err)
			}
			if time.Since(began) > 4*time.Second {
				t.Fatal("unbounded wait")
			}
		})
	}
}

const token = "AAAAAAAAAAAAAAAAAAAAAA"

// The fixed transcript independently checks the SFTP flags, handle,
// offsets, explicit CLOSE and the final read at EOF, even for empty files.
type step struct{ request, reply []byte }

func packet(kind byte, id uint32, body any) []byte {
	b := []byte{0, 0, 0, 0, kind}
	b = big.AppendUint32(b, id)
	if body != nil {
		b = append(b, ssh.Marshal(body)...)
	}
	big.PutUint32(b, uint32(len(b)-4))
	return b
}
func transcript(payload []byte, denyClose bool) []step {
	h := []byte("handle")
	type value struct{ Bytes []byte }
	type result struct {
		Code          uint32
		Message, Lang string
	}
	var steps []step
	var id uint32
	pair := func(kind byte, q any, response byte, r any) {
		id++
		steps = append(steps, step{packet(kind, id, q), packet(response, id, r)})
	}
	for _, flags := range []uint32{2, 1} {
		pair(3, struct {
			Path         string
			Flags, Attrs uint32
		}{"/objects/" + token, flags, 0}, 102, value{h})
		for off := 0; off < len(payload); off += chunk {
			buf := payload[off:min(len(payload), off+chunk)]
			if flags == 2 {
				pair(6, struct {
					Handle []byte
					Offset uint64
					Data   []byte
				}{h, uint64(off), buf}, 101, result{})
			} else {
				pair(5, struct {
					Handle []byte
					Offset uint64
					Want   uint32
				}{h, uint64(off), chunk}, 103, value{buf})
			}
		}
		if flags == 1 {
			pair(5, struct {
				Handle []byte
				Offset uint64
				Want   uint32
			}{h, uint64(len(payload)), chunk}, 101, result{Code: 1})
		}
		closeCode := uint32(0)
		if denyClose && flags == 1 {
			closeCode = 4
		}
		pair(4, value{h}, 101, result{Code: closeCode})
	}
	return steps
}

func objectsPeer(t testing.TB, steps []step) *Conn {
	t.Helper()
	cfg := loopback(t, false, func(name string, ch ssh.Channel) {
		defer ch.Close()
		if name == "winrei-v1" {
			control(ch, func(f *v1.Frame) {
				file := f.Body.(*v1.Transfer).File
				f.Body = &v1.Slot{Token: token, Size: file.Size, SHA256: file.SHA256}
			})
			return
		}
		if name != "sftp" {
			return
		}
		buf := make([]byte, chunk+100)
		exchange := func(s step) bool {
			b := buf[:len(s.request)]
			if _, err := io.ReadFull(ch, b); err != nil {
				return false
			}
			if !bytes.Equal(b[:5], s.request[:5]) || !bytes.Equal(b[9:], s.request[9:]) {
				return false
			}
			copy(s.reply[5:9], b[5:9])
			_, err := ch.Write(s.reply)
			return err == nil
		}
		init := step{packet(1, 3, nil), packet(2, 3, nil)}
		if !exchange(init) {
			return
		}
		for {
			for _, s := range steps {
				if !exchange(s) {
					return
				}
			}
		}
	})
	c, err := Dial(t.Context(), cfg, []string{"workspace"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func roundTrip(ctx context.Context, c *Conn, payload []byte, dst io.Writer) error {
	q := v1.Transfer{LeaseID: "lease", SnapshotID: token, File: workspace.File{Path: "src/가.txt", Size: int64(len(payload)), SHA256: fmt.Sprintf("%x", sha256.Sum256(payload))}}
	var slot v1.Slot
	if err := c.Call(ctx, "stage", &q, &slot); err != nil {
		return err
	}
	if err := c.Upload(ctx, slot, bytes.NewReader(payload)); err != nil {
		return err
	}
	if err := c.Call(ctx, "read", &q, &slot); err != nil {
		return err
	}
	return c.Download(ctx, slot, dst)
}

func TestObjectRoundTrip(t *testing.T) {
	for _, mode := range []string{"empty", "multi", "bad digest", "failed close", "missing EOF"} {
		t.Run(mode, func(t *testing.T) {
			payload := bytes.Repeat([]byte("x"), 2*chunk+17)
			if mode == "empty" {
				payload = nil
			}
			steps := transcript(payload, mode == "failed close")
			switch mode {
			case "bad digest":
				steps[len(steps)-3].reply[13] = 'z'
			case "missing EOF":
				steps[len(steps)-2].reply[12] = 0
			}
			c := objectsPeer(t, steps)
			var dst bytes.Buffer
			err := roundTrip(t.Context(), c, payload, &dst)
			if mode == "empty" || mode == "multi" {
				if err != nil || !bytes.Equal(dst.Bytes(), payload) {
					t.Fatalf("got %d bytes, err=%v", dst.Len(), err)
				}
			} else if !errors.Is(err, v1.ErrFrame) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func BenchmarkLoopback(b *testing.B) {
	payload := bytes.Repeat([]byte("x"), 1<<20)
	c := objectsPeer(b, transcript(payload, false))
	b.SetBytes(int64(len(payload)) * 2)
	b.ReportAllocs()
	for b.Loop() {
		if err := roundTrip(b.Context(), c, payload, io.Discard); err != nil {
			b.Fatal(err)
		}
	}
}

func TestSlotBinding(t *testing.T) {
	for _, mode := range []string{"wrong token", "wrong direction", "truncated", "excess", "wrong hash", "superseded"} {
		t.Run(mode, func(t *testing.T) {
			payload := []byte("abc")
			c := objectsPeer(t, transcript(payload, false))
			q := &v1.Transfer{LeaseID: "l", SnapshotID: token, File: workspace.File{Path: "a", Size: 3, SHA256: fmt.Sprintf("%x", sha256.Sum256(payload))}}
			ctx := t.Context()
			var slot v1.Slot
			if err := c.Call(ctx, "stage", q, &slot); err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "wrong token":
				slot.Token = "BBBBBBBBBBBBBBBBBBBBBA"
			case "truncated":
				payload = payload[:2]
			case "excess":
				payload = append(payload, 'x')
			case "wrong hash":
				payload = []byte("xyz")
			}
			var err error
			switch mode {
			case "wrong direction":
				err = c.Download(ctx, slot, io.Discard)
			case "superseded":
				err = c.Call(ctx, "status", &v1.Empty{}, &v1.Status{})
			default:
				err = c.Upload(ctx, slot, bytes.NewReader(payload))
			}
			if err == nil {
				t.Fatal("accepted mismatched transfer")
			}
		})
	}
}

func TestBoundedObjectResponse(t *testing.T) {
	for _, mode := range []string{"oversize", "wrong id", "unexpected kind", "zero-length data", "trailing bytes"} {
		t.Run(mode, func(t *testing.T) {
			reply := packet(103, 7, struct{ Value []byte }{[]byte("x")})
			switch mode {
			case "oversize":
				big.PutUint32(reply, ^uint32(0))
			case "wrong id":
				reply[8]++
			case "unexpected kind":
				reply[4] = 102
			case "zero-length data":
				big.PutUint32(reply, 9)
				big.PutUint32(reply[9:], 0)
			case "trailing bytes":
				big.PutUint32(reply[9:], 0)
			}
			s := sftp{rw: bytes.NewBuffer(reply), id: 7, packetBuf: make([]byte, packetSize)}
			if _, err := s.exchange([]byte{0, 0, 0, 0}, data); !errors.Is(err, v1.ErrFrame) {
				t.Fatal(err)
			}
		})
	}
}

func TestUnresponsiveRoute(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	cfg := Config{Address: ln.Addr().String(), User: "sample", HostKey: signer(t).PublicKey().Marshal(), Signer: signer(t), DeviceID: "pc"}
	// The TCP backlog accepts but no SSH server answers.
	if _, err = dial(t.Context(), cfg, nil, 80*time.Millisecond); !errors.Is(err, ErrConnection) {
		t.Fatalf("internal timeout must permit route discovery: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 80*time.Millisecond)
	defer cancel()
	if _, err = Dial(ctx, cfg, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("caller timeout must stop discovery: %v", err)
	}
}
