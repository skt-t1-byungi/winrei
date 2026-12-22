package devices

import (
	"context"
	"os/exec"
	"strings"
	"time"
	"unicode"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
)

// sendName tells the approved PC what the user calls this Mac, so its list is
// readable. Only the pinned, authenticated connection may carry the name. It
// is a hint: without it the PC keeps showing the generated one.
func sendName(ctx context.Context, cfg sshwire.Config) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/usr/sbin/scutil", "--get", "ComputerName").Output()
	name := displayName(string(out))
	if err != nil || !v1.ValidName(name) {
		return
	}
	sendLabel(ctx, cfg, name)
}

func sendLabel(ctx context.Context, cfg sshwire.Config, name string) error {
	c, err := sshwire.Dial(ctx, cfg, []string{"label"})
	if err != nil {
		return err
	}
	defer c.Close()
	return c.Call(ctx, "label", &v1.Label{Name: name}, &v1.Empty{})
}

func displayName(s string) string {
	s = strings.Join(strings.Fields(strings.ToValidUTF8(s, "")), " ")
	s = strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, s)
	if r := []rune(s); len(r) > 64 {
		s = string(r[:64])
	}
	return strings.TrimSpace(s)
}
