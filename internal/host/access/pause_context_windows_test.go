package access

import (
	"context"
	"github.com/skt-t1-byungi/winrei/internal/host/local"
	"path/filepath"
	"testing"
	"time"
)

func TestPausedAfterLostPanel(t *testing.T) {
	p := Policy{Dir: t.TempDir()}
	if p.Initialize() != nil || p.Pause(true) != nil {
		t.Fatal("fixture")
	}
	lock, err := local.Lock(filepath.Join(p.Dir, "access.lock"), false)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	entered := make(chan struct{})
	done := make(chan error, 1)
	go func() { close(entered); done <- p.PauseContext(ctx, false) }()
	<-entered
	select {
	case <-done:
		t.Fatal("resume did not serialize")
	case <-time.After(20 * time.Millisecond):
	}
	cancel()
	lock.Close()
	select {
	case err := <-done:
		if err != ErrDenied {
			t.Fatal("late resume", err)
		}
	case <-time.After(time.Second):
		t.Fatal("resume blocked")
	}
	if state, err := p.Snapshot(); err != nil || !state.Paused {
		t.Fatal("lost pause")
	}
}
