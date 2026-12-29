package devices

import (
	"context"
	"os/exec"
	"strings"
	"time"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
)

// exchangeNames asks what the PC calls itself. After pairing it first tells the
// PC what the user calls this Mac. Only the pinned, authenticated connection
// may carry either name. Both are hints for people, so a failure is not told.
func exchangeNames(ctx context.Context, cfg sshwire.Config, introduce bool) string {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var mac string
	if introduce {
		out, _ := exec.CommandContext(ctx, "/usr/sbin/scutil", "--get", "ComputerName").Output()
		mac = displayName(string(out))
	}
	return callNames(ctx, cfg, mac)
}

func callNames(ctx context.Context, cfg sshwire.Config, mac string) string {
	var capabilities []string
	if v1.ValidName(mac) {
		capabilities = []string{"label"}
	}
	c, err := sshwire.Dial(ctx, cfg, append(capabilities, "name"))
	ask := err == nil
	if err == sshwire.Fault("unsupported") && capabilities != nil {
		c, err = sshwire.Dial(ctx, cfg, capabilities)
	}
	if err != nil {
		return ""
	}
	defer c.Close()
	if capabilities != nil && c.Call(ctx, "label", &v1.Label{Name: mac}, &v1.Empty{}) != nil {
		return ""
	}
	var pc v1.Label
	if ask {
		_ = c.Call(ctx, "name", &v1.Empty{}, &pc)
	}
	return pc.Name
}

func displayName(s string) string {
	s = strings.Join(strings.Fields(strings.ToValidUTF8(s, "")), " ")
	s = strings.Map(func(r rune) rune {
		if !v1.Visible(r) {
			return -1
		}
		return r
	}, s)
	if r := []rune(s); len(r) > 64 {
		s = string(r[:64])
	}
	return strings.TrimSpace(s)
}
