package service

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

func TestKeep(t *testing.T) {
	lost, locked := &StepError{Step: StepChannel}, &StepError{Step: StepSignIn}
	crash, refused := &StepError{Step: StepStart, Code: 2}, &StepError{Step: StepConnect}
	type life struct {
		after time.Duration
		err   error
	}
	const day = 24 * time.Hour
	for name, test := range map[string]struct {
		panels []life          // the first one runs already, unless it is a refusal
		away   []time.Duration // from and to, when the desktop or the service is away
		gone   time.Duration   // when the program is removed or replaced
		opens  []bool          // whether each later panel was asked for
		err    error
		ends   time.Duration
	}{
		"quit":                     {panels: []life{{day, nil}}, ends: day},
		"another panel is open":    {panels: []life{{time.Second, nil}}, ends: time.Second},
		"two locks, then quit":     {panels: []life{{time.Hour, lost}, {time.Hour, lost}, {time.Minute, nil}}, away: []time.Duration{time.Hour, 2 * time.Hour, 3*time.Hour + time.Second, 4 * time.Hour}, opens: []bool{false, false}, ends: 4*time.Hour + time.Minute},
		"seems ready at the lock":  {panels: []life{{time.Hour, lost}, {time.Minute, nil}}, away: []time.Duration{time.Hour + time.Millisecond, 2 * time.Hour}, opens: []bool{false}, ends: 2*time.Hour + time.Minute},
		"session switch":           {panels: []life{{time.Hour, lost}, {time.Second, lost}, {time.Second, lost}, {time.Minute, nil}}, opens: []bool{false, false, false}, ends: time.Hour + 5*time.Second + time.Minute},
		"lock right after a start": {panels: []life{{time.Second, locked}, {time.Minute, nil}}, away: []time.Duration{time.Second, time.Hour}, opens: []bool{false}, ends: time.Hour + time.Minute},
		"start fails for a moment": {panels: []life{{0, lost}, {time.Minute, nil}}, opens: []bool{true}, ends: time.Second + time.Minute},
		"start always fails":       {panels: []life{{0, lost}, {0, lost}, {0, lost}, {0, lost}}, opens: []bool{true, true, true}, err: lost, ends: 4 * time.Second},
		"service always refuses":   {panels: []life{{time.Hour, lost}, {-1, refused}, {-1, refused}, {-1, refused}}, opens: []bool{false, false, false}, err: refused, ends: time.Hour + 4*time.Second},
		"service restarts":         {panels: []life{{time.Hour, lost}, {-1, refused}, {time.Minute, nil}}, away: []time.Duration{time.Hour, time.Hour + 10*time.Second}, opens: []bool{false, false}, ends: time.Hour + 11*time.Second + time.Minute},
		"no panel at sign-in":      {panels: []life{{-1, nil}, {time.Minute, nil}}, away: []time.Duration{0, time.Hour}, opens: []bool{false}, ends: time.Hour + time.Minute},
		"removed":                  {panels: []life{{time.Hour, lost}}, gone: time.Hour, ends: time.Hour + time.Second},
		"removed while locked":     {panels: []life{{time.Hour, lost}}, away: []time.Duration{time.Hour, day}, gone: 2 * time.Hour, ends: 2 * time.Hour},
		"crash at the start":       {panels: []life{{time.Second, crash}}, err: crash, ends: time.Second},
		"crash later":              {panels: []life{{time.Hour, crash}}, ends: time.Hour},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				var opens []bool
				lives := test.panels
				next := func() (*Worker, error) {
					if lives[0].after < 0 {
						err := lives[0].err
						lives = lives[1:]
						return nil, err
					}
					return &Worker{}, nil
				}
				away := func() bool {
					now := time.Since(start)
					for span := range slices.Chunk(test.away, 2) {
						if now >= span[0] && now < span[1] {
							return true
						}
					}
					return false
				}
				panel, _ := next()
				err := keep(panel, keeper{
					wait: func(*Worker) error {
						l := lives[0]
						lives = lives[1:]
						time.Sleep(l.after)
						return l.err
					},
					gone: func() bool { return test.gone > 0 && time.Since(start) >= test.gone },
					ready: func() error {
						if away() {
							return ErrHelper
						}
						return nil
					},
					open: func(asked bool) (*Worker, error) {
						if away() {
							t.Error("opened too early")
						}
						opens = append(opens, asked)
						return next()
					},
				})
				if err != nil != (test.err != nil) || test.err != nil && !errors.Is(err, test.err) || !slices.Equal(opens, test.opens) || time.Since(start) != test.ends || len(lives) != 0 {
					t.Fatal(err, opens, time.Since(start), len(lives))
				}
			})
		})
	}
}

func TestWatchFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "program.exe")
	write := func() {
		t.Helper()
		if err := os.WriteFile(path, []byte("synthetic"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write()
	moved, err := watchFile(path)
	if err != nil || moved() {
		t.Fatal("unchanged", err)
	}
	if err = os.Rename(path, path+".previous"); err != nil {
		t.Fatal(err)
	}
	if !moved() {
		t.Fatal("missing")
	}
	write() // what an update does
	if !moved() {
		t.Fatal("replaced")
	}
	if _, err = watchFile(filepath.Join(dir, "absent.exe")); err == nil {
		t.Fatal("watches nothing")
	}
}
