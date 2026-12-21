package host

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestIdleDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		expired := make(chan struct{})
		w := watchIdle(func() { close(expired) })
		defer w.timer.Stop()
		check := func(should bool) {
			t.Helper()
			synctest.Wait()
			select {
			case <-expired:
				if !should {
					t.Fatal("expired while busy")
				}
			default:
				if should {
					t.Fatal("idle lease retained")
				}
			}
		}
		time.Sleep(119 * time.Second)
		w.progress()
		time.Sleep(119 * time.Second)
		check(false)
		finish := w.begin()
		verified := w.begin()
		time.Sleep(2 * idleLimit)
		finish()
		w.progress()
		time.Sleep(2 * idleLimit)
		check(false)
		verified()
		time.Sleep(119 * time.Second)
		check(false)
		time.Sleep(time.Second)
		check(true)
	})
}
