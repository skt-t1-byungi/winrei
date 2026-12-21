package host

import (
	"sync"
	"time"
)

// Count only time spent waiting for peer input or output. Reading the
// complete local journal or verifying a large upload can take longer than
// 120s. The absolute connection lifetime remains in force during local work.
type idleWatch struct {
	mu       sync.Mutex
	timer    *time.Timer
	deadline time.Time
	work     int
}

func watchIdle(expire func()) *idleWatch {
	w := &idleWatch{deadline: time.Now().Add(idleLimit)}
	w.timer = time.AfterFunc(idleLimit, func() {
		w.mu.Lock()
		due := w.work == 0 && !time.Now().Before(w.deadline)
		w.mu.Unlock()
		if due {
			expire()
		}
	})
	return w
}
func (w *idleWatch) begin() func() {
	w.mu.Lock()
	w.work++
	w.timer.Stop()
	w.mu.Unlock()
	return func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		w.work--
		w.refresh()
	}
}
func (w *idleWatch) progress() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.refresh()
}
func (w *idleWatch) refresh() {
	if w.work == 0 {
		w.deadline = time.Now().Add(idleLimit)
		w.timer.Reset(idleLimit)
	}
}
