//go:build unix && winrei_sync

package client

import (
	"context"
	"errors"
	"os/exec"
	"slices"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
	"github.com/skt-t1-byungi/winrei/internal/workspace/workspacetest"
)

type waitingForSlot struct {
	channel
	onSlot  func()
	changed *bool
}

func (c waitingForSlot) Call(ctx context.Context, op string, q, r any) error {
	if err := c.channel.Call(ctx, op, q, r); err != nil {
		return err
	}
	if op == "close" && *c.changed {
		return sshwire.ErrConnection
	}
	if op == "stage" && q.(*v1.Transfer).File.Path == "target" {
		c.onSlot()
	}
	return nil
}

func TestLiveSyncPolicyDuringSlotWait(t *testing.T) {
	for _, kind := range []string{"launch", "sync"} {
		for _, rule := range []string{"git", "yaml", "forget"} {
			t.Run(kind+"/"+rule, func(t *testing.T) {
				c, pc := scripted(t)
				if rule == "git" {
					if err := exec.Command("git", "-C", c.Root, "init", "-q").Run(); err != nil {
						t.Fatal(err)
					}
				}
				ctx := t.Context()
				if rule == "forget" {
					c.Target = "lab"
					workspacetest.Write(t, c.Root, "target", "token="+"dummy-old")
					if e := c.Permission(ctx, "target", true); e != nil {
						t.Fatal(e)
					}
				}
				run := Options{Program: "serve", Dir: ".", Live: true, Background: true}
				var id string
				if kind == "sync" {
					o, e := c.Run(ctx, run)
					if e != nil {
						t.Fatal(e)
					}
					id = o.RunID
				}
				commits, starts := pc.commits, pc.starts
				contents := "excluded during slot reservation"
				if rule == "forget" {
					contents = "token=" + "dummy-new"
				}
				workspacetest.Write(t, c.Root, "target", contents)
				changed := false
				c.Host = &remote{open: func(ctx context.Context, k contract.Key, caps []string) (channel, error) {
					ch, e := pc.open(ctx, k, caps)
					return waitingForSlot{ch, func() {
						changed = true
						if rule == "forget" {
							if e := c.Permission(ctx, "target", false); e != nil {
								t.Fatal(e)
							}
						} else if rule == "git" {
							workspacetest.Write(t, c.Root, ".gitignore", "target\n")
							if err := exec.Command("git", "-C", c.Root, "check-ignore", "-q", "target").Run(); err != nil {
								t.Fatal(err)
							}
						} else {
							workspacetest.Write(t, c.Root, "winrei.yaml", "exclude: [target]\n")
						}
					}, &changed}, e
				}}
				var err error
				if kind == "sync" {
					_, err = c.Sync(ctx, id)
				} else {
					_, err = c.Run(ctx, run)
				}
				sent := slices.ContainsFunc(pc.uploads, func(b []byte) bool { return string(b) == contents })
				if err == nil || errors.Is(err, sshwire.ErrConnection) || !changed || sent || pc.commits != commits || pc.starts != starts {
					t.Fatalf("changed=%v sent=%v commits=%d starts=%d err=%v", changed, sent, pc.commits-commits, pc.starts-starts, err)
				}
			})
		}
	}
}
