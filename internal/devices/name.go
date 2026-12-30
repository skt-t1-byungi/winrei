package devices

import (
	"context"
	"os/exec"
	"slices"
	"strings"
	"time"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
)

// exchangeNames asks what the PC calls itself and its account. After pairing it
// first tells the PC what the user calls this Mac. Only the pinned, authenticated
// connection may carry them. All are hints for people, so a failure is not told.
func exchangeNames(ctx context.Context, cfg sshwire.Config, introduce bool) (string, v1.Account) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var mac string
	if introduce {
		out, _ := exec.CommandContext(ctx, "/usr/sbin/scutil", "--get", "ComputerName").Output()
		mac = displayName(string(out))
	}
	return callNames(ctx, cfg, mac)
}

func callNames(ctx context.Context, cfg sshwire.Config, mac string) (pc string, login v1.Account) {
	ops := []string{"name", "account"} // the newest last
	if v1.ValidName(mac) {
		ops = slices.Insert(ops, 0, "label")
	}
	c, err := sshwire.Dial(ctx, cfg, ops)
	for err == sshwire.Fault("unsupported") && len(ops) > 1 {
		ops = ops[:len(ops)-1] // an older Host
		c, err = sshwire.Dial(ctx, cfg, ops)
	}
	if err != nil {
		return "", login
	}
	defer c.Close()
	var name v1.Label
	for _, op := range ops {
		switch op {
		case "label":
			_ = c.Call(ctx, op, &v1.Label{Name: mac}, &v1.Empty{})
		case "name":
			_ = c.Call(ctx, op, &v1.Empty{}, &name)
		case "account":
			_ = c.Call(ctx, op, &v1.Empty{}, &login)
		}
	}
	return name.Name, login
}

// OpenSignInOptions shows the page for the Windows password on the screen of
// the PC. WinRei never sees the password.
func (s *Store) OpenSignInOptions(ctx context.Context, d Device) error {
	cfg, err := s.SSHConfig(ctx, d.ID, d.Enrollment)
	if err != nil {
		return err
	}
	return openSignInOptions(ctx, cfg)
}

func openSignInOptions(ctx context.Context, cfg sshwire.Config) error {
	c, err := sshwire.Dial(ctx, cfg, []string{"account"})
	if err == nil {
		defer c.Close()
		err = c.Call(ctx, "signin", &v1.Empty{}, &v1.Empty{})
	}
	switch err {
	case nil:
		return nil
	case sshwire.Fault("unavailable"):
		return ErrScreen
	}
	return safeError(wireError(err), ErrUnknown)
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
