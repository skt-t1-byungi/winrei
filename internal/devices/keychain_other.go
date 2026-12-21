//go:build !darwin || !cgo

package devices

func keychainCredential(string) ([]byte, error) { return nil, ErrProtocol }

func addKeychainCredential(string, []byte) error    { return ErrProtocol }
func deleteKeychainCredential(string, []byte) error { return ErrProtocol }
