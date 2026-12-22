package main

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/devices"
)

func TestCompare(t *testing.T) {
	type tty struct {
		io.Reader
		io.Writer
	}
	for answer, want := range map[string]error{"yes\n": nil, " Y \n": nil, "no\n": devices.ErrCheck, "\n": devices.ErrCheck, "": devices.ErrCheck, "012345\n": devices.ErrCheck, "yes no\n": devices.ErrCheck} {
		var out bytes.Buffer
		if err := compare(t.Context(), tty{strings.NewReader(answer), &out}, "Mac ABCD", "KMR-TWX"); err != want || !strings.Contains(out.String(), "KMR-TWX") || !strings.Contains(out.String(), "Mac ABCD") {
			t.Errorf("%q: %v", answer, err)
		}
	}
	silent, w := io.Pipe()
	defer w.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := compare(ctx, tty{silent, io.Discard}, "Mac ABCD", "KMR-TWX"); err != context.Canceled {
		t.Fatal(err)
	}
}
