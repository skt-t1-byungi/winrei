//go:build unix

package client

import (
	"context"
	"errors"
	"os"
	"testing"
	"testing/synctest"

	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
)

// background starts jobs that nobody waits for. Asking about them must work
// without their project folder, so it is gone afterwards.
func background(t *testing.T, n int) (pc *scriptedPC, jobs []activity.Entry, refreshAll func() error) {
	t.Helper()
	c, pc := scripted(t)
	for range n {
		if _, err := c.Run(t.Context(), Options{Program: "app", Dir: ".", Background: true}); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.RemoveAll(c.Root); err != nil {
		t.Fatal(err)
	}
	return pc, receipts(t), func() error {
		return refresh(t.Context(), receipts(t), func(ctx context.Context, caps []string) (channel, error) {
			return pc.open(ctx, contract.Key{DeviceID: "lab"}, caps)
		})
	}
}

func receipts(t *testing.T) []activity.Entry {
	t.Helper()
	list, err := activity.Recent()
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func TestRefreshRecordsWhatEnded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		pc, before, refreshAll := background(t, 3)
		pc.opens, pc.closes = 0, 0
		ended := before[1].RequestID
		pc.answer = func(l v1.Lookup) (contract.Result, error) {
			r := contract.Result{Key: l.Key, VerifiedInputID: l.InputID, RunID: l.RunID, State: contract.Running}
			if l.Key.RequestID == ended {
				r.State, r.Exit = contract.Exited, &contract.Exit{Code: 3}
			}
			return r, nil
		}
		if err := refreshAll(); err != nil || pc.opens != 1 {
			t.Fatal(err, pc.opens)
		}
		for i, j := range receipts(t) {
			// Nobody saw when it ended, so it keeps its time and its place.
			if j.RequestID != before[i].RequestID || !j.Updated.Equal(before[i].Updated) {
				t.Error("moved", i, j)
			}
			if j.RequestID == ended && (j.State != "exited" || j.ExitCode == nil || *j.ExitCode != 3) || j.RequestID != ended && j.State != "running" {
				t.Error(j.State, j.ExitCode)
			}
		}
	})
}

func TestRefreshNeverInventsAnOutcome(t *testing.T) {
	exited := contract.Result{State: contract.Exited, Exit: &contract.Exit{}}
	unknown := func(reason string) contract.Result { return contract.Result{State: contract.Unknown, Reason: reason} }
	for name, tc := range map[string]struct {
		replies []contract.Result // one for each time that it asks
		fault   error             // instead of any reply
		want    string
		err     error
	}{
		"just ended":     {replies: []contract.Result{unknown("unknown"), exited}, want: "exited"},
		"lost by the PC": {replies: []contract.Result{unknown("unknown"), unknown("unknown")}, want: "unknown"},
		"no record":      {fault: sshwire.Fault("not-found"), want: "unknown"},
		"another run":    {fault: sshwire.Fault("stale"), want: "unknown"},
		"paused":         {fault: sshwire.Fault("paused"), want: "running", err: sshwire.Fault("paused")},
		"paused now":     {replies: []contract.Result{unknown("paused")}, want: "running", err: sshwire.Fault("paused")},
		"denied":         {fault: sshwire.Fault("denied"), want: "running", err: sshwire.Fault("denied")},
		"line lost":      {fault: sshwire.ErrConnection, want: "running", err: devices.ErrOffline},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				pc, _, refreshAll := background(t, 1)
				asked := 0
				pc.answer = func(l v1.Lookup) (contract.Result, error) {
					if asked++; tc.fault != nil {
						return contract.Result{}, tc.fault
					}
					r := tc.replies[asked-1]
					r.Key, r.VerifiedInputID, r.RunID = l.Key, l.InputID, l.RunID
					return r, nil
				}
				if err := refreshAll(); !errors.Is(err, tc.err) {
					t.Fatal(err)
				}
				j := receipts(t)[0]
				if j.State != tc.want || (j.ExitCode != nil) != (tc.want == "exited") {
					t.Fatal(j.State, j.ExitCode)
				}
			})
		})
	}
}

func TestRefreshOffline(t *testing.T) {
	_, before, _ := background(t, 1)
	for _, cause := range []error{sshwire.ErrConnection, context.DeadlineExceeded} {
		err := refresh(t.Context(), before, func(context.Context, []string) (channel, error) { return nil, cause })
		if !errors.Is(err, devices.ErrOffline) {
			t.Fatal(err)
		}
	}
	if j := receipts(t)[0]; j.State != "running" || !j.Updated.Equal(before[0].Updated) {
		t.Fatal(j)
	}
}

// The CLI alone must not leave such a job running either.
func TestStatusOfAForgottenRun(t *testing.T) {
	c, pc := scripted(t)
	o, err := c.Run(t.Context(), Options{Program: "app", Dir: ".", Background: true})
	if err != nil {
		t.Fatal(err)
	}
	pc.missing = true
	r, err := c.Status(t.Context(), o.RequestID)
	if j := receipts(t)[0]; !errors.Is(err, ErrUnknown) || r.State != contract.Unknown || j.State != "unknown" || j.ExitCode != nil {
		t.Fatal(r, err, j)
	}
}
