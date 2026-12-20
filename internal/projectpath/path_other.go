//go:build !darwin

package projectpath

import "path/filepath"

func Resolve(path string) (string, error) { return filepath.EvalSymlinks(path) }
