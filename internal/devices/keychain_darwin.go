//go:build darwin && cgo

package devices

/*
#cgo LDFLAGS: -framework Foundation -framework Security -framework LocalAuthentication
#include <stdlib.h>
int winreiReadCredential(const char *reference, void *target, int capacity);
int winreiAddCredential(const char *reference, const void *data, int size);
int winreiDeleteCredential(const char *reference, const void *expected, int size);
*/
import "C"

import (
	"errors"
	"regexp"
	"unsafe"
)

const maxCredentialSize = 4096

// References are opaque local tokens. Reject ambiguous account names before
// passing a NUL-terminated string to Security.framework.
var keychainReference = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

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

// Local cleanup is idempotent. It cannot confirm remote revocation.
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
