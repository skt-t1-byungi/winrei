package macui

import (
	"context"
	"errors"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/devices"
)

// Nobody waits for a job in the background, so the app asks its PC whether it
// has ended. A short gap in the network gets a few tries. After that the PC is
// left alone until it was heard from again or somebody opens the menu.
const (
	askEvery = time.Minute
	askLimit = 30 * time.Second
	askTries = 3
)

// miss counts the questions in a row that a PC left open.
type miss struct {
	tries int
	last  time.Time
}

// watch runs beside the window until ctx ends. After each round, show gets the
// PCs that the app has given up on, and when.
func (a *app) watch(ctx context.Context, look <-chan struct{}, show func(silent map[string]time.Time)) {
	misses := map[string]miss{}
	for {
		a.askAll(ctx, misses)
		if ctx.Err() != nil {
			return
		}
		silent := map[string]time.Time{}
		for id, m := range misses {
			if m.tries >= askTries {
				silent[id] = m.last
			}
		}
		show(silent)
		select {
		case <-ctx.Done():
			return
		case <-time.After(askEvery):
		case <-look:
			for id, m := range misses {
				m.tries = min(m.tries, askTries-1)
				misses[id] = m
			}
		}
	}
}

func (a *app) askAll(ctx context.Context, misses map[string]miss) {
	d, err := a.load()
	if err != nil {
		return // the window says so
	}
	for _, pc := range d.pcs {
		var running []activity.Entry
		for _, j := range d.jobs {
			if j.DeviceID == pc.ID && j.State == "running" {
				running = append(running, j)
			}
		}
		m := misses[pc.ID]
		if d.heard(pc.ID).After(m.last) {
			m = miss{}
		}
		if pc.State != "ready" || len(running) == 0 || m.tries >= askTries {
			continue
		}
		limited, cancel := context.WithTimeout(ctx, askLimit)
		err := a.ask(limited, pc, running)
		cancel()
		switch {
		case err == nil:
			delete(misses, pc.ID)
			continue
		case errors.Is(err, devices.ErrOffline):
			m.tries++
		default: // it answered, for example that it is paused
			m.tries = askTries
		}
		m.last = time.Now()
		misses[pc.ID] = m
	}
}
