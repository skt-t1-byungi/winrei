package client

import (
	"context"
	"errors"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
)

// A command that has just ended is unknown until the PC has collected its
// output, which takes a few seconds at most.
const outcomeDelay = 5 * time.Second

// Refresh asks a PC about jobs that this Mac last saw running there, and
// records those that ended. It sends nothing else. A receipt names its own
// workspace, so the project folder may be gone. The PC looks only among the
// jobs of this pairing, so one from an earlier pairing becomes unknown.
//
// An error says that the PC gave no answer about its jobs, and ErrOffline that
// it could not be reached. The receipts then stay as they are.
func Refresh(ctx context.Context, store *devices.Store, pc devices.Device, jobs []activity.Entry) error {
	return refresh(ctx, jobs, func(ctx context.Context, caps []string) (channel, error) {
		cfg, err := store.SSHConfig(ctx, pc.ID, pc.Enrollment)
		if err != nil {
			return nil, err
		}
		return sshwire.Dial(ctx, cfg, caps)
	})
}

func refresh(ctx context.Context, jobs []activity.Entry, open func(context.Context, []string) (channel, error)) (err error) {
	defer func() {
		if errors.Is(err, sshwire.ErrConnection) || errors.Is(err, context.DeadlineExceeded) {
			err = errors.Join(devices.ErrOffline, err)
		}
	}()
	conn, err := open(ctx, []string{"foreground", "live"})
	if err != nil {
		return err
	}
	defer conn.Close()
	for _, last := range []bool{false, true} {
		var unclear []activity.Entry
		for _, j := range jobs {
			r, err := ask(ctx, conn, j)
			if err != nil {
				return err
			}
			if r.State == contract.Unknown && !last {
				unclear = append(unclear, j)
			} else if err := learn(j, r); err != nil {
				return err
			}
		}
		if jobs = unclear; len(jobs) == 0 {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(outcomeDelay):
		}
	}
	return nil
}

// ask returns what the PC says about one job, which is unknown if it has no
// record of it. An error is not about the job, such as a pause.
func ask(ctx context.Context, conn channel, j activity.Entry) (r contract.Result, err error) {
	err = conn.Call(ctx, "lookup", &v1.Lookup{Key: keyFor(j), InputID: j.InputID, RunID: j.RunID}, &r)
	switch fault, answered := errors.AsType[sshwire.Fault](err); {
	case answered && fault != "paused" && fault != "denied":
		return uncertain(j), nil
	case err != nil:
		return r, err
	case r.State == contract.Unknown && (r.Reason == "paused" || r.Reason == "denied"):
		return r, sshwire.Fault(r.Reason) // access changed during the lookup
	}
	return r, nil
}

// learn keeps an outcome. Only a receipt that could not be saved is an error.
func learn(j activity.Entry, r contract.Result) error {
	if r.State == contract.Running && valid(r, j) {
		return nil // no news, so nothing to write
	}
	if _, err := recordTo(activity.Learn, j, r, nil); errors.Is(err, ErrReceipt) {
		return err
	}
	return nil
}
