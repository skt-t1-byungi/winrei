//go:build !darwin || !cgo || !winrei_sync

package client

func watchChanges(string) (func(bool) watchEvents, func()) { return nil, func() {} }
