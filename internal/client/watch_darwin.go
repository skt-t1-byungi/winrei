//go:build darwin && cgo && winrei_sync

package client

/*
#cgo LDFLAGS: -framework CoreServices -framework CoreFoundation
#include <CoreServices/CoreServices.h>
#include <dispatch/dispatch.h>
#include <stdlib.h>
#include <string.h>

// Only the serial dispatch queue accesses pending. Bound both copying and
// retained memory even when a checkout invalidates the entire project.
typedef struct {
    bool full;
    size_t used;
    char paths[1 << 20]; // room for 4096 typical absolute paths before filtering
} batch;
typedef struct {
    FSEventStreamRef stream;
    dispatch_queue_t queue;
    batch pending;
} changes;

static void markChanged(ConstFSEventStreamRef stream, void *info, size_t count,
    void *paths, const FSEventStreamEventFlags flags[], const FSEventStreamEventId ids[]) {
    batch *p = &((changes *)info)->pending;
    const uint32_t invalid =
        kFSEventStreamEventFlagMustScanSubDirs | kFSEventStreamEventFlagUserDropped |
        kFSEventStreamEventFlagKernelDropped | kFSEventStreamEventFlagEventIdsWrapped |
        kFSEventStreamEventFlagRootChanged | kFSEventStreamEventFlagMount |
        kFSEventStreamEventFlagUnmount |
        kFSEventStreamEventFlagItemIsSymlink | kFSEventStreamEventFlagItemIsHardlink |
        kFSEventStreamEventFlagItemIsLastHardlink;
    for (size_t i = 0; i < count && !p->full; i++) {
        bool dir = flags[i] & kFSEventStreamEventFlagItemIsDir;
        bool file = flags[i] & kFSEventStreamEventFlagItemIsFile;
        if ((flags[i] & invalid) || dir == file) {
            p->full = true;
            return;
        }
        const char *path = ((char **)paths)[i];
        size_t n = strlen(path);
        if (n + dir + 1 > sizeof(p->paths) - p->used) {
            p->full = true;
            return;
        }
        memcpy(p->paths+p->used, path, n);
        p->used += n;
        if (dir) p->paths[p->used++] = '/';
        p->paths[p->used++] = 0;
    }
}

typedef struct { changes *w; batch *out; } request;
static void collect(void *info) {
    request *r = info;
    batch *p = &r->w->pending;
    r->out->full = p->full;
    r->out->used = p->used;
    memcpy(r->out->paths, p->paths, p->used);
    p->used = 0;
    p->full = false;
}
static void takeChanges(changes *w, batch *out) {
    request r = { w, out };
    dispatch_sync_f(w->queue, &r, collect);
}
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
    w->queue = dispatch_queue_create("winrei.files", DISPATCH_QUEUE_SERIAL);
    FSEventStreamContext ctx = { .info = w };
    w->stream = FSEventStreamCreate(NULL, markChanged, &ctx, paths, kFSEventStreamEventIdSinceNow,
        0.025, kFSEventStreamCreateFlagWatchRoot | kFSEventStreamCreateFlagFileEvents |
        kFSEventStreamCreateFlagNoDefer);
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

func watchChanges(root string) (func(bool) watchEvents, func()) {
	path := C.CString(root)
	defer C.free(unsafe.Pointer(path))
	w := C.startChanges(path)
	if w == nil {
		return nil, func() {}
	}
	var b C.batch
	return func(flush bool) watchEvents {
		if flush {
			C.FSEventStreamFlushSync(w.stream)
		}
		C.takeChanges(w, &b)
		if bool(b.full) {
			return watchEvents{full: true}
		}
		if b.used == 0 {
			return watchEvents{}
		}
		return watchPaths(root, C.GoStringN(&b.paths[0], C.int(b.used)))
	}, func() { C.FSEventStreamStop(w.stream); C.stopChanges(w) }
}
