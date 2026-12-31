//go:build darwin && cgo && winrei_sync

package client

/*
#cgo LDFLAGS: -framework CoreServices -framework CoreFoundation
#include <CoreServices/CoreServices.h>
#include <dispatch/dispatch.h>
#include <stdatomic.h>
#include <stdlib.h>

// A single recursive stream, regardless of the number of files. Even a
// coalesced or dropped event is enough to request a complete scan.
typedef struct {
    FSEventStreamRef stream;
    dispatch_queue_t queue;
    atomic_bool dirty;
} changes;

static void markChanged(ConstFSEventStreamRef stream, void *info, size_t count,
    void *paths, const FSEventStreamEventFlags flags[], const FSEventStreamEventId ids[]) {
    atomic_store(&((changes *)info)->dirty, true);
}

static bool takeChanges(changes *w) { return atomic_exchange(&w->dirty, false); }
static void drained(void *info) {}

static void stopChanges(changes *w) {
    if (w->stream) {
        FSEventStreamInvalidate(w->stream);
        FSEventStreamRelease(w->stream);
    }
    // Drain any callback already queued before freeing its context.
    dispatch_sync_f(w->queue, NULL, drained);
    dispatch_release(w->queue);
    free(w);
}

static changes *startChanges(const char *root) {
    CFStringRef path = CFStringCreateWithCString(NULL, root, kCFStringEncodingUTF8);
    if (!path) return NULL;
    CFArrayRef paths = CFArrayCreate(NULL, (const void **)&path, 1, &kCFTypeArrayCallBacks);
    CFRelease(path);
    changes *w = calloc(1, sizeof(*w));
    if (!w) { CFRelease(paths); return NULL; }
    atomic_init(&w->dirty, false);
    w->queue = dispatch_queue_create("winrei.files", DISPATCH_QUEUE_SERIAL);
    FSEventStreamContext ctx = { .info = w };
    w->stream = FSEventStreamCreate(NULL, markChanged, &ctx, paths, kFSEventStreamEventIdSinceNow,
        0.08, kFSEventStreamCreateFlagWatchRoot | kFSEventStreamCreateFlagFileEvents);
    CFRelease(paths);
    if (w->stream) {
        FSEventStreamSetDispatchQueue(w->stream, w->queue);
        if (FSEventStreamStart(w->stream)) return w;
    }
    stopChanges(w);
    return NULL;
}
*/
import "C"
import "unsafe"

func watchChanges(root string) (func() bool, func()) {
	path := C.CString(root)
	defer C.free(unsafe.Pointer(path))
	w := C.startChanges(path)
	if w == nil {
		return nil, func() {}
	}
	return func() bool { return bool(C.takeChanges(w)) }, func() { C.FSEventStreamStop(w.stream); C.stopChanges(w) }
}
