package host

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
)

func TestForegroundSession(t *testing.T) {
	h, who, r, in := fixture(t, "exit-7")
	forged := who
	forged.Generation = ""
	if _, err := h.Bind(forged); !errors.Is(err, access.ErrDenied) {
		t.Fatal(err)
	}
	s, err := h.Bind(who)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	before, err := s.Foreground(ctx, r, in)
	if !errors.Is(err, context.Canceled) || before.Validate(r) != nil || before.State != contract.TransportFailed {
		t.Fatal(before.State, err)
	}
	result, err := s.Foreground(t.Context(), r, in)
	if err != nil || result.Validate(r) != nil || result.Exit == nil || result.Exit.Code != 7 {
		t.Fatal(result.State, err)
	}
	if _, err = s.Foreground(t.Context(), r, in); !errors.Is(err, ErrLookup) {
		t.Fatal(err)
	}
	if err = h.Policy.Revoke(who.Mac); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Lookup(r.Key); !errors.Is(err, access.ErrDenied) {
		t.Fatal(err)
	}
}

func TestObserverDisconnectAndRevocation(t *testing.T) {
	h, who, r, in := fixture(t, "wait")
	s, err := h.Bind(who)
	if err != nil {
		t.Fatal(err)
	}
	j, ack, err := h.Start(who, r, in, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		select {
		case <-j.Done():
		default:
			j.child.StopFamily()
			<-j.Done()
		}
	})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	lost, err := s.observe(ctx, j, ack)
	if !errors.Is(err, context.Canceled) || lost.Validate(r) != nil || lost.State != contract.Unknown || lost.RunID != j.ID() {
		t.Fatal(lost.State, err)
	}
	other, err := h.Bind(who)
	if err != nil {
		t.Fatal(err)
	}
	found, err := other.Lookup(r.Key)
	if err != nil || found.RunID != lost.RunID || found.State != contract.Unknown {
		t.Fatal(err)
	}
	if err = h.Cancel(who, r.Key, j.ID(), true); err != nil {
		t.Fatal(err)
	}
	if err = h.Policy.Revoke(who.Mac); err != nil {
		t.Fatal(err)
	}
	denied, err := s.observe(t.Context(), j, ack)
	if !errors.Is(err, access.ErrDenied) || denied.State != contract.Unknown || denied.Validate(r) != nil || denied.Exit != nil || denied.RunID != j.ID() || denied.VerifiedInputID != ack.VerifiedInputID {
		t.Fatal(denied.State, err)
	}
}

func TestForegroundReturnsWhileDescendantHoldsLease(t *testing.T) {
	h, who, r, in := fixture(t, "spawn")
	s, err := h.Bind(who)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	out, err := s.Foreground(ctx, r, in)
	_, live, lookupErr := h.Lookup(who, r.Key)
	if live != nil {
		defer live.Wait()
		defer os.WriteFile(filepath.Join(h.base(who, r.Key), "work", r.Dir, "release"), nil, 0600)
	}
	if err != nil || out.Exit == nil || out.Exit.Code != 0 || lookupErr != nil || live == nil {
		t.Fatal(out.State, err, lookupErr)
	}
	r.RequestID = "next"
	if _, err = s.Foreground(ctx, r, in); !errors.Is(err, ErrBusy) {
		t.Fatal("descendant lease", err)
	}
}

func TestPauseAfterDispatch(t *testing.T) {
	h, who, r, in := fixture(t, "exit-7")
	s, err := h.Bind(who)
	if err != nil {
		t.Fatal(err)
	}
	j, ack, err := h.Start(who, r, in, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if result, err := j.Wait(); err != nil || result.Exit == nil || len(result.Exit.Stderr.Bytes) == 0 {
		t.Fatal("test command did not return output", err)
	}
	if err := h.Policy.Pause(true); err != nil {
		t.Fatal(err)
	}
	out, err := s.observe(t.Context(), j, ack)
	if !errors.Is(err, access.ErrDenied) || out.Validate(r) != nil || out.State != contract.Unknown || out.RunID != j.ID() || out.VerifiedInputID != r.InputID || out.Exit != nil {
		t.Fatal("post-dispatch", out.State, err)
	}
	if _, err = s.Lookup(r.Key); !errors.Is(err, access.ErrDenied) {
		t.Fatal("paused lookup", err)
	}
	if _, err = h.Logs(who, r.Key, j.ID()); !errors.Is(err, access.ErrDenied) {
		t.Fatal("paused logs", err)
	}
	next := r
	next.RequestID = "during-pause"
	denied, err := s.Foreground(t.Context(), next, in)
	if !errors.Is(err, access.ErrDenied) || denied.Validate(next) != nil || denied.State != contract.Denied || denied.RunID != "" || denied.VerifiedInputID != "" || denied.Exit != nil {
		t.Fatal("before dispatch", denied.State, err)
	}
	if err = h.Policy.Pause(false); err != nil {
		t.Fatal(err)
	}
	got, err := s.Lookup(r.Key)
	if err != nil || got.RunID != j.ID() || got.Exit == nil || got.Exit.Code != 7 {
		t.Fatal("lost original result", got.State, err)
	}
	if _, err = s.Foreground(t.Context(), r, in); !errors.Is(err, ErrLookup) {
		t.Fatal("replay", err)
	}
}
