package main

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/skt-t1-byungi/winrei/internal/client"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"golang.org/x/text/width"
)

// progress shows on one line of the terminal what Run waits for. Call stop
// before anything else is written. It takes the line away again.
func (c *console) progress(cli *client.Client) (stop func()) {
	if c.json || c.width() == 0 {
		return func() {}
	}
	steps, done := make(chan string, 8), make(chan struct{})
	cli.Progress = func(d devices.Device, s client.Step) { steps <- fmt.Sprintf("winrei: %s · %s", title(d), s) }
	go func() {
		defer close(done)
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		var step string
		var since time.Time
		for {
			select {
			case s, ok := <-steps:
				if !ok {
					if step != "" {
						fmt.Fprint(c.err, "\r\x1b[K")
					}
					return
				}
				step, since = s, time.Now()
			case <-tick.C:
			}
			if step == "" {
				continue
			}
			line := step
			if d := time.Since(since); d >= time.Second {
				line += " · " + took(d.Truncate(time.Second))
			}
			// A line that wraps could not be erased.
			fmt.Fprint(c.err, "\r"+fit(line, c.width()-1)+"\x1b[K")
		}
	}()
	return func() { close(steps); <-done }
}

func took(d time.Duration) string {
	switch s := int(d.Round(time.Second).Seconds()); {
	case s >= 3600:
		return fmt.Sprintf("%d h %d min", s/3600, s%3600/60)
	case s >= 60:
		return fmt.Sprintf("%d min %d s", s/60, s%60)
	case s >= 10 || d == d.Truncate(time.Second):
		return fmt.Sprintf("%d s", s)
	}
	return fmt.Sprintf("%.1f s", d.Seconds())
}

func runeColumns(r rune) int {
	if unicode.Is(unicode.Mn, r) || r >= 0x1160 && r <= 0x11ff { // vowels and endings of split Hangul
		return 0
	}
	switch width.LookupRune(r).Kind() {
	case width.EastAsianWide, width.EastAsianFullwidth:
		return 2
	}
	return 1
}

func columns(s string) (n int) {
	for _, r := range s {
		n += runeColumns(r)
	}
	return n
}

func fit(s string, limit int) string {
	n := 0
	for i, r := range s {
		if n += runeColumns(r); n > limit {
			return s[:i]
		}
	}
	return s
}

func pad(s string, to int) string { return s + strings.Repeat(" ", max(0, to-columns(s))) }
