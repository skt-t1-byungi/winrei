package host

import (
	"context"
	"errors"
	"testing"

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
	if !errors.Is(err, access.ErrDenied) || denied.State != contract.Denied || denied.Exit != nil {
		t.Fatal(denied.State, err)
	}
}
