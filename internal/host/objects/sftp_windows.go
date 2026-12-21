package objects

import (
	"encoding/binary"
	"errors"
	"io"
	"strings"
)

// SFTP v3 (draft-ietf-secsh-filexfer-02). No filesystem or extensions.
const (
	initPacket  = 1
	version     = 2
	open        = 3
	closeFile   = 4
	read        = 5
	write       = 6
	status      = 101
	handle      = 102
	data        = 103
	ok          = 0
	eof         = 1
	denied      = 3
	failure     = 4
	malformed   = 5
	unsupported = 8
	maxPacket   = 256 << 10
	maxData     = maxPacket - 9
)

type subsystem struct{ *Store }

var big = binary.BigEndian

// Serve takes ownership of a single SFTP subsystem. An interrupted subsystem
// forfeits open handles. A cleanly closed upload remains until control Reset.
func (s *Store) Serve(rw io.ReadWriteCloser) (err error) {
	if rw == nil {
		return ErrTransfer
	}
	sub := &subsystem{s}
	defer func() {
		s.mu.Lock()
		for k, o := range s.handles {
			if o.owner == sub {
				delete(s.handles, k)
				err = errors.Join(err, ErrTransfer, o.discard())
			}
		}
		s.mu.Unlock()
		err = errors.Join(err, rw.Close())
	}()
	var prefix [4]byte
	started := false
	for {
		if _, err := io.ReadFull(rw, prefix[:]); err != nil {
			if err == io.EOF && started {
				return nil
			}
			return ErrTransfer
		}
		size := big.Uint32(prefix[:])
		if size < 5 || size > maxPacket {
			return ErrTransfer
		}
		p := make([]byte, size)
		if _, err := io.ReadFull(rw, p); err != nil {
			return ErrTransfer
		}
		var out []byte
		if !started {
			if p[0] != initPacket || len(p) != 5 || big.Uint32(p[1:]) != 3 {
				return ErrTransfer
			}
			out = packet(version, 3)
			started = true
		} else {
			if p[0] == initPacket {
				return ErrTransfer
			}
			out = sub.dispatch(p[0], big.Uint32(p[1:]), p[5:])
		}
		big.PutUint32(out, uint32(len(out)-4))
		if n, e := rw.Write(out); e != nil || n != len(out) {
			return ErrTransfer
		}
	}
}

func packet(kind byte, id uint32) []byte { return big.AppendUint32([]byte{0, 0, 0, 0, kind}, id) }
func reply(id, code uint32) []byte {
	// Empty message and language. Never return host errors, names or paths.
	return append(big.AppendUint32(packet(status, id), code), make([]byte, 8)...)
}
func value(kind byte, id uint32, b []byte) []byte {
	return append(big.AppendUint32(packet(kind, id), uint32(len(b))), b...)
}

func take(p []byte) (value, rest []byte, valid bool) {
	if len(p) < 4 {
		return nil, nil, false
	}
	n := big.Uint32(p)
	if uint64(n) > uint64(len(p)-4) {
		return nil, nil, false
	}
	return p[4 : 4+n], p[4+n:], true
}

func (s *subsystem) dispatch(kind byte, id uint32, p []byte) []byte {
	if kind < open || kind > write {
		return reply(id, unsupported)
	}
	key, body, valid := take(p)
	if !valid {
		return reply(id, malformed)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if kind == open {
		const prefix = "/objects/"
		if len(body) != 8 || big.Uint32(body[4:]) != 0 || len(key) != len(prefix)+22 || !strings.HasPrefix(string(key), prefix) {
			return reply(id, denied)
		}
		o := s.slots[string(key[len(prefix):])]
		if o == nil || o.owner != nil {
			return reply(id, denied)
		}
		flags := big.Uint32(body)
		if !(o.upload != nil && flags == 2 || o.download != nil && flags == 1) {
			return reply(id, denied)
		}
		if s.authorize() != nil {
			o.discard()
			return reply(id, denied)
		}
		h := token()
		if s.handles[h] != nil {
			return reply(id, failure)
		}
		o.owner, o.handle = s, h
		s.handles[h] = o
		s.advanced()
		return value(handle, id, []byte(h))
	}
	o := s.handles[string(key)]
	if o == nil || o.owner != s {
		return reply(id, denied)
	}
	fail := func(code uint32) []byte {
		delete(s.handles, o.handle)
		o.discard()
		return reply(id, code)
	}
	if s.authorize() != nil {
		return fail(denied)
	}
	switch kind {
	case closeFile:
		if len(body) != 0 {
			return fail(malformed)
		}
		if o.upload != nil && s.Verifying != nil {
			defer s.Verifying()()
		}
		if !o.finish() {
			return fail(failure)
		}
		if s.authorize() != nil {
			return fail(denied)
		}
		delete(s.handles, o.handle)
		o.complete = true
		if s.download == o {
			delete(s.slots, o.slot.Token)
			s.download = nil
		}
	case write:
		if len(body) < 12 {
			return fail(malformed)
		}
		chunk, tail, ok := take(body[8:])
		if !ok || len(tail) != 0 {
			return fail(malformed)
		}
		if !o.write(big.Uint64(body), chunk) {
			return fail(failure)
		}
	case read:
		if len(body) != 12 {
			return fail(malformed)
		}
		chunk, err := o.read(big.Uint64(body), big.Uint32(body[8:]))
		if err != nil && err != io.EOF {
			return fail(failure)
		}
		if s.authorize() != nil {
			return fail(denied)
		}
		s.advanced()
		if err == io.EOF {
			return reply(id, eof)
		}
		return value(data, id, chunk)
	}
	s.advanced()
	return reply(id, ok)
}

func (s *Store) advanced() {
	if s.progress != nil {
		s.progress()
	}
}
