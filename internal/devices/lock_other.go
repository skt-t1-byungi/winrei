//go:build !unix

package devices

import "os"

func lockSettings(path string) (*os.File, error) {
	return nil, os.ErrInvalid
}
