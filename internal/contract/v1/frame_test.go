package v1_test

import (
	"bytes"
	"encoding/binary"
	"os"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	"github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/testdata/phase0"
	"github.com/skt-t1-byungi/winrei/testdata/phase1"
)

func TestTranscript(t *testing.T) {
	raw, err := os.ReadFile("../../../testdata/phase1/control.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	var stream, lines bytes.Buffer
	for _, f := range phase1.Transcript() {
		b, err := v1.Encode(f)
		if err != nil || int(binary.BigEndian.Uint32(b)) != len(b)-4 {
			t.Fatal(f.Op, err)
		}
		stream.Write(b)
		lines.Write(b[4:])
		lines.WriteByte('\n')
	}
	if !bytes.Equal(lines.Bytes(), raw) {
		t.Fatal("wire bytes changed")
	}
	ch := iotest.OneByteReader(&stream)
	read := func() v1.Frame {
		t.Helper()
		f, err := v1.Read(ch)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	var chosen v1.Hello
	for seq := uint32(1); stream.Len() > 0; seq++ {
		req, res := read(), read()
		if !req.Match(res) || res.Fault != "" || req.Seq != seq {
			t.Fatal(seq)
		}
		if seq == 1 {
			chosen = *req.Body.(*v1.Hello)
			if chosen.Accept(*res.Body.(*v1.Hello)) != nil {
				t.Fatal("negotiation")
			}
		} else if chosen.CheckRequest(req, seq) != nil {
			t.Fatal(req.Op)
		}
		switch q := req.Body.(type) {
		case *v1.Inspect:
			if v1.CheckManifest(q.Files, phase1.InputID) != nil {
				t.Fatal("input")
			}
		case *v1.Transfer:
			slot := res.Body.(*v1.Slot)
			if slot.Size != q.File.Size || slot.SHA256 != q.File.SHA256 {
				t.Fatal("slot")
			}
			for _, f := range phase0.Cases()["interrupted"].Files {
				if f.Name != q.File.Path {
					continue
				}
				if slot.Verify(strings.NewReader(f.Source)) != nil {
					t.Fatal("complete payload rejected")
				}
				if f.Received != f.Source && slot.Verify(strings.NewReader(f.Received)) == nil {
					t.Fatal("partial file accepted")
				}
			}
		case *v1.Start:
			r := res.Body.(*contract.Result)
			if chosen.CheckResult(q.Request, nil, *r) != nil || r.Exit.Code != 7 || string(r.Exit.Stderr.Bytes) != "실패" {
				t.Fatal("observation")
			}
		}
	}
}

func packet(s string) []byte { return append(binary.BigEndian.AppendUint32(nil, uint32(len(s))), s...) }
func TestRejectMalformed(t *testing.T) {
	frames := phase1.Transcript()
	b, _ := v1.Encode(frames[0])
	for i := 0; i < len(b); i++ {
		if _, err := v1.Read(bytes.NewReader(b[:i])); err == nil {
			t.Fatalf("accepted %d bytes", i)
		}
	}
	for _, n := range []uint32{0, v1.MaxFrame + 1, ^uint32(0)} {
		if _, err := v1.Read(bytes.NewReader(binary.BigEndian.AppendUint32(nil, n))); err != v1.ErrFrame {
			t.Fatal(n, err)
		}
	}
	result, _ := v1.Encode(frames[len(frames)-3])
	for _, test := range [][2]string{
		{`"Version":1`, `"Version":2`}, {`"Seq":10`, `"Seq":0`}, {`"Code":7,`, ""},
		{`"Code":7`, `"Code":0,"Code":7`}, {`"Code":7`, `"code":7`}, {`"Code":7`, `"Code":null`},
		{`"Code":7`, `"Code":4294967296`}, {`"Code":7`, `"Code":7,"Extra":true`},
		{"lab-pc", "\xff"}, {"start", "other"}, {`"Reply":true`, `"Reply":false`}, {`"Fault":""`, `"Fault":"denied"`},
	} {
		bad := strings.Replace(string(result[4:]), test[0], test[1], 1)
		if _, err := v1.Read(bytes.NewReader(packet(bad))); err == nil {
			t.Errorf("accepted mutation %q", test)
		}
	}
}

func TestCorrelation(t *testing.T) {
	f := phase1.Transcript()
	req, res := f[2], f[3]
	if req.Match(f[5]) || req.Match(req) {
		t.Fatal("swapped response")
	}
	res.Seq++
	if req.Match(res) {
		t.Fatal("stale response")
	}
	res = f[3]
	res.Body = &v1.Empty{}
	res.Fault = "busy"
	if !req.Match(res) {
		t.Fatal("busy reply")
	}
	for _, body := range []any{nil, (*v1.Acquire)(nil), v1.Acquire{}, &v1.Start{}} {
		req.Body = body
		if _, err := v1.Encode(req); err == nil {
			t.Fatal("invalid shape")
		}
	}
}

func FuzzFrame(f *testing.F) {
	for _, m := range phase1.Transcript() {
		b, _ := v1.Encode(m)
		f.Add(b[4:])
	}
	f.Fuzz(func(t *testing.T, p []byte) {
		b := packet(string(p))
		m, err := v1.Read(bytes.NewReader(b))
		if err != nil {
			return
		}
		got, err := v1.Encode(m)
		if err != nil || !bytes.Equal(got, b) {
			t.Fatal("non-unique representation")
		}
	})
}
