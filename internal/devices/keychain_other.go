//go:build !darwin || !cgo

package devices

func keychainCredential(string) ([]byte, error) { return nil, ErrProtocol }
