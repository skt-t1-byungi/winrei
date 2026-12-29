package service

import (
	"context"
	"errors"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

// Keep opens the panel again after Windows has ended its channel: when the PC
// was locked, the session changed or the service restarted. It returns when
// the user quits the panel or opens another one.
//
// Only the launcher can do this. The service can't start a program in a
// session, the command worker must never get the window with the code, and the
// service refuses a request from the panel, because it runs in a job. The
// launcher has already passed the checks of a manual start and passes them
// again for every panel. It also holds the exact process, so it can tell a
// lost channel from Quit.
//
// again are the arguments of a panel that nobody has just asked for.
func Keep(ready func() error, worker, panel *Worker, first []string, again ...string) error {
	replaced, err := watchImage()
	if err != nil {
		return At(StepStart, err)
	}
	return keep(panel, keeper{
		wait: func(p *Worker) error {
			defer p.Peer.Close()
			return p.Early(context.Background())
		},
		gone: func() bool {
			present, err := Present()
			return err == nil && !present || replaced()
		},
		ready: func() error {
			if err := ready(); err != nil {
				return err
			}
			broker, err := PinService()
			if err != nil {
				return err
			}
			return broker.Close()
		},
		open: func(asked bool) (*Worker, error) {
			broker, err := PinService()
			if err != nil {
				return nil, At(StepConnect, err)
			}
			defer broker.Close()
			if worker == nil || !LivePeer(worker.Peer) {
				if worker, err = launch(context.Background(), broker, WorkerMode); err != nil {
					return nil, err
				}
			}
			if asked {
				return launch(context.Background(), broker, PanelMode, first...)
			}
			return launch(context.Background(), broker, PanelMode, again...)
		},
	})
}

// watchImage reports whether an update or a removal has moved this program.
// The service then refuses its launches, and the file can't be deleted while
// it runs.
func watchImage() (func() bool, error) {
	path, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return watchFile(path)
}

func watchFile(path string) (func() bool, error) {
	id := func() (id [3]uint32, err error) {
		f, err := os.Open(path)
		if err != nil {
			return id, err
		}
		defer f.Close()
		var info windows.ByHandleFileInformation
		err = windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &info)
		return [3]uint32{info.VolumeSerialNumber, info.FileIndexHigh, info.FileIndexLow}, err
	}
	mine, err := id()
	return func() bool {
		now, err := id()
		return errors.Is(err, os.ErrNotExist) || err == nil && now != mine
	}, err
}

type keeper struct {
	wait  func(*Worker) error
	gone  func() bool // this program should end
	ready func() error
	open  func(asked bool) (*Worker, error)
}

// tries bounds panels that fail right after another although nothing is in
// their way.
const tries = 3

func keep(panel *Worker, k keeper) (err error) {
	asked := true // the user has just opened the panel and expects its window
	for failed := 0; ; {
		since := time.Now()
		if panel != nil {
			if err = k.wait(panel); err == nil {
				return nil
			}
			e, _ := errors.AsType[*StepError](err)
			switch early := time.Since(since) < EarlyWindow; {
			case e != nil && (e.Step == StepChannel || e.Step == StepSignIn):
				if !early {
					asked, failed = false, 0
				}
			case early:
				return err
			default:
				return nil // nobody waits for this message any more
			}
		}
		for {
			// The desktop can look ready for a moment after a lock.
			time.Sleep(time.Second)
			if k.gone() {
				return nil
			}
			if k.ready() == nil {
				break
			}
			asked, failed = false, 0
		}
		if failed++; failed > tries {
			return err
		}
		panel, err = k.open(asked)
	}
}
