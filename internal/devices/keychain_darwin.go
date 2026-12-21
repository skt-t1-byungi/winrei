//go:build darwin && cgo

package devices

/*
#cgo LDFLAGS: -framework Foundation -framework Security -framework LocalAuthentication
#include <stdlib.h>
int winreiReadCredential(const char *reference, void *target, int capacity);
*/
import "C"

import "unsafe"

// Look up one previously approved key. Never search personal SSH credentials,
// prompt for access from a background action or run the security command.
func keychainCredential(reference string) ([]byte, error) {
	ref := C.CString(reference)
	defer C.free(unsafe.Pointer(ref))
	buf := make([]byte, 4096)
	n := C.winreiReadCredential(ref, unsafe.Pointer(&buf[0]), C.int(len(buf)))
	if n <= 0 {
		return nil, ErrDenied
	}
	return buf[:n], nil
}
