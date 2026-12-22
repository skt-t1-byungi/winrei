package discovery

import (
	"context"
	"debug/pe"
	"errors"
	"net/netip"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func testOS() *windows.OsVersionInfoEx {
	return &windows.OsVersionInfoEx{ProductType: 1, MajorVersion: 10, BuildNumber: 22000}
}
func targetLink() Link { return Link{Index: 42, LUID: 1, Address: netip.MustParseAddr("192.168.0.5")} }

func TestV1PublicRecords(t *testing.T) {
	for machine, arch := range map[uint16]string{pe.IMAGE_FILE_MACHINE_AMD64: "x64", pe.IMAGE_FILE_MACHINE_ARM64: "arm64"} {
		r, err := v1Record("실험 PC", "lab-1", targetLink().Address, testOS(), machine)
		want := record{"실험 PC._winrei._tcp.local.", "lab-1.local.", 49731, [4]string{"v=1", "os=Windows 11", "arch=" + arch, "ip4=192.168.0.5"}}
		if err != nil || r != want {
			t.Fatal("discovery record", r, err)
		}
	}
	// Anything but a unicast IPv4 of the opened route is left out.
	for _, addr := range []string{"fe80::2", "fd00::2", "::ffff:192.168.0.5", "224.0.0.251", "255.255.255.255", "0.0.0.0", "127.0.0.1"} {
		if r, err := v1Record("lab", "lab", netip.MustParseAddr(addr), testOS(), pe.IMAGE_FILE_MACHINE_AMD64); err != nil || r.txt[3] != "" {
			t.Fatal("address hint", addr, r.txt[3], err)
		}
	}
	for _, display := range []string{"", "x\n", "x\u202e", "x\x00", "x\xff", "a.b", "a\\b", "a/b", "a@b", strings.Repeat("실", 22)} {
		if _, err := v1Record(display, "lab", targetLink().Address, testOS(), pe.IMAGE_FILE_MACHINE_AMD64); err == nil {
			t.Fatal("unsafe display")
		}
	}
	for _, host := range []string{"", "lab.local.", "-x", "x-", "x y", "x\r", "x\x00", "x@lab", "x_y", strings.Repeat("a", 64)} {
		if _, err := v1Record("lab", host, targetLink().Address, testOS(), pe.IMAGE_FILE_MACHINE_AMD64); err == nil {
			t.Fatal("unsafe target")
		}
	}
	for _, machine := range []uint16{0, pe.IMAGE_FILE_MACHINE_I386} {
		if _, err := v1Record("lab", "lab", targetLink().Address, testOS(), machine); err == nil {
			t.Fatal("unsupported architecture")
		}
	}
	for _, change := range []func(*windows.OsVersionInfoEx){
		func(v *windows.OsVersionInfoEx) { v.ProductType = 3 },
		func(v *windows.OsVersionInfoEx) { v.BuildNumber-- },
	} {
		v := testOS()
		change(v)
		if _, err := v1Record("lab", "lab", targetLink().Address, v, pe.IMAGE_FILE_MACHINE_AMD64); err == nil {
			t.Fatal("unsupported OS")
		}
	}
}

// Construction and release are local allocation operations. Tests never call
// DnsServiceRegister, DnsServiceDeRegister or DnsServiceRegisterCancel.
func TestWindowsDNSInstanceAllocation(t *testing.T) {
	r, err := v1Record("실험 PC", "lab-1", targetLink().Address, testOS(), pe.IMAGE_FILE_MACHINE_AMD64)
	if err != nil {
		t.Fatal(err)
	}
	for _, ip := range []string{"192.168.1.1", "fe80::2"} {
		l := targetLink()
		l.Address = netip.MustParseAddr(ip)
		h, err := (nativeDNS{}).build(l, r)
		if err != nil || h == 0 {
			t.Fatal("construct", err)
		}
		nativeDNS{}.free(h)
	}
}

type fakeDNS struct {
	l                          Link
	rec                        record
	freed, withdrew, cancelled atomic.Int32
	beginHook                  func(*request, bool) error
	onCancel                   func(*request)
}

func (f *fakeDNS) build(l Link, rec record) (uintptr, error) { f.l = l; f.rec = rec; return 123, nil }
func (f *fakeDNS) begin(q *request, withdraw bool) error {
	if withdraw {
		f.withdrew.Add(1)
	}
	return f.beginHook(q, withdraw)
}
func (f *fakeDNS) cancel(q *request) {
	f.cancelled.Add(1)
	if f.onCancel != nil {
		f.onCancel(q)
	}
}
func (f *fakeDNS) free(ptr uintptr) { f.freed.Add(1) }
func signal(q *request, err syscall.Errno) {
	syscall.SyscallN(q.callback, uintptr(err), q.id, 0)
}

func TestDNSRegistrationLifecycle(t *testing.T) {
	for _, scenario := range []string{"normal", "already-cancelled", "start-failed", "callback-failed", "cancel", "cancel-race", "late-registration", "late-withdrawal"} {
		t.Run(scenario, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			f := &fakeDNS{}
			rec, err := v1Record("lab", "lab-1", targetLink().Address, testOS(), pe.IMAGE_FILE_MACHINE_ARM64)
			if err != nil {
				t.Fatal(err)
			}
			var pending *request
			f.beginHook = func(q *request, withdraw bool) error {
				if q.version != 1 || q.index != 42 || q.unicast != 0 || q.instance != 123 || q.credentials != 0 || q.id == 0 {
					return errors.New("unexpected DNS request")
				}
				if withdraw {
					if q != pending {
						return errors.New("different registration")
					}
					if scenario != "late-withdrawal" {
						signal(q, 0)
					}
					return nil
				}
				pending = q
				switch scenario {
				case "start-failed":
					return windows.ERROR_ACCESS_DENIED
				case "callback-failed":
					signal(q, windows.ERROR_ACCESS_DENIED)
				case "cancel", "cancel-race", "late-registration":
					cancel()
				default:
					signal(q, 0)
				}
				return nil
			}
			f.onCancel = func(q *request) {
				if scenario == "cancel" {
					signal(q, windows.ERROR_CANCELLED)
				}
				if scenario == "cancel-race" {
					signal(q, 0)
				}
			}
			if scenario == "already-cancelled" {
				cancel()
			}
			timeout := time.Second
			if strings.HasPrefix(scenario, "late-") {
				timeout = 25 * time.Millisecond
			}
			h, err := register(ctx, targetLink(), rec, f, timeout)
			if f.l != targetLink() || f.rec != rec {
				t.Fatal("selection changed")
			}
			if h != nil {
				err = errors.Join(err, h.Close())
			}
			var wantErr error
			var wantWithdraw, wantCancel int32
			switch scenario {
			case "normal":
				wantWithdraw = 1
			case "start-failed", "callback-failed":
				wantErr = windows.ERROR_ACCESS_DENIED
			case "already-cancelled":
				wantErr = context.Canceled
			case "cancel":
				wantErr = context.Canceled
				wantCancel = 1
			case "cancel-race":
				wantErr = context.Canceled
				wantCancel = 1
				wantWithdraw = 1
			case "late-registration", "late-withdrawal":
				wantErr = ErrWithdrawal
				wantWithdraw = 1
				if scenario == "late-registration" {
					wantCancel = 1
				}
				if active.Load() == nil || f.freed.Load() != 0 {
					t.Fatal("freed pending registration")
				}
				if _, e := register(t.Context(), targetLink(), rec, &fakeDNS{}, time.Second); !errors.Is(e, ErrUnavailable) {
					t.Fatal("second registration")
				}
				signal(pending, 0)
				deadline := time.Now().Add(time.Second)
				for active.Load() != nil && time.Now().Before(deadline) {
					time.Sleep(time.Millisecond)
				}
			}
			if !errors.Is(err, wantErr) || f.freed.Load() != 1 || f.cancelled.Load() != wantCancel || f.withdrew.Load() != wantWithdraw || active.Load() != nil {
				t.Fatal(err, f.freed.Load(), f.cancelled.Load(), f.withdrew.Load())
			}
		})
	}
}

func TestV1RejectsAmbiguousLink(t *testing.T) {
	for _, link := range []Link{{}, {Index: 2, LUID: 1, Address: netip.MustParseAddr("fe80::1%2")}, {Index: 2, LUID: 1, Address: netip.MustParseAddr("::ffff:192.168.1.3")}} {
		f := &fakeDNS{}
		if _, err := register(t.Context(), link, record{}, f, time.Second); !errors.Is(err, ErrUnavailable) || f.l != (Link{}) {
			t.Fatal("unexpected registration")
		}
	}
}

func TestWithdrawalErrorFencesRegistration(t *testing.T) {
	f := &fakeDNS{beginHook: func(q *request, withdraw bool) error {
		if withdraw {
			return windows.ERROR_ACCESS_DENIED
		}
		signal(q, 0)
		return nil
	}}
	h, err := register(t.Context(), targetLink(), record{}, f, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	// In production the process would exit. Retire our fake after the check.
	defer h.(*registration).release()
	if !errors.Is(h.Close(), ErrWithdrawal) || f.freed.Load() != 0 {
		t.Fatal("unconfirmed withdrawal")
	}
	if _, err := register(t.Context(), targetLink(), record{}, &fakeDNS{}, time.Second); !errors.Is(err, ErrUnavailable) {
		t.Fatal("overlapping registration")
	}
}
