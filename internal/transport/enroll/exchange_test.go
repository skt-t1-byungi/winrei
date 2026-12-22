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
	"regexp"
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
	a, b := request{bind("A"), m}, offer{bind("B"), p, []byte("abcdefghijklmnop")}
	na, nb := make([]byte, 32), make([]byte, 32)
	for i := range na {
		na[i], nb[i] = byte(i), byte(32+i)
	}
	_, ids, err := provider(t.Context(), "012345", a, b, true)
	if err != nil {
		t.Fatal(err)
	}
	// The commitment and value were computed outside Go from the same rows.
	if v := checkValue(ids, na, nb); v != "ZQG-CWK" {
		t.Fatal("check value", v)
	}
	records := []any{b, a, completion{true}, commitB{commitment(ids, nb)}, nonceA{na}, nonceB{nb}}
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
				mac   Mac
				check string
				err   error
			}
			done := make(chan result, 1)
			go func() { other, check, err := Host(ctx, b, "012345", p, allow); done <- result{other, check, err} }()
			peer, check, err := Client(ctx, a, tc.clientCode, m)
			host := <-done
			if !tc.ok {
				if err != ErrExchange || host.err != ErrExchange || !reflect.DeepEqual(peer, PC{}) || !reflect.DeepEqual(host.mac, Mac{}) || check != "" || host.check != "" {
					t.Fatal("returned peer on failure", err, host.err)
				}
				return
			}
			if err != nil || host.err != nil || !reflect.DeepEqual(peer, p) || !reflect.DeepEqual(host.mac, m) || check != host.check || !checkFormat.MatchString(check) {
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

var checkFormat = regexp.MustCompile(`^[BCDFGHJKLMNPQRSTVWXZ]{3}-[BCDFGHJKLMNPQRSTVWXZ]{3}$`)

// middle is a peer that knows the code, up to the mutual confirmation.
type middle struct {
	t   *testing.T
	c   net.Conn
	ids []byte
}

func middleHost(t *testing.T, c net.Conn, pc PC) middle {
	b := offer{bind("B"), pc, make([]byte, 16)}
	var a request
	var pa pointA
	var ca confirmA
	if write(c, b) != nil || read(c, &a) != nil || read(c, &pa) != nil {
		t.Fatal("no request")
	}
	s, ids, err := provider(t.Context(), "012345", a, b, true)
	if err != nil {
		t.Fatal(err)
	}
	pb, err := s.Exchange(pa.PA)
	if err != nil || write(c, pointB{pb}) != nil || read(c, &ca) != nil {
		t.Fatal("no confirmation", err)
	}
	cb, err := s.Confirm(ca.CA)
	if err != nil || write(c, confirmB{cb}) != nil {
		t.Fatal("wrong code", err)
	}
	return middle{t, c, ids}
}

func middleMac(t *testing.T, c net.Conn, m Mac) middle {
	a := request{bind("A"), m}
	var b offer
	var pb pointB
	var cb confirmB
	if read(c, &b) != nil {
		t.Fatal("no offer")
	}
	s, ids, err := provider(t.Context(), "012345", a, b, false)
	if err != nil {
		t.Fatal(err)
	}
	pa, err := s.Start()
	if err != nil || write(c, a) != nil || write(c, pointA{pa}) != nil || read(c, &pb) != nil {
		t.Fatal("no point", err)
	}
	ca, err := s.Finish(pb.PB)
	if err != nil || write(c, confirmA{ca}) != nil || read(c, &cb) != nil || s.Verify(cb.CB) != nil {
		t.Fatal("wrong code", err)
	}
	return middle{t, c, ids}
}

// Somebody who knows the code and relays between both sides must commit to
// its own nonces before it can learn either value.
func TestMiddleKnowsCode(t *testing.T) {
	m, p := fixture(t)
	fakeMac, fakePC := m, p
	fakeMac.ClientKey, fakePC.HostKey = testKey(t), testKey(t)
	macEnd, left := net.Pipe()
	right, hostEnd := net.Pipe()
	defer left.Close()
	defer right.Close()
	macCheck, hostCheck := make(chan string, 1), make(chan string, 1)
	go func() { _, v, _ := Client(t.Context(), macEnd, "012345", m); macCheck <- v }()
	go func() { _, v, _ := Host(t.Context(), hostEnd, "012345", p, allow); hostCheck <- v }()
	l, r := middleHost(t, left, fakePC), middleMac(t, right, fakeMac)
	// The best order: hold the commitment of the Host, let the Mac finish.
	var commit commitB
	var na nonceA
	var nb nonceB
	own := nonce()
	if read(right, &commit) != nil || write(left, commitB{commitment(l.ids, own)}) != nil || read(left, &na) != nil || write(left, nonceB{own}) != nil {
		t.Fatal("Mac side")
	}
	shown := <-macCheck
	if shown == "" || shown != checkValue(l.ids, na.NA, own) {
		t.Fatal("Mac value")
	}
	// Every nonce sent now is a blind guess: the Host has not revealed its own.
	guess := nonce()
	if write(right, nonceA{guess}) != nil || read(right, &nb) != nil {
		t.Fatal("Host side")
	}
	if got := <-hostCheck; got == "" || got == shown || got != checkValue(r.ids, guess, nb.NB) || !bytes.Equal(commit.Commit, commitment(r.ids, nb.NB)) {
		t.Fatal("same value for both sides", got, shown)
	}
}

// A changed, reused, short or missing last frame never yields a value.
func TestCheckFrames(t *testing.T) {
	m, p := fixture(t)
	for name, last := range map[string]func(middle, nonceA, []byte) error{
		"other nonce":  func(l middle, _ nonceA, _ []byte) error { return write(l.c, nonceB{nonce()}) },
		"echoed nonce": func(l middle, na nonceA, _ []byte) error { return write(l.c, nonceB{na.NA}) },
		"short nonce":  func(l middle, _ nonceA, own []byte) error { return write(l.c, nonceB{own[:31]}) },
		"wrong frame":  func(l middle, _ nonceA, own []byte) error { return write(l.c, commitB{own}) },
		"closed":       func(l middle, _ nonceA, _ []byte) error { return l.c.Close() },
	} {
		t.Run("Mac/"+name, func(t *testing.T) {
			t.Parallel()
			a, b := net.Pipe()
			defer b.Close()
			done := make(chan error, 1)
			go func() {
				pc, v, err := Client(t.Context(), a, "012345", m)
				if v != "" || !reflect.DeepEqual(pc, PC{}) {
					err = errors.New("returned a peer")
				}
				done <- err
			}()
			l, own := middleHost(t, b, p), nonce()
			var na nonceA
			if write(b, commitB{commitment(l.ids, own)}) != nil || read(b, &na) != nil || last(l, na, own) != nil {
				t.Fatal("frames")
			}
			if err := <-done; err != ErrExchange {
				t.Fatal(err)
			}
		})
	}
	for name, last := range map[string]func(net.Conn) error{
		"short nonce": func(c net.Conn) error {
			if write(c, nonceA{make([]byte, 31)}) == nil && read(c, &nonceB{}) == nil {
				return errors.New("revealed")
			}
			return nil
		},
		"wrong frame": func(c net.Conn) error { return write(c, nonceB{nonce()}) },
		"closed":      func(c net.Conn) error { return c.Close() },
		"no reader": func(c net.Conn) error { // the reveal must be written too
			defer c.Close()
			return write(c, nonceA{nonce()})
		},
	} {
		t.Run("Host/"+name, func(t *testing.T) {
			t.Parallel()
			a, b := net.Pipe()
			defer a.Close()
			done := make(chan error, 1)
			go func() {
				mac, v, err := Host(t.Context(), b, "012345", p, allow)
				if v != "" || !reflect.DeepEqual(mac, Mac{}) {
					err = errors.New("returned a peer")
				}
				done <- err
			}()
			middleMac(t, a, m)
			if read(a, &commitB{}) != nil || last(a) != nil {
				t.Fatal("frames")
			}
			if err := <-done; err != ErrVerified {
				t.Fatal(err)
			}
		})
	}
}

// A version 1 peer ends before it costs an attempt or sees a derived value.
func TestOlderPeer(t *testing.T) {
	m, p := fixture(t)
	old := bind("B")
	old.Version = 1
	a, b := net.Pipe()
	done := make(chan error, 1)
	go func() { _, _, err := Client(t.Context(), a, "012345", m); done <- err }()
	if write(b, offer{old, p, make([]byte, 16)}) != nil || <-done != ErrExchange {
		t.Fatal("Mac accepted an older Host")
	}
	if n, err := b.Read(make([]byte, 1)); n != 0 || err != io.EOF {
		t.Fatal("Mac answered an older Host")
	}
	old = bind("A")
	old.Version = 1
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	a, b = net.Pipe()
	go func() {
		_, _, err := Host(t.Context(), b, "012345", p, func() error { t.Error("attempt charged"); return nil })
		done <- err
	}()
	if read(a, &offer{}) != nil || write(a, request{old, m}) != nil || write(a, pointA{k.PublicKey().Bytes()}) != nil || <-done != ErrExchange {
		t.Fatal("Host accepted an older Mac")
	}
}

func testKey(t *testing.T) []byte {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	k, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return k.Marshal()
}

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
			t.Parallel()
			a, b := net.Pipe()
			defer a.Close()
			begun := 0
			done := make(chan error, 1)
			go func() {
				_, _, err := Host(t.Context(), b, "012345", p, func() error {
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
				_, _, err := Host(t.Context(), b, "012345", p, func() error {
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
				_, _, err := Host(ctx, a, "012345", p, allow)
				done <- err
			} else {
				_, _, err := Client(ctx, a, "012345", m)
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
	if _, _, err := provider(t.Context(), "012345", req, offer{bind("B"), p, make([]byte, 16)}, true); err == nil {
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

// Both nonces must be fresh. A constant one could be searched against.
func TestFreshNonces(t *testing.T) {
	m, p := fixture(t)
	run := func() (na, nb string) {
		a, b := net.Pipe()
		defer b.Close()
		go Client(t.Context(), a, "012345", m)
		l := middleHost(t, b, p)
		var gotA nonceA
		if write(b, commitB{commitment(l.ids, nonce())}) != nil || read(b, &gotA) != nil {
			t.Fatal("no Mac nonce")
		}
		c, d := net.Pipe()
		defer c.Close()
		go Host(t.Context(), d, "012345", p, allow)
		middleMac(t, c, m)
		var gotB nonceB
		if read(c, &commitB{}) != nil || write(c, nonceA{nonce()}) != nil || read(c, &gotB) != nil {
			t.Fatal("no Host nonce")
		}
		return string(gotA.NA), string(gotB.NB)
	}
	a1, b1 := run()
	a2, b2 := run()
	if len(a1) != 32 || len(b1) != 32 || a1 == a2 || b1 == b2 || a1 == b1 || a2 == b2 {
		t.Fatal("reused nonce")
	}
}

// A Host without the code can guess everything but the confirmation.
func TestWrongConfirmation(t *testing.T) {
	m, p := fixture(t)
	a, c := net.Pipe()
	defer c.Close()
	done := make(chan error, 1)
	go func() { _, _, err := Client(t.Context(), a, "012345", m); done <- err }()
	b := offer{bind("B"), p, make([]byte, 16)}
	var pa pointA
	if write(c, b) != nil || read(c, &request{}) != nil || read(c, &pa) != nil {
		t.Fatal("no request")
	}
	s, _, err := provider(t.Context(), "012345", request{bind("A"), m}, b, true)
	if err != nil {
		t.Fatal(err)
	}
	pb, err := s.Exchange(pa.PA)
	if err != nil || write(c, pointB{pb}) != nil || read(c, &confirmA{}) != nil || write(c, confirmB{make([]byte, 32)}) != nil {
		t.Fatal("frames", err)
	}
	if write(c, commitB{make([]byte, 32)}) == nil || <-done != ErrExchange {
		t.Fatal("continued with a Host that did not prove the code")
	}
}

// Silence in the last frames ends either side after one step.
func TestSilentCheck(t *testing.T) {
	for _, host := range []bool{true, false} {
		synctest.Test(t, func(t *testing.T) {
			m, p := fixture(t)
			a, b := net.Pipe()
			defer a.Close()
			done := make(chan error, 1)
			go func() {
				var err error
				if host {
					_, _, err = Host(t.Context(), b, "012345", p, allow)
				} else {
					_, _, err = Client(t.Context(), b, "012345", m)
				}
				done <- err
			}()
			want := ErrExchange
			if host {
				middleMac(t, a, m)
				if read(a, &commitB{}) != nil {
					t.Fatal("no commitment")
				}
				want = ErrVerified
			} else {
				middleHost(t, a, p)
				want = ErrSilent
			}
			start := time.Now()
			if err := <-done; err != want || time.Since(start) != step {
				t.Fatal(host, err, time.Since(start))
			}
		})
	}
	synctest.Test(t, func(t *testing.T) {
		m, _ := fixture(t)
		a, b := net.Pipe()
		defer a.Close()
		start := time.Now()
		if _, _, err := Client(t.Context(), b, "012345", m); err != ErrSilent || time.Since(start) != step {
			t.Fatal("silent Host", err, time.Since(start))
		}
	})
}

// The Host serializes attempts by holding PB back. That is not silence.
func TestSlowPoint(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, p := fixture(t)
		a, c := net.Pipe()
		defer c.Close()
		done := make(chan error, 1)
		go func() { _, _, err := Client(t.Context(), a, "012345", m); done <- err }()
		b := offer{bind("B"), p, make([]byte, 16)}
		var pa pointA
		if write(c, b) != nil || read(c, &request{}) != nil || read(c, &pa) != nil {
			t.Fatal("no request")
		}
		s, _, err := provider(t.Context(), "012345", request{bind("A"), m}, b, true)
		if err != nil {
			t.Fatal(err)
		}
		pb, err := s.Exchange(pa.PA)
		time.Sleep(time.Minute)
		if err != nil || write(c, pointB{pb}) != nil || read(c, &confirmA{}) != nil {
			t.Fatal("gave up while the Host was busy", err)
		}
		c.Close()
		if err := <-done; err != ErrExchange {
			t.Fatal(err)
		}
	})
}
