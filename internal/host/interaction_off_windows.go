//go:build !winrei_uia

package host

import (
	"context"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
)

type controlRun struct{}

func newControlRun(string) (*controlRun, error) { return nil, v1.ErrFrame }
func (*controlRun) close()                      {}
func (*control) interact(context.Context, v1.Interaction) (*v1.Observation, error) {
	return nil, v1.ErrFrame
}
