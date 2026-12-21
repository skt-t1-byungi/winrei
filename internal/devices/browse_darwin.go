//go:build darwin && cgo

package devices

/*
#include <dns_sd.h>
#include <arpa/inet.h>
#include <poll.h>
#include <stdlib.h>
#include <string.h>
#include <errno.h>

// A single DNS-SD connection owns all child queries. Bound memory and the
// number of lookups even if a nearby device advertises thousands of services.
typedef struct {
    uint32_t iface;
    int present;
    char name[256], host[kDNSServiceMaxDomainName], os[64], arch[64], ip4[16];
} candidate;

typedef struct {
    DNSServiceRef shared;
    DNSServiceErrorType error;
    int count;
    candidate entries[64];
} browser;

static void textField(char *dst, size_t capacity, const unsigned char *txt, uint16_t len, const char *key) {
    uint8_t n = 0;
    const void *v = TXTRecordGetValuePtr(len, txt, key, &n);
    dst[0] = 0;
    if (v && n < capacity && !memchr(v, 0, n)) {
        memcpy(dst, v, n);
        dst[n] = 0;
    }
}

static void resolved(DNSServiceRef ref, DNSServiceFlags flags, uint32_t iface, DNSServiceErrorType error,
    const char *fullname, const char *host, uint16_t port, uint16_t len, const unsigned char *txt, void *context) {
    candidate *c = context;
    c->host[0] = 0;
    if (error || ntohs(port) != 49731 || !c->present) return;
    char version[2];
    textField(version, sizeof(version), txt, len, "v");
    if (strcmp(version, "1")) return;
    textField(c->os, sizeof(c->os), txt, len, "os");
    textField(c->arch, sizeof(c->arch), txt, len, "arch");
    if (strcmp(c->os, "Windows 11") || (strcmp(c->arch, "x64") && strcmp(c->arch, "arm64"))) return;
    textField(c->ip4, sizeof(c->ip4), txt, len, "ip4");
    strlcpy(c->host, host, sizeof(c->host));
}

static void found(DNSServiceRef ref, DNSServiceFlags flags, uint32_t iface, DNSServiceErrorType error,
    const char *name, const char *type, const char *domain, void *context) {
    browser *b = context;
    if (error) { b->error = error; return; }
    if (!(flags & kDNSServiceFlagsAdd)) {
        for (int i = 0; i < b->count; i++) {
            candidate *c = &b->entries[i];
            if (c->iface == iface && !strcmp(name, c->name)) c->present = 0;
        }
        return;
    }
    if (b->count >= sizeof(b->entries) / sizeof(candidate)) return;
    candidate *c = &b->entries[b->count++];
    c->iface = iface;
    c->present = 1;
    strlcpy(c->name, name, sizeof(c->name));
    DNSServiceRef query = b->shared;
    error = DNSServiceResolve(&query, kDNSServiceFlagsShareConnection, iface, name, type, domain, resolved, c);
    if (error) b->error = error;
}

static int startBrowse(browser *b) {
    DNSServiceErrorType err = DNSServiceCreateConnection(&b->shared);
    if (err) { b->shared = NULL; return err; }
    DNSServiceRef query = b->shared;
    // Neither TXT fields nor SRV confer trust.
    return DNSServiceBrowse(&query, kDNSServiceFlagsShareConnection, 0,
        "_winrei._tcp", "local.", found, b);
}

static int processBrowse(browser *b) {
    struct pollfd fd = { .fd = DNSServiceRefSockFD(b->shared), .events = POLLIN };
    int n = poll(&fd, 1, 50);
    if (n < 0) return errno == EINTR ? 0 : kDNSServiceErr_Unknown;
    if (!n) return 0;
    if (!(fd.revents & POLLIN)) return kDNSServiceErr_Unknown;
    DNSServiceErrorType err = DNSServiceProcessResult(b->shared);
    return err ? err : b->error;
}
*/
import "C"

import (
	"context"
	"unsafe"
)

func browse(ctx context.Context) ([]Candidate, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	b := (*C.browser)(C.calloc(1, C.size_t(C.sizeof_browser)))
	if b == nil {
		return nil, errBrowse
	}
	defer C.free(unsafe.Pointer(b))
	err := C.startBrowse(b)
	if b.shared != nil {
		defer C.DNSServiceRefDeallocate(b.shared)
	}
	for err == 0 && ctx.Err() == nil {
		err = C.processBrowse(b)
	}
	switch err {
	case C.kDNSServiceErr_PolicyDenied, C.kDNSServiceErr_NotPermitted:
		return nil, ErrLocalNetwork
	case 0:
	default:
		return nil, errBrowse
	}
	if ctx.Err() == context.Canceled {
		return nil, ctx.Err()
	}
	var result []Candidate
	for i := range int(b.count) {
		c := &b.entries[i]
		if c.present != 0 && c.host[0] != 0 {
			result = append(result, Candidate{
				Name:    C.GoString(&c.name[0]),
				Address: announced(C.GoString(&c.host[0]), C.GoString(&c.ip4[0])),
				OS:      C.GoString(&c.os[0]),
				Arch:    C.GoString(&c.arch[0]),
			})
		}
	}
	return result, nil
}
