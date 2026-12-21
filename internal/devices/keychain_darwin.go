//go:build darwin && cgo

package devices

/*
#cgo LDFLAGS: -framework Foundation -framework Security -framework LocalAuthentication
#include <stdlib.h>
int winreiKeychainIdentity(const char *reference, unsigned char *digest);
int winreiReadCredential(const char *reference, void *target, int capacity);
int winreiAddCredential(const char *reference, const void *data, int size);
int winreiDeleteCredential(const char *reference, const void *expected, int size);
*/
import "C"

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
	"unsafe"
)

const maxCredentialSize = 4096

// References are opaque local tokens. Reject ambiguous account names before
// passing a NUL-terminated string to Security.framework.
var keychainReference = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// Bind cleanup to the user's unlocked default keychain location. Keychain
// rewrites its inode on edits, so a replacement at the exact same canonical
// path cannot be distinguished. Never expose the path in settings or errors.
func keychainIdentity(reference string) (string, error) {
	if !keychainReference.MatchString(reference) {
		return "", ErrDenied
	}
	ref := C.CString(reference)
	defer C.free(unsafe.Pointer(ref))
	var digest [sha256.Size]byte
	if C.winreiKeychainIdentity(ref, (*C.uchar)(unsafe.Pointer(&digest[0]))) == 0 {
		return "", ErrDenied
	}
	return hex.EncodeToString(digest[:]), nil
}

func keychainCredential(reference string) ([]byte, error) {
	if !keychainReference.MatchString(reference) {
		return nil, ErrDenied
	}
	ref := C.CString(reference)
	defer C.free(unsafe.Pointer(ref))
	buf := make([]byte, maxCredentialSize)
	n := C.winreiReadCredential(ref, unsafe.Pointer(&buf[0]), C.int(len(buf)))
	if n == -1 {
		return nil, errors.Join(ErrDenied, errKeychainMissing)
	}
	if n <= 0 {
		return nil, ErrDenied
	}
	return buf[:n], nil
}

// The caller owns (and clears) the serialized credential. Never update a
// pre-existing item, even if the local reference happens to collide.
func addKeychainCredential(reference string, data []byte) error {
	if !keychainReference.MatchString(reference) || len(data) == 0 || len(data) > maxCredentialSize {
		return ErrDenied
	}
	ref := C.CString(reference)
	defer C.free(unsafe.Pointer(ref))
	if C.winreiAddCredential(ref, unsafe.Pointer(&data[0]), C.int(len(data))) == 0 {
		return ErrDenied
	}
	return nil
}

// Require a positive deletion. A missing item in the current default
// keychain may indicate a switch, even if the caller just read it.
func deleteKeychainCredential(reference string, expected []byte) error {
	if !keychainReference.MatchString(reference) || len(expected) == 0 || len(expected) > maxCredentialSize {
		return ErrDenied
	}
	ref := C.CString(reference)
	defer C.free(unsafe.Pointer(ref))
	if C.winreiDeleteCredential(ref, unsafe.Pointer(&expected[0]), C.int(len(expected))) == 0 {
		return ErrDenied
	}
	return nil
}
