//go:build !darwin

package localfs

import (
	"os"
	"path/filepath"
)

func Resolve(path string) (string, error) { return filepath.EvalSymlinks(path) }

func FilePath(f *os.File) (string, error) { return Resolve(f.Name()) }
