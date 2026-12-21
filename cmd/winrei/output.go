package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/skt-t1-byungi/winrei/internal/client"
	"github.com/skt-t1-byungi/winrei/internal/contract"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

const excerptLimit = 2048

type prefix struct {
	data      []byte
	truncated bool
}

func (p *prefix) Write(b []byte) (int, error) {
	n := min(len(b), excerptLimit-len(p.data))
	p.data = append(p.data, b[:n]...)
	p.truncated = p.truncated || n < len(b)
	return len(b), nil
}

var sensitive = regexp.MustCompile(`(?i)(password|passwd|authorization|bearer[[:space:]]|token|(?:api|access|private)[-_ ]?key|secret|credential|cookie|://[^ /]+:[^ /]+@|[[:alnum:]_/+=-]{36,})`)

func clean(b []byte) string {
	lines := strings.Split(strings.ToValidUTF8(string(b), "�"), "\n")
	multiline := false
	for i, line := range lines {
		if multiline {
			lines[i] = "[redacted]"
			continue
		}
		if sensitive.MatchString(line) {
			// Never print continuation lines of a key block or a YAML/JSON
			// credential whose value may be on a subsequent line.
			key := strings.TrimSpace(line)
			multiline = strings.HasSuffix(key, ":") || strings.HasSuffix(key, "=") || strings.HasSuffix(key, "|") || strings.HasSuffix(key, ">") || strings.Contains(key, "-----BEGIN")
			lines[i] = "[redacted]"
			continue
		}
		lines[i] = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) && r != '\t' || unicode.In(r, unicode.Cf) {
				return -1
			}
			return r
		}, line)
	}
	return strings.Join(lines, "\n")
}

func (c console) fail(code string, e error) int {
	switch {
	case errors.Is(e, devices.ErrNoDevices):
		code = "no-device"
	case errors.Is(e, devices.ErrProtocol), errors.Is(e, client.ErrUnavailable):
		code = "host-unavailable"
	case errors.Is(e, devices.ErrProbeUnknown):
		code = "probe-unknown"
	case errors.Is(e, devices.ErrCheckRequired):
		code = "check-required"
	case errors.Is(e, devices.ErrPaused):
		code = "paused"
	case errors.Is(e, devices.ErrIdentity):
		code = "identity-changed"
	case errors.Is(e, devices.ErrAmbiguous):
		code = "ambiguous"
	case errors.Is(e, devices.ErrOffline):
		code = "offline"
	case errors.Is(e, devices.ErrDenied):
		code = "denied"
	case errors.Is(e, client.ErrDesktop):
		code = "desktop-unavailable"
	case errors.Is(e, client.ErrScope):
		code = "wrong-scope"
	case errors.Is(e, client.ErrReplace):
		code = "unsafe-replacement"
	}
	message := clean([]byte(e.Error()))
	if c.json {
		json.NewEncoder(c.out).Encode(map[string]string{"error": code, "message": message})
	} else {
		fmt.Fprintf(c.err, "winrei [%s] %s\n", code, message)
	}
	if code == "usage" {
		return 2
	}
	return 1
}

func (c console) value(v any, e error) int {
	if e != nil {
		return c.fail("operation", e)
	}
	if text, ok := v.(string); ok && !c.json {
		fmt.Fprintln(c.out, text)
		return 0
	}
	enc := json.NewEncoder(c.out)
	if !c.json {
		enc.SetIndent("", "  ")
	}
	if err := enc.Encode(v); err != nil {
		return 1
	}
	return 0
}

func (c console) receipt(o client.Outcome, e error) int {
	r := o.Result
	var conflict *workspace.Conflict
	if errors.As(e, &conflict) {
		if c.json {
			c.value(map[string]string{"state": "conflict", "request": r.RequestID, "path": conflict.Path}, nil)
		} else {
			fmt.Fprintf(c.err, "winrei [conflict] %q · inspect with winrei conflict %s\n", conflict.Path, r.RequestID)
		}
		return 1
	}
	if r.State == "" || e != nil && r.State == contract.TransferFailed && r.Reason == "" {
		code := "operation"
		if r.State != "" {
			code = string(r.State)
		}
		if e == nil {
			e = errors.New("missing outcome")
		}
		return c.fail(code, e)
	}
	status := map[string]any{"state": r.State, "request": r.RequestID, "device": r.DeviceID, "workspace": r.WorkspaceID}
	if r.RunID != "" {
		status["run"] = r.RunID
	}
	if o.Arch != "" {
		status["arch"] = o.Arch
	}
	if o.RequestedArch != "" {
		status["requestedArch"] = o.RequestedArch
	}
	if r.VerifiedInputID != "" {
		status["input"] = r.VerifiedInputID
	}
	status["sent"], status["deleted"] = o.Sent, o.Deleted
	code := 1
	summary := fmt.Sprintf("%s · %s · request %s", r.DeviceID, r.State, r.RequestID)
	if o.Arch != "" {
		summary += " · host " + o.Arch
	}
	if o.RequestedArch != "" {
		summary += " · requested " + o.RequestedArch
	}
	if r.RunID != "" {
		summary += " · run " + r.RunID
	}
	if r.State == client.Running {
		code = 0
	}
	if x := r.Exit; x != nil {
		code = int(x.Code)
		if code > 255 {
			code = 1
		}
		status["exitCode"], status["elapsedMs"] = x.Code, x.Elapsed.Milliseconds()
		summary += fmt.Sprintf(" · exit %d · %s", x.Code, x.Elapsed)
		if x.LogRef != "" {
			status["logRef"] = x.LogRef
			summary += " · winrei logs " + r.RunID
		}
		for _, s := range []struct {
			name   string
			stream contract.Stream
		}{{"stdout", x.Stdout}, {"stderr", x.Stderr}} {
			b := s.stream.Bytes
			trunc := s.stream.Truncated || !c.raw && len(b) > excerptLimit
			if c.raw {
				dst := c.out
				if s.name == "stderr" {
					dst = c.err
				}
				if _, err := dst.Write(b); err != nil {
					return 1
				}
			} else {
				text := clean(b[:min(len(b), excerptLimit)])
				status[s.name] = text
				if !c.json && text != "" {
					dst := c.out
					if s.name == "stderr" {
						dst = c.err
					}
					fmt.Fprintln(dst, strings.TrimSuffix(text, "\n"))
				}
			}
			if trunc {
				status[s.name+"Truncated"] = true
				summary += " · " + s.name + " truncated"
			}
			if s.stream.Incomplete {
				status[s.name+"Incomplete"] = true
				summary += " · " + s.name + " incomplete"
				if code == 0 {
					code = 1
				}
			}
		}
	}
	if r.Reason != "" {
		reason := clean([]byte(r.Reason))
		status["reason"] = reason
		summary += " · " + reason
	}
	if e != nil {
		code = 1
		if !errors.Is(e, client.ErrUnknown) || errors.Is(e, client.ErrReceipt) {
			status["warning"] = "receipt or cleanup incomplete; do not resubmit"
			summary += " · receipt or cleanup incomplete; do not resubmit"
		}
	}
	if c.json {
		if c.value(status, nil) != 0 {
			return 1
		}
	} else if !c.raw || r.Exit == nil || strings.Contains(summary, "incomplete") || strings.Contains(summary, "truncated") {
		fmt.Fprintln(c.err, summary)
	}
	return code
}
