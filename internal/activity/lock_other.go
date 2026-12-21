//go:build !unix

package activity

import "os"

func lockReceipts(dir string) (*os.File, error) {
	return nil, os.ErrInvalid
}
