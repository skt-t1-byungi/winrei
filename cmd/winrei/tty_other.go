//go:build !darwin

package main

import (
	"errors"
	"os"
)

func discardInput(*os.File) error { return errors.ErrUnsupported }
