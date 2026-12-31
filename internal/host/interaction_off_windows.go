//go:build !winrei_uia

package host

import (
	"context"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
)

type controlRun struct{}

func (*control) visualSnapshot(context.Context, v1.Snapshot) (*v1.Shot, error) {
	return nil, v1.ErrFrame
}

func newControlRun(string, bool) (*controlRun, error) { return nil, v1.ErrFrame }
func (*controlRun) close()                            {}
func (*control) interact(context.Context, v1.Interaction) (*v1.Observation, error) {
	return nil, v1.ErrFrame
}
