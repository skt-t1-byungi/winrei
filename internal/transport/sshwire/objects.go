package sshwire

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"io"
	"time"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
)

// SFTP v3, restricted to the five operations supported by WinRei objects.
// No path from the caller ever reaches the subsystem.
const (
	initPacket = 1
	version    = 2
	open       = 3
	closeFile  = 4
	read       = 5
	write      = 6
	status     = 101
	handle     = 102
	data       = 103
	// Fit the payload and largest WRITE header in a single 32 KiB SSH
	// channel packet. SFTP v3 bounds the opaque handle at 256 bytes.
	packetSize = 32 << 10
	maxHandle  = 256
	chunk      = packetSize - 25 - maxHandle
)

var big = binary.BigEndian

type sftp struct {
	rw io.ReadWriter
	id uint32
	// One request at a time. Reuse its packet for the corresponding reply.
	packetBuf []byte
}

func (s *sftp) packet(op byte, name []byte) []byte {
	if op == initPacket {
		s.id = 3 // INIT carries the protocol version instead of a request ID.
	} else {
		s.id++
	}
	s.packetBuf[4] = op
	b := big.AppendUint32(s.packetBuf[:5], s.id)
	if op != initPacket {
		b = big.AppendUint32(b, uint32(len(name)))
		b = append(b, name...)
	}
	return b
}

// exchange returns only the expected reply, an explicit EOF on READ,
// or a local error. Never surface server strings as diagnostics.
func (s *sftp) exchange(b []byte, want byte) ([]byte, error) {
	big.PutUint32(b, uint32(len(b)-4))
	if n, err := s.rw.Write(b); err != nil || n != len(b) {
		return nil, ErrConnection
	}
	header := s.packetBuf[:9]
	if _, err := io.ReadFull(s.rw, header); err != nil {
		return nil, ErrConnection
	}
	size := big.Uint32(header)
	if size < 5 || size > chunk+9 || big.Uint32(header[5:]) != s.id {
		return nil, v1.ErrFrame
	}
	body := s.packetBuf[9 : 4+size]
	if _, err := io.ReadFull(s.rw, body); err != nil {
		return nil, ErrConnection
	}
	if header[4] == status {
		if len(body) != 12 || big.Uint64(body[4:]) != 0 {
			return nil, v1.ErrFrame
		}
		code := big.Uint32(body)
		if want == data && code == 1 {
			return nil, io.EOF
		}
		if want == status && code == 0 {
			return nil, nil
		}
		return nil, v1.ErrFrame
	}
	if header[4] != want {
		return nil, v1.ErrFrame
	}
	if want == version && len(body) == 0 {
		return nil, nil
	}
	if want != handle && want != data || len(body) <= 4 || big.Uint32(body) != uint32(len(body)-4) || (want == handle && len(body) > 4+maxHandle) {
		return nil, v1.ErrFrame
	}
	if want == handle {
		return bytes.Clone(body[4:]), nil
	}
	return body[4:], nil
}

func (c *Conn) Upload(ctx context.Context, slot v1.Slot, r io.Reader) error {
	if r == nil {
		return v1.ErrFrame
	}
	return c.transfer(ctx, slot, r, nil)
}

// Download requires a private destination. Publish only on success, after
// the content, EOF and final CLOSE response have all been verified.
func (c *Conn) Download(ctx context.Context, slot v1.Slot, w io.Writer) error {
	if w == nil {
		return v1.ErrFrame
	}
	return c.transfer(ctx, slot, nil, w)
}

func (c *Conn) transfer(ctx context.Context, slot v1.Slot, r io.Reader, w io.Writer) error {
	return c.run(ctx, func() error {
		if c.pending == nil || *c.pending != slot || c.upload != (r != nil) {
			return v1.ErrFrame
		}
		c.pending = nil
		s := &c.objects
		if s.rw == nil {
			ch, err := c.subsystem("sftp")
			if err != nil {
				return err
			}
			s.rw = ch
			s.packetBuf = make([]byte, packetSize)
			if _, err = s.exchange(s.packet(initPacket, nil), version); err != nil {
				return err
			}
		}
		defer clear(s.packetBuf)
		flags := uint32(1)
		if r != nil {
			flags = 2
		}
		b := s.packet(open, []byte("/objects/"+slot.Token))
		b = big.AppendUint32(b, flags)
		h, err := s.exchange(big.AppendUint32(b, 0), handle)
		if err != nil {
			return err
		}
		hash := sha256.New()
		var offset int64
		for {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if c.raw.SetDeadline(time.Now().Add(idle)) != nil {
				return ErrConnection
			}
			if r != nil {
				if offset == slot.Size {
					var extra [1]byte
					if n, err := io.ReadFull(r, extra[:]); n != 0 || err != io.EOF {
						return v1.ErrFrame
					}
					break
				}
				size := min(slot.Size-offset, chunk)
				b := big.AppendUint64(s.packet(write, h), uint64(offset))
				b = big.AppendUint32(b, uint32(size))
				buf := b[len(b) : len(b)+int(size)]
				if _, err := io.ReadFull(r, buf); err != nil {
					return v1.ErrFrame
				}
				hash.Write(buf)
				if _, err := s.exchange(b[:len(b)+len(buf)], status); err != nil {
					return err
				}
				offset += size
			} else {
				b := big.AppendUint64(s.packet(read, h), uint64(offset))
				buf, err := s.exchange(big.AppendUint32(b, chunk), data)
				if err == io.EOF {
					break
				}
				if err != nil {
					return err
				}
				if int64(len(buf)) > slot.Size-offset {
					return v1.ErrFrame
				}
				if n, err := w.Write(buf); err != nil || n != len(buf) {
					return io.ErrShortWrite
				}
				hash.Write(buf)
				offset += int64(len(buf))
			}
		}
		if offset != slot.Size || hex.EncodeToString(hash.Sum(nil)) != slot.SHA256 {
			return v1.ErrFrame
		}
		_, err = s.exchange(s.packet(closeFile, h), status)
		return err
	})
}
