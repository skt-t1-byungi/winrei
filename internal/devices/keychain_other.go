//go:build !darwin || !cgo

package devices

func keychainIdentity(string) (string, error)   { return "", ErrProtocol }
func keychainCredential(string) ([]byte, error) { return nil, ErrProtocol }

func addKeychainCredential(string, []byte) error    { return ErrProtocol }
func deleteKeychainCredential(string, []byte) error { return ErrProtocol }
