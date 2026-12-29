//go:build darwin && cgo

package localfs

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation
#include <stdlib.h>
#include <string.h>
#import <Foundation/Foundation.h>

// Returns the new place, which the caller frees, or NULL if nothing moved.
static char *trash(const char *path) {
	@autoreleasepool {
		NSURL *item = [NSURL fileURLWithFileSystemRepresentation:path isDirectory:YES relativeToURL:nil];
		NSURL *moved = nil;
		if (![NSFileManager.defaultManager trashItemAtURL:item resultingItemURL:&moved error:NULL]) return NULL;
		return strdup(moved ? moved.fileSystemRepresentation : "");
	}
}
*/
import "C"

import (
	"cmp"
	"errors"
	"path/filepath"
	"unsafe"
)

// Trash moves a folder to the Trash of its volume and returns its new path.
// macOS may add to the name to keep it unique.
func Trash(dir string) (string, error) {
	from := C.CString(dir)
	defer C.free(unsafe.Pointer(from))
	to := C.trash(from)
	if to == nil {
		return "", errors.New("macOS could not move the folder to the Trash")
	}
	defer C.free(unsafe.Pointer(to))
	return cmp.Or(C.GoString(to), filepath.Base(dir)), nil
}
