// Package objtest drives synthetic v3 transfers in Windows Host tests.
package objtest

import (
	"encoding/binary"
	"io"
	"testing"
)

type Client struct {
	t  *testing.T
	rw io.ReadWriter
	id uint32
}

var be = binary.BigEndian

func New(t *testing.T, rw io.ReadWriter) *Client {
	t.Helper()
	c := &Client{t: t, rw: rw, id: 2}
	kind, body := c.Do(1, nil)
	if kind != 2 || len(body) != 0 {
		t.Fatal("invalid version")
	}
	return c
}

// Do sends one request and returns the response type and fields after ID.
func (c *Client) Do(kind byte, body []byte) (byte, []byte) {
	c.t.Helper()
	c.id++
	p := be.AppendUint32(nil, uint32(len(body)+5))
	p = be.AppendUint32(append(p, kind), c.id)
	p = append(p, body...)
	if n, err := c.rw.Write(p); err != nil || n != len(p) {
		c.t.Fatal("short request", err)
	}
	if _, err := io.ReadFull(c.rw, p[:4]); err != nil {
		c.t.Fatal(err)
	}
	n := be.Uint32(p)
	if n < 5 || n > 256<<10 {
		c.t.Fatal("invalid response size")
	}
	out := make([]byte, n)
	if _, err := io.ReadFull(c.rw, out); err != nil || be.Uint32(out[1:]) != c.id {
		c.t.Fatal("unmatched response", err)
	}
	return out[0], out[5:]
}

func String(data []byte) []byte { return append(be.AppendUint32(nil, uint32(len(data))), data...) }
func (c *Client) checkString(want, kind byte, p []byte) []byte {
	c.t.Helper()
	if kind != want || len(p) < 4 || int(be.Uint32(p)) != len(p)-4 {
		c.t.Fatal("unexpected SFTP string response", kind)
	}
	return p[4:]
}
func (c *Client) success(kind byte, body []byte) {
	c.t.Helper()
	if kind != 101 || len(body) != 12 || be.Uint32(body) != 0 {
		c.t.Fatal("SFTP operation failed", kind)
	}
}
func (c *Client) Open(token string, mode uint32) []byte {
	c.t.Helper()
	body := be.AppendUint32(String([]byte("/objects/"+token)), mode)
	kind, p := c.Do(3, be.AppendUint32(body, 0))
	return String(c.checkString(102, kind, p))
}
func (c *Client) Upload(token string, data []byte) {
	c.t.Helper()
	h := c.Open(token, 2)
	for pos := 0; pos < len(data); pos += 32768 {
		chunk := data[pos:min(pos+32768, len(data))]
		c.success(c.Do(6, append(be.AppendUint64(h, uint64(pos)), String(chunk)...)))
	}
	c.success(c.Do(4, h))
}

func (c *Client) Download(token string) []byte {
	c.t.Helper()
	h := c.Open(token, 1)
	var data []byte
	for {
		kind, p := c.Do(5, be.AppendUint32(be.AppendUint64(h, uint64(len(data))), 32768))
		if kind == 101 && len(p) == 12 && be.Uint32(p) == 1 {
			break
		}
		chunk := c.checkString(103, kind, p)
		if len(chunk) == 0 {
			c.t.Fatal("empty data packet")
		}
		data = append(data, chunk...)
	}
	c.success(c.Do(4, h))
	return data
}
