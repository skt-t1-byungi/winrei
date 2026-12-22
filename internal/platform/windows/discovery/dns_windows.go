package discovery

import (
	"context"
	"errors"
	"io"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const registrationTimeout = 5 * time.Second

// Windows ties DNS-SD registration to the process. Never advertise again
// over an uncertain registration. Service shutdown removes it as a last resort.
var ErrWithdrawal = errors.New("unconfirmed discovery withdrawal")

// DNS_SERVICE_REGISTER_REQUEST (windns.h) followed by DNS_SERVICE_CANCEL.
// No Go pointers in the pinned block passed to the asynchronous DNS API.
type request struct {
	version, index                      uint32
	instance, callback, id, credentials uintptr
	unicast                             int32
	cancel                              uintptr
}

type dnsAPI interface {
	build(Link, record) (uintptr, error)
	free(uintptr)
	begin(*request, bool) error
	cancel(*request)
}

type registration struct {
	api     dnsAPI
	req     *request
	pin     runtime.Pinner
	timeout time.Duration
	mu      sync.Mutex
	done    chan error
	late    func(error)
}

var active atomic.Pointer[registration]
var sequence atomic.Uintptr
var completion = windows.NewCallback(complete)

func complete(status, id, instance uintptr) uintptr {
	r := active.Load()
	if instance != 0 {
		nativeDNS{}.free(instance)
	}
	if r == nil || id != r.req.id {
		return 0
	}
	var err error
	if uint32(status) != 0 {
		err = syscall.Errno(uint32(status))
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.late != nil {
		go r.late(err)
	} else {
		r.done <- err
	}
	return 0
}

// An expired wait cannot free a request still owned by Windows. A racing or
// delayed completion is instead handed to cleanup without a waiting goroutine.
func (r *registration) abandon(f func(error)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	select {
	case err := <-r.done:
		go f(err)
	default:
		r.late = f
	}
}

func register(ctx context.Context, l Link, rec record, api dnsAPI, timeout time.Duration) (io.Closer, error) {
	if !l.eligible() || l.Address.Is4In6() || l.Address.Zone() != "" {
		return nil, ErrUnavailable
	}
	instance, err := api.build(l, rec)
	if err != nil {
		return nil, err
	}
	r := &registration{api: api, timeout: timeout, done: make(chan error, 1),
		req: &request{version: 1, index: l.Index, instance: instance, callback: completion, id: sequence.Add(1)}}
	if !active.CompareAndSwap(nil, r) {
		api.free(instance)
		return nil, ErrUnavailable
	}
	r.pin.Pin(r.req)
	ctx, stop := context.WithTimeout(ctx, timeout)
	defer stop()
	if err := ctx.Err(); err != nil {
		r.release()
		return nil, err
	}
	if err := api.begin(r.req, false); err != nil {
		r.release()
		return nil, err
	}
	select {
	case err = <-r.done:
		if err != nil {
			r.release()
			return nil, err
		}
		return r, ctx.Err()
	case <-ctx.Done():
		r.api.cancel(r.req)
		select {
		case err = <-r.done:
			if err != nil {
				r.release()
				return nil, ctx.Err()
			}
			return r, ctx.Err()
		case <-time.After(timeout):
			r.abandon(func(err error) {
				if err != nil {
					r.release()
					return
				}
				_ = r.Close()
			})
			return nil, errors.Join(ctx.Err(), ErrWithdrawal)
		}
	}
}

func (r *registration) release() {
	r.pin.Unpin()
	r.api.free(r.req.instance)
	active.CompareAndSwap(r, nil)
}

func (r *registration) Close() error {
	r.mu.Lock()
	r.late = nil
	r.mu.Unlock()
	if err := r.api.begin(r.req, true); err != nil {
		return errors.Join(ErrWithdrawal, err)
	}
	select {
	case err := <-r.done:
		if err != nil {
			return errors.Join(ErrWithdrawal, err)
		}
		r.release()
		return nil
	case <-time.After(r.timeout):
		r.abandon(func(err error) {
			if err == nil {
				r.release()
			}
		})
		return ErrWithdrawal
	}
}

type nativeDNS struct{}

var (
	dll           = windows.NewLazySystemDLL("dnsapi.dll")
	construct     = dll.NewProc("DnsServiceConstructInstance")
	freeInstance  = dll.NewProc("DnsServiceFreeInstance")
	start         = dll.NewProc("DnsServiceRegister")
	stop          = dll.NewProc("DnsServiceDeRegister")
	cancelPending = dll.NewProc("DnsServiceRegisterCancel")
)

func (nativeDNS) build(l Link, r record) (uintptr, error) {
	for _, p := range []*windows.LazyProc{construct, freeInstance, start, stop, cancelPending} {
		if err := p.Find(); err != nil {
			return 0, err
		}
	}
	var keys, values [len(r.txt)]*uint16
	n := 0
	for _, txt := range r.txt {
		if txt == "" {
			continue
		}
		k, v, _ := strings.Cut(txt, "=")
		keys[n], _ = windows.UTF16PtrFromString(k)
		values[n], _ = windows.UTF16PtrFromString(v)
		n++
	}
	name, _ := windows.UTF16PtrFromString(r.instance)
	host, _ := windows.UTF16PtrFromString(r.target)
	addr := l.Address.AsSlice()
	var v4, v6 *byte
	if l.Address.Is4() {
		v4 = &addr[0]
	} else {
		v6 = &addr[0]
	}
	instance, _, _ := construct.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(host)),
		uintptr(unsafe.Pointer(v4)), uintptr(unsafe.Pointer(v6)), uintptr(r.port), 0, 0, uintptr(n),
		uintptr(unsafe.Pointer(&keys[0])), uintptr(unsafe.Pointer(&values[0])))
	if instance == 0 {
		return 0, ErrUnavailable
	}
	return instance, nil
}
func (nativeDNS) free(instance uintptr) { freeInstance.Call(instance) }
func (nativeDNS) begin(req *request, withdraw bool) error {
	proc, cancel := start, &req.cancel
	if withdraw {
		proc, cancel = stop, nil
	}
	code, _, _ := proc.Call(uintptr(unsafe.Pointer(req)), uintptr(unsafe.Pointer(cancel)))
	if syscall.Errno(uint32(code)) == windows.DNS_REQUEST_PENDING {
		return nil
	}
	if uint32(code) == 0 {
		return ErrUnavailable
	}
	return syscall.Errno(uint32(code))
}
func (nativeDNS) cancel(req *request) { cancelPending.Call(uintptr(unsafe.Pointer(&req.cancel))) }
