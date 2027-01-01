//go:build !darwin

package workspace

import (
	"context"
	"os"
)

type ruleDirs struct{}

func (*ruleDirs) remember(*os.Root, string, bool)                            {}
func (*liveRules) directoriesUnchanged(context.Context, string, config) bool { return false }
