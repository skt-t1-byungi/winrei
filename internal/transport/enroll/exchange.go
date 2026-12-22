// Package enroll is a review-only adapter. Peers are authenticated by the
// one-time code but have no SSH grant until a separate Windows decision.
// Only public, non-personal enrollment metadata may appear in these frames.
package enroll

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	spake2 "github.com/backkem/spake2-go"
	"golang.org/x/crypto/scrypt"
	"golang.org/x/crypto/ssh"
)

type Mac struct {
	MacID, Name string
	ClientKey   []byte
}

type PC struct {
	DeviceID, Name, Arch, User string
	HostKey                    []byte
}

type binding struct {
	Version                 int
	Purpose, Role           string
	EnrollmentPort, SSHPort int
}

type offer struct {
	Binding binding
	PC      PC
	Salt    []byte
}

type request struct {
	Binding binding
	Mac     Mac
}

type pointA struct{ PA []byte }
type pointB struct{ PB []byte }
type confirmA struct{ CA []byte }
type confirmB struct{ CB []byte }
type commitB struct{ Commit []byte }
type nonceA struct{ NA []byte }
type nonceB struct{ NB []byte }

// Version 2 adds the check value. Peers of another version fail on the first
// frame they receive and never fall back.
func bind(role string) binding { return binding{2, "winrei.enroll", role, 49731, 49732} }

var (
	ErrExchange = errors.New("WinRei enrollment did not complete")
	// ErrVerified is an ErrExchange after the Mac proved the code to the Host.
	// The code is used up although there is nobody to approve.
	ErrVerified = fmt.Errorf("%w after a verified code", ErrExchange)
	// ErrSilent is an ErrExchange after the Host stopped answering. It says
	// nothing about the code.
	ErrSilent = fmt.Errorf("%w: no answer in time", ErrExchange)
	digits    = regexp.MustCompile(`^[0-9]{6}$`)
	// Opaque Windows selector pinned to Go 1.27's rand.Text wire shape.
	account = regexp.MustCompile(`^[A-Z2-7]{26}$`)
	// A name that crosses before authentication must not carry a sentence, a
	// fingerprint or a personal label into the Windows approval prompt.
	macName = regexp.MustCompile(`^Mac [A-Z2-7]{4}$`)
	token   = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)
)

func display(s string) bool {
	if len(s) == 0 || len(s) > 256 || !utf8.ValidString(s) || strings.TrimSpace(s) != s {
		return false
	}
	visible := false
	for _, r := range s {
		// Hangul fillers and the blank Braille cell print as nothing.
		if !unicode.IsPrint(r) || unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r) || r == '\u2800' {
			return false
		}
		if !unicode.IsMark(r) && r != ' ' {
			visible = true
		}
	}
	return visible
}

func key(b []byte) bool {
	pub, err := ssh.ParsePublicKey(b)
	return err == nil && pub.Type() == ssh.KeyAlgoED25519 && bytes.Equal(pub.Marshal(), b)
}

func (m Mac) valid() bool {
	return token.MatchString(m.MacID) && macName.MatchString(m.Name) && key(m.ClientKey)
}

func (p PC) valid() bool {
	return token.MatchString(p.DeviceID) && display(p.Name) &&
		(p.Arch == "x64" || p.Arch == "arm64") && account.MatchString(p.User) && key(p.HostKey)
}

const maxFrame = 4096

// step bounds each silent wait on the peer before consent. An honest Mac
// needs one scrypt evaluation at most between frames.
const step = 10 * time.Second

func encode(v any) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil || len(b) > maxFrame {
		return nil, ErrExchange
	}
	return append(binary.BigEndian.AppendUint32(nil, uint32(len(b))), b...), nil
}

func write(w io.Writer, v any) error {
	b, err := encode(v)
	if err != nil {
		return err
	}
	if n, err := w.Write(b); err != nil || n != len(b) {
		return ErrExchange
	}
	return nil
}

func read(r io.Reader, v any) error {
	var header [4]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return err
	}
	size := binary.BigEndian.Uint32(header[:])
	if size == 0 || size > maxFrame {
		return ErrExchange
	}
	b := make([]byte, size)
	if _, err := io.ReadFull(r, b); err != nil {
		return err
	}
	if json.Unmarshal(b, v, json.RejectUnknownMembers(true)) != nil {
		return ErrExchange
	}
	canonical, err := json.Marshal(v)
	if err != nil || !bytes.Equal(b, canonical) {
		return ErrExchange
	}
	return nil
}

// The exact prefixed identity records bind role, version, purpose, both
// ports and all advertised fields. No optional AAD, no alternate suite.
// Password profile for review only. The provider applies its own password
// conversion to the result of scrypt. Caller never supplies cost factors.
func password(code string, salt []byte) ([]byte, error) {
	if !digits.MatchString(code) || len(salt) != 16 {
		return nil, ErrExchange
	}
	d := []byte(code)
	defer clear(d)
	return scrypt.Key(d, salt, 32768, 8, 1, 32)
}

// The second result holds both identity records exactly as bound.
func provider(ctx context.Context, code string, a request, b offer, host bool) (*spake2.SPAKE2, []byte, error) {
	if a.Binding != bind("A") || b.Binding != bind("B") || !a.Mac.valid() || !b.PC.valid() ||
		len(b.Salt) != 16 || bytes.Equal(a.Mac.ClientKey, b.PC.HostKey) || ctx.Err() != nil {
		return nil, nil, ErrExchange
	}
	opts := spake2.DefaultOptions()
	var err error
	if opts.IdentityA, err = encode(a); err != nil {
		return nil, nil, err
	}
	if opts.IdentityB, err = encode(b); err != nil {
		return nil, nil, err
	}
	pw, err := password(code, b.Salt)
	defer clear(pw)
	if err != nil || ctx.Err() != nil {
		return nil, nil, ErrExchange
	}
	ids := slices.Concat(opts.IdentityA, opts.IdentityB)
	if host {
		return spake2.NewServer(pw, opts), ids, nil
	}
	return spake2.NewClient(pw, opts), ids, nil
}

// The check value covers a code that somebody else saw or guessed. Such a
// peer runs a separate exchange with each side. The Host commits to its nonce
// before it sees the other one, so nobody can search for keys or nonces that
// give both screens the same value. Each exchange is one blind guess.
func commitment(ids, nb []byte) []byte {
	d := sha256.Sum256(slices.Concat([]byte("winrei.enroll.v2.commit\x00"), ids, nb))
	return d[:]
}

// checkValue uses the letters of RFC 8628 section 6.1: no vowels, no digits.
// It cannot be mistaken for the six-digit code.
func checkValue(ids, na, nb []byte) string {
	const letters = "BCDFGHJKLMNPQRSTVWXZ"
	d := sha256.Sum256(slices.Concat([]byte("winrei.enroll.v2.check\x00"), ids, na, nb))
	n := binary.BigEndian.Uint64(d[:8])
	out := []byte("XXX-XXX")
	for i := range out {
		if out[i] != '-' {
			out[i] = letters[n%uint64(len(letters))]
			n /= uint64(len(letters))
		}
	}
	return string(out)
}

func nonce() []byte {
	b := make([]byte, 32)
	rand.Read(b)
	return b
}

func point(raw []byte) bool {
	_, err := ecdh.P256().NewPublicKey(raw)
	return err == nil
}

// A failed exchange owns and closes the connection. Success leaves it to
// the caller. Caller enforces the original enrollment window and consent
// deadline outside this I/O limit. Never retry a code automatically.
func exchange[T any](ctx context.Context, c net.Conn, code string, run func(context.Context) (T, error)) (T, error) {
	var zero T
	if c == nil {
		return zero, ErrExchange
	}
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	var peer T
	err := ErrExchange
	if digits.MatchString(code) && ctx.Err() == nil {
		peer, err = run(ctx)
	}
	if !stop() || err != nil || ctx.Err() != nil {
		c.Close()
		if ctx.Err() != nil {
			return zero, ctx.Err()
		}
		if errors.Is(err, ErrVerified) {
			return zero, ErrVerified
		}
		return zero, ErrExchange
	}
	return peer, nil
}

// Host calls begin once, after a well-formed request and point arrive and
// before any work that depends on the code. begin must check the ticket,
// serialize and charge the attempt. Its error closes the connection. If it
// waits, it must stop with the ticket and check the ticket again after. The
// peer has one step before begin and one after it. Limit the number of
// connections outside this package. Use the returned key only for the
// matching local approval ticket. Show the check value with that ticket,
// never store, log or send it.
func Host(ctx context.Context, c net.Conn, code string, pc PC, begin func() error) (Mac, string, error) {
	var check string
	mac, err := exchange(ctx, c, code, func(ctx context.Context) (Mac, error) {
		if !pc.valid() || begin == nil {
			return Mac{}, ErrExchange
		}
		b := offer{bind("B"), pc, make([]byte, 16)}
		rand.Read(b.Salt)
		var a request
		var pa pointA
		idle := time.AfterFunc(step, func() { c.Close() })
		defer idle.Stop()
		if write(c, b) != nil || read(c, &a) != nil || read(c, &pa) != nil || !point(pa.PA) ||
			a.Binding != bind("A") || !a.Mac.valid() ||
			!idle.Stop() || begin() != nil {
			return Mac{}, ErrExchange
		}
		idle.Reset(step)
		s, ids, err := provider(ctx, code, a, b, true)
		if err != nil {
			return Mac{}, err
		}
		pb, err := s.Exchange(pa.PA)
		if err != nil || write(c, pointB{pb}) != nil {
			return Mac{}, ErrExchange
		}
		var ca confirmA
		if read(c, &ca) != nil || len(ca.CA) != 32 {
			return Mac{}, ErrExchange
		}
		cb, err := s.Confirm(ca.CA)
		if err != nil {
			return Mac{}, ErrExchange
		}
		nb := nonce()
		var na nonceA
		if write(c, confirmB{cb}) != nil || write(c, commitB{commitment(ids, nb)}) != nil ||
			read(c, &na) != nil || len(na.NA) != 32 || write(c, nonceB{nb}) != nil || !idle.Stop() {
			return Mac{}, ErrVerified
		}
		check = checkValue(ids, na.NA, nb)
		return a.Mac, nil
	})
	if err != nil {
		return Mac{}, "", err
	}
	return mac, check, nil
}

// Client returns the Host identity and the check value after mutual
// confirmation. A Host that knows the code can be an impostor, so continue
// only after the user has seen the same value on the PC. Only a pinned SSH
// check with the fresh Mac key can establish an active grant.
func Client(ctx context.Context, c net.Conn, code string, mac Mac) (PC, string, error) {
	var check string
	var silent atomic.Bool
	pc, err := exchange(ctx, c, code, func(ctx context.Context) (PC, error) {
		// The Host may hold back PB while it serializes attempts.
		idle := time.AfterFunc(step, func() { silent.Store(true); c.Close() })
		defer idle.Stop()
		a := request{bind("A"), mac}
		var b offer
		if !mac.valid() || read(c, &b) != nil {
			return PC{}, ErrExchange
		}
		s, ids, err := provider(ctx, code, a, b, false)
		if err != nil {
			return PC{}, err
		}
		pa, err := s.Start()
		if err != nil || write(c, a) != nil || write(c, pointA{pa}) != nil || !idle.Stop() {
			return PC{}, ErrExchange
		}
		var pb pointB
		if read(c, &pb) != nil || !point(pb.PB) {
			return PC{}, ErrExchange
		}
		idle.Reset(step)
		ca, err := s.Finish(pb.PB)
		if err != nil || write(c, confirmA{ca}) != nil {
			return PC{}, ErrExchange
		}
		var cb confirmB
		if read(c, &cb) != nil || len(cb.CB) != 32 || s.Verify(cb.CB) != nil {
			return PC{}, ErrExchange
		}
		na := nonce()
		var commit commitB
		var nb nonceB
		if read(c, &commit) != nil || write(c, nonceA{na}) != nil || read(c, &nb) != nil || len(nb.NB) != 32 ||
			!bytes.Equal(commit.Commit, commitment(ids, nb.NB)) || !idle.Stop() {
			return PC{}, ErrExchange
		}
		check = checkValue(ids, na, nb.NB)
		return b.PC, nil
	})
	if err == ErrExchange && silent.Load() {
		err = ErrSilent
	}
	if err != nil {
		return PC{}, "", err
	}
	return pc, check, nil
}

// ErrLostCompletion means the peer closed or transport failed after mutual
// confirmation. Only one pinned authentication check is permitted. Never
// replay the code or assume an approval.
var ErrLostCompletion = errors.New("WinRei enrollment completion unknown")

type completion struct{ Complete bool }

// Complete sends one advisory marker and closes the connection. Only call
// after the Windows user approved the verified key and the grant is durable.
func Complete(ctx context.Context, c net.Conn) error {
	return finish(ctx, c, func() error { return write(c, completion{true}) })
}

// Wait consumes the advisory marker and closes the connection. Neither this
// marker nor transport loss is evidence of authorization. Only call after
// Client succeeds. Caller must supply the original approval deadline.
func Wait(ctx context.Context, c net.Conn) error {
	return finish(ctx, c, func() error {
		var m completion
		if err := read(c, &m); err != nil {
			if err == ErrExchange {
				return err
			}
			return ErrLostCompletion
		}
		if !m.Complete {
			return ErrExchange
		}
		return nil
	})
}

func finish(ctx context.Context, c net.Conn, op func() error) error {
	if c == nil {
		return ErrExchange
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	if err := ctx.Err(); err != nil {
		return err
	}
	err := op()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}
