//go:build !darwin

package localfs

import "path/filepath"

func Resolve(path string) (string, error) { return filepath.EvalSymlinks(path) }
