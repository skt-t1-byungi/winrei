//go:build !darwin || !cgo || !winrei_sync

package client

func watchChanges(string) (func() bool, func()) { return nil, func() {} }
