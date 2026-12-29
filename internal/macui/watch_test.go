package macui

import (
	"context"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/devices"
)

// watched runs an app in English beside one PC with one job in the background.
type watched struct {
	*app
	mu    sync.Mutex
	saved snapshot                    // what is on disk
	reply func(*activity.Entry) error // what the PC does when it is asked
	asked int
	look  chan struct{}
}

func watch(t *testing.T, state string, reply func(*activity.Entry) error) *watched {
	now := time.Now()
	w := &watched{reply: reply, look: make(chan struct{}, 1), saved: snapshot{defaultID: "pc",
		pcs:  []devices.Device{{ID: "pc", State: state, Checked: now.Add(-time.Hour)}},
		jobs: []activity.Entry{{DeviceID: "pc", RequestID: "job", Background: true, State: "running", Updated: now.Add(-time.Hour)}}}}
	w.app = newApp(false, w.saved)
	w.load = func() (snapshot, error) {
		w.mu.Lock()
		defer w.mu.Unlock()
		d := w.saved
		d.jobs = slices.Clone(d.jobs)
		return d, nil
	}
	w.ask = func(_ context.Context, pc devices.Device, jobs []activity.Entry) error {
		w.mu.Lock()
		defer w.mu.Unlock()
		w.asked++
		if pc.ID != "pc" || len(jobs) == 0 {
			t.Error("asked for nothing", pc, jobs)
		}
		return w.reply(&w.saved.jobs[len(w.saved.jobs)-1])
	}
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.watch(ctx, w.look, func(silent map[string]time.Time) {
			w.mu.Lock()
			w.silent = silent
			w.mu.Unlock()
			w.reload()
		})
	}()
	t.Cleanup(func() { stop(); <-done })
	synctest.Wait()
	return w
}

// reload is what the window does every few seconds.
func (w *watched) reload() {
	d, _ := w.load()
	w.mu.Lock()
	defer w.mu.Unlock()
	w.refresh(d)
}

// after lets time pass and returns the state of the icon and of the job, and
// how often the PC was asked so far.
func (w *watched) after(d time.Duration) (glyph, job string, asked int) {
	time.Sleep(d)
	synctest.Wait()
	w.mu.Lock()
	defer w.mu.Unlock()
	data := w.data.Peek()
	glyph, _ = w.glyph(data)
	job, _ = w.jobState(data.jobs[len(data.jobs)-1])
	return glyph, job, w.asked
}

func (w *watched) expect(t *testing.T, d time.Duration, glyph, job string, asked int) {
	t.Helper()
	if g, j, n := w.after(d); g != glyph || j != job || n != asked {
		t.Fatalf("icon %s, job %s, asked %d. Want %s, %s, %d", g, j, n, glyph, job, asked)
	}
}

func running(*activity.Entry) error { return nil }

func offline(*activity.Entry) error { return devices.ErrOffline }

func TestEndedJobStopsRunning(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := watch(t, "ready", running)
		w.expect(t, 0, "running", "running", 1)
		w.expect(t, 2*askEvery, "running", "running", 3)
		w.mu.Lock()
		w.reply = func(j *activity.Entry) error {
			j.State, j.ExitCode = "exited", new(uint32)
			return nil
		}
		w.mu.Unlock()
		w.expect(t, askEvery, "normal", "succeeded", 4)
		w.expect(t, time.Hour, "normal", "succeeded", 4) // nothing left to ask
	})
}

func TestForgottenJobIsUnknown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := watch(t, "ready", func(j *activity.Entry) error { j.State = "unknown"; return nil })
		w.expect(t, time.Hour, "normal", "unknown-outcome", 1)
	})
}

func TestSilentPCIsLeftAlone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := watch(t, "ready", offline)
		w.expect(t, 0, "running", "running", 1) // maybe only a short gap
		w.expect(t, 2*askEvery, "normal", "unknown-outcome", 3)
		w.expect(t, 24*time.Hour, "normal", "unknown-outcome", 3)
		if d, _ := w.load(); d.jobs[0].State != "running" {
			t.Fatal("made up an outcome", d.jobs[0])
		}
		w.look <- struct{}{} // the menu opens
		w.expect(t, time.Hour, "normal", "unknown-outcome", 4)
		w.mu.Lock()
		w.reply = running
		w.mu.Unlock()
		w.look <- struct{}{}
		w.expect(t, 0, "running", "running", 5)
	})
}

// A new command shows that the PC is back.
func TestNewsFromASilentPC(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := watch(t, "ready", offline)
		w.expect(t, time.Hour, "normal", "unknown-outcome", 3)
		w.mu.Lock()
		w.reply = running
		w.saved.jobs = append([]activity.Entry{{DeviceID: "pc", RequestID: "new", State: "running", Updated: time.Now()}}, w.saved.jobs...)
		w.mu.Unlock()
		w.reload()
		w.expect(t, 0, "running", "running", 3) // before the next question
		w.expect(t, askEvery, "running", "running", 4)
	})
}

func TestPausedPCIsNotAsked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := watch(t, "ready", func(*activity.Entry) error { return devices.ErrPaused })
		w.expect(t, 0, "normal", "unknown-outcome", 1)
		w.expect(t, time.Hour, "normal", "unknown-outcome", 1)
	})
	for state, glyph := range map[string]string{"paused": "paused", "offline": "offline", "unknown": "attention"} {
		synctest.Test(t, func(t *testing.T) {
			w := watch(t, state, running)
			w.expect(t, time.Hour, glyph, "unknown-outcome", 0)
		})
	}
}

func TestJobOfARemovedPC(t *testing.T) {
	a := newApp(false, snapshot{jobs: []activity.Entry{{DeviceID: "gone", RequestID: "job", State: "running"}}})
	if glyph, _ := a.glyph(a.data.Peek()); glyph == "running" {
		t.Fatal("nobody can ask about this job")
	}
}
