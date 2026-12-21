package enroll

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"os"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"golang.org/x/crypto/ssh"
)

// Synthetic public keys from RFC 8032 test cases. No enrollment credentials.
func fixture(t *testing.T) (Mac, PC) {
	t.Helper()
	blob := func(public string) []byte {
		b, err := hex.DecodeString(public)
		if err != nil {
			t.Fatal(err)
		}
		p, err := ssh.NewPublicKey(ed25519.PublicKey(b))
		if err != nil {
			t.Fatal(err)
		}
		return p.Marshal()
	}
	return Mac{"M1", "Mac DEMO", blob("d75a980182b10ab7d54bfed3c964073a0ee172f3daa62325af021a68f707511a")},
		PC{"P1", "test-pc", "x64", "ABCDEFGHIJKLMNOPQRSTUVWXYZ", blob("3d4017c3e843895a92b70aa74d1b7ebc9c982ccf2ec4968cc0cd55f12af4660c")}
}

func TestBootstrapBytes(t *testing.T) {
	m, p := fixture(t)
	golden, err := os.ReadFile("testdata/identity.hex")
	if err != nil {
		t.Fatal(err)
	}
	records := []any{offer{bind("B"), p, []byte("abcdefghijklmnop")}, request{bind("A"), m}, completion{true}}
	rows := strings.Fields(string(golden))
	if len(rows) != len(records) {
		t.Fatal("fixture count")
	}
	for i, r := range records {
		b, err := encode(r)
		if err != nil || hex.EncodeToString(b) != rows[i] {
			t.Fatal("unexpected identity", i)
		}
	}
}

// Independently calculated using Python hashlib.scrypt on the synthetic
// digits and salt. This is the provider input, not a real pairing secret.
func TestPasswordProfile(t *testing.T) {
	salt := []byte("abcdefghijklmnop")
	b, err := password("012345", salt)
	defer clear(b)
	if err != nil || hex.EncodeToString(b) != "a1eba387c1df990d205c39bd80bad288acdbafccb7894770fe447372db31537a" {
		t.Fatal("unexpected provider input")
	}
	for _, code := range []string{"12345", "abcdef", "０００００１", " 12345", "123456\n"} {
		if _, err := password(code, salt); err == nil {
			t.Fatal("invalid code accepted")
		}
	}
	if _, err := password("012345", salt[:15]); err == nil {
		t.Fatal("invalid salt accepted")
	}
}

func TestPeer(t *testing.T) {
	for _, tc := range []struct {
		name, clientCode string
		ok               bool
	}{
		{"success", "012345", true}, {"wrong", "012346", false}, {"invalid", "12345", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, p := fixture(t)
			ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
			defer cancel()
			a, b := net.Pipe()
			defer a.Close()
			defer b.Close()
			type result struct {
				mac Mac
				err error
			}
			done := make(chan result, 1)
			go func() { other, err := Host(ctx, b, "012345", p, allow); done <- result{other, err} }()
			peer, err := Client(ctx, a, tc.clientCode, m)
			host := <-done
			if !tc.ok {
				if err != ErrExchange || host.err != ErrExchange || !reflect.DeepEqual(peer, PC{}) || !reflect.DeepEqual(host.mac, Mac{}) {
					t.Fatal("returned peer on failure", err, host.err)
				}
				return
			}
			if err != nil || host.err != nil || !reflect.DeepEqual(peer, p) || !reflect.DeepEqual(host.mac, m) {
				t.Fatal("exchange failed", err, host.err)
			}
			// Consent protocol remains caller-owned after success.
			b.SetDeadline(time.Now().Add(time.Second))
			go b.Write([]byte("x"))
			var tail [1]byte
			if _, err = io.ReadFull(a, tail[:]); err != nil || tail[0] != 'x' {
				t.Fatal("connection not usable", err)
			}
		})
	}
}

func allow() error { return nil }

// Idle or malformed peers must not cost the user an attempt. A charged one
// must be charged before the peer learns anything derived from the code.
func TestBegin(t *testing.T) {
	m, p := fixture(t)
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pa := k.PublicKey().Bytes()
	other := request{bind("A"), m}
	other.Binding.Purpose = "other"
	personal := request{bind("A"), m}
	personal.Mac.Name = "My Mac"
	for _, tc := range []struct {
		name   string
		send   []any
		refuse bool
		begun  int
	}{
		{"silent", nil, false, 0},
		{"no point", []any{request{bind("A"), m}}, false, 0},
		{"bad point", []any{request{bind("A"), m}, pointA{make([]byte, 65)}}, false, 0},
		{"wrong purpose", []any{other, pointA{pa}}, false, 0},
		{"personal name", []any{personal, pointA{pa}}, false, 0},
		{"refused", []any{request{bind("A"), m}, pointA{pa}}, true, 1},
		{"charged", []any{request{bind("A"), m}, pointA{pa}}, false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, b := net.Pipe()
			defer a.Close()
			begun := 0
			done := make(chan error, 1)
			go func() {
				_, err := Host(t.Context(), b, "012345", p, func() error {
					begun++
					if tc.refuse {
						return errors.New("no attempts left")
					}
					return nil
				})
				done <- err
			}()
			if err := read(a, &offer{}); err != nil {
				t.Fatal(err)
			}
			for _, r := range tc.send {
				write(a, r)
			}
			if len(tc.send) < 2 {
				a.Close()
			}
			var pb pointB
			if err := read(a, &pb); (err == nil) != (tc.name == "charged") {
				t.Fatal("reply", err)
			}
			a.Close()
			if err := <-done; err != ErrExchange || begun != tc.begun {
				t.Fatal(begun, err)
			}
		})
	}
}

// A peer that goes silent must free the Host well before the code expires.
func TestSilentPeer(t *testing.T) {
	const limit = 10 * time.Second // wire v1
	for _, charged := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			m, p := fixture(t)
			a, b := net.Pipe()
			defer a.Close()
			begun := false
			done := make(chan error, 1)
			start := time.Now()
			go func() {
				_, err := Host(t.Context(), b, "012345", p, func() error {
					begun = true
					time.Sleep(limit) // waiting for another attempt is not the peer's silence
					return nil
				})
				done <- err
			}()
			if err := read(a, &offer{}); err != nil {
				t.Fatal(err)
			}
			until := limit
			if charged {
				k, err := ecdh.P256().GenerateKey(rand.Reader)
				if err != nil || write(a, request{bind("A"), m}) != nil || write(a, pointA{k.PublicKey().Bytes()}) != nil || read(a, &pointB{}) != nil {
					t.Fatal("no reply", err)
				}
				until = 2 * limit
			}
			if err := <-done; err != ErrExchange || begun != charged || time.Since(start) != until {
				t.Fatal(err, begun, time.Since(start))
			}
		})
	}
}

func TestCancellation(t *testing.T) {
	for _, host := range []bool{true, false} {
		m, p := fixture(t)
		a, b := net.Pipe()
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() {
			if host {
				_, err := Host(ctx, a, "012345", p, allow)
				done <- err
			} else {
				_, err := Client(ctx, a, "012345", m)
				done <- err
			}
		}()
		if host {
			var o offer
			if read(b, &o) != nil {
				t.Fatal("missing offer")
			}
		}
		cancel()
		select {
		case e := <-done:
			if !errors.Is(e, context.Canceled) {
				t.Fatal(e)
			}
		case <-time.After(time.Second):
			t.Fatal("cancel did not interrupt I/O")
		}
		b.Close()
	}
}

func TestCanonical(t *testing.T) {
	m, p := fixture(t)
	req := request{bind("A"), m}
	valid, err := encode(req)
	if err != nil {
		t.Fatal(err)
	}
	var dst request
	if read(bytes.NewReader(valid), &dst) != nil || !reflect.DeepEqual(req, dst) {
		t.Fatal("roundtrip")
	}
	raw := string(valid[4:])
	for _, s := range []string{"", strings.Repeat(" ", maxFrame+1), " " + raw, raw + "\n", raw + raw, "{}", raw[:len(raw)-1], strings.Replace(raw, "{", `{"Extra":1,`, 1), strings.Replace(raw, "{", `{"Mac":null,`, 1)} {
		b := append(binary.BigEndian.AppendUint32(nil, uint32(len(s))), s...)
		if read(bytes.NewReader(b), &request{}) == nil {
			t.Fatal("accepted noncanonical frame")
		}
	}
	for _, s := range []string{"", "\x00", "  ", "a\u202e", "\u0301", strings.Repeat("A", 257), " x", "y ", "\u3164", "\u115f\uffa0", "\u2800"} {
		if display(s) {
			t.Fatal("invalid label")
		}
	}
	for _, name := range []string{"", "Mac", "Mac 7F31", "Mac ABCD ", "Mac ABCD approved", "Mac ABCD\n", "Маc ABCD", "개발 Mac"} {
		if (Mac{m.MacID, name, m.ClientKey}).valid() {
			t.Fatal("misleading Mac name", name)
		}
	}
	for _, k := range [][]byte{nil, append(bytes.Clone(m.ClientKey), 0), m.ClientKey[1:]} {
		if key(k) {
			t.Fatal("bad key")
		}
	}
	p.HostKey = m.ClientKey
	if _, err := provider(t.Context(), "012345", req, offer{bind("B"), p, make([]byte, 16)}, true); err == nil {
		t.Fatal("same client and host key")
	}
}

func TestOpaqueAccount(t *testing.T) {
	_, pc := fixture(t)
	pc.User = rand.Text()
	if !pc.valid() {
		t.Fatal("Go 1.27 token rejected")
	}
	for _, user := range []string{"", "U1", strings.Repeat("A", 25), strings.Repeat("A", 27), strings.Repeat("a", 26), strings.Repeat("1", 26), strings.Repeat("8", 26)} {
		pc.User = user
		if pc.valid() {
			t.Fatal("accepted unsupported Windows selector")
		}
	}
}

func TestCompletion(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	a, b := net.Pipe()
	done := make(chan error, 1)
	go func() { done <- Complete(ctx, b) }()
	if err := Wait(ctx, a); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, err := a.Write(nil); err == nil {
		t.Fatal("client still open")
	}
	if _, err := b.Write(nil); err == nil {
		t.Fatal("host still open")
	}
}

func TestWaitFailure(t *testing.T) {
	for _, tc := range []struct {
		name  string
		bytes []byte
		want  error
	}{
		{"no signal", nil, ErrLostCompletion},
		{"truncated", []byte{0, 0, 0, 12, '{'}, ErrLostCompletion},
		{"empty", []byte{0, 0, 0, 0}, ErrExchange},
		{"not complete", []byte("\x00\x00\x00\x12" + `{"Complete":false}`), ErrExchange},
		{"malformed", []byte("\x00\x00\x00\x02{}"), ErrExchange},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			a, b := net.Pipe()
			go func() {
				defer b.Close()
				if len(tc.bytes) > 0 {
					b.Write(tc.bytes)
				}
			}()
			if err := Wait(ctx, a); err != tc.want {
				t.Fatal(err)
			}
		})
	}
}

func TestCompletionCancellation(t *testing.T) {
	for _, op := range []func(context.Context, net.Conn) error{Wait, Complete} {
		ctx, cancel := context.WithCancel(t.Context())
		a, b := net.Pipe()
		done := make(chan error, 1)
		go func() { done <- op(ctx, a) }()
		cancel()
		select {
		case e := <-done:
			if !errors.Is(e, context.Canceled) {
				t.Fatal(e)
			}
		case <-time.After(time.Second):
			t.Fatal("cancel did not interrupt I/O")
		}
		if _, err := b.Read(make([]byte, 1)); err != io.EOF {
			t.Fatal("expected peer close", err)
		}
		b.Close()
	}
}
