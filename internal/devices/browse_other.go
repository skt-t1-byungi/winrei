//go:build !darwin || !cgo

package devices

import "context"

func browse(context.Context) ([]Candidate, error) {
	return nil, errBrowse
}
