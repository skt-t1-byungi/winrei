//go:build !darwin || !cgo

package localfs

import "errors"

func Trash(string) (string, error) { return "", errors.ErrUnsupported }
