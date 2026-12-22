package service

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc/mgr"
)

// Synthetic manager only. No SCM handle or registry mutation in tests.
type stagedFake struct {
	config                  mgr.Config
	exists, closed, deleted bool
	onRestrict              func() error
	denyDelete, strange     bool
}

func (f *stagedFake) create(c mgr.Config) (createdService, error) {
	if f.exists {
		return nil, windows.ERROR_SERVICE_EXISTS
	}
	f.exists = true
	f.config = c
	if f.strange {
		f.config.DisplayName += " other"
	}
	return f, nil
}
func (f *stagedFake) check(c mgr.Config) error {
	if !reflect.DeepEqual(c, f.config) {
		return Mismatch("synthetic")
	}
	return nil
}
func (f *stagedFake) restrict() error {
	if f.onRestrict != nil {
		return f.onRestrict()
	}
	f.config.SidType = windows.SERVICE_SID_TYPE_RESTRICTED
	return nil
}
func (f *stagedFake) Delete() error {
	if f.denyDelete {
		return windows.ERROR_ACCESS_DENIED
	}
	f.deleted = true
	f.exists = false
	return nil
}
func (f *stagedFake) Close() error { f.closed = true; return nil }

func TestDisabledStage(t *testing.T) {
	image := Installation{Path: "C:\\Program Files\\WinRei\\WinReiHost.exe", Digest: [32]byte{1}}
	f := new(stagedFake)
	records := 0
	record := func(i Installation) error {
		records++
		if i != image || f.closed {
			return errors.New("lost creation handle")
		}
		return nil
	}
	if err := stage(t.Context(), image, f.create, record); err != nil {
		t.Fatal(err)
	}
	c := f.config
	if records != 1 || !f.closed || !f.exists || c.ServiceStartName != "NT SERVICE\\WinReiHost" || c.Password != "" || c.StartType != windows.SERVICE_DISABLED ||
		c.BinaryPathName != "\""+image.Path+"\"" || c.ServiceType != windows.SERVICE_WIN32_OWN_PROCESS || c.SidType != windows.SERVICE_SID_TYPE_RESTRICTED {
		t.Fatal("unsafe registration")
	}
	f.closed = false
	if err := stage(t.Context(), image, f.create, record); !errors.Is(err, windows.ERROR_SERVICE_EXISTS) || records != 1 || f.deleted || f.closed {
		t.Fatal("adopted pre-existing service", err)
	}
}

func TestStageInterruption(t *testing.T) {
	for _, mode := range []string{"before", "cancel", "restrict", "uncertain", "record", "drift", "late", "rollback-failed", "strange", "strange-stuck"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			f := new(stagedFake)
			fail := windows.ERROR_WRITE_FAULT
			switch mode {
			case "before":
				cancel()
			case "cancel", "restrict", "uncertain":
				f.onRestrict = func() error {
					if mode == "restrict" {
						return fail
					}
					f.config.SidType = windows.SERVICE_SID_TYPE_RESTRICTED
					if mode == "uncertain" {
						return fail
					}
					cancel()
					return nil
				}
			case "rollback-failed":
				f.denyDelete = true
			case "strange", "strange-stuck":
				f.strange, f.denyDelete = true, mode == "strange-stuck"
			}
			err := stage(ctx, Installation{}, f.create, func(Installation) error {
				if mode == "late" {
					f.config.StartType = windows.SERVICE_AUTO_START
					return nil
				}
				if mode == "drift" {
					f.config.BinaryPathName += " other"
				}
				return fail
			})
			preserve := mode == "late" || mode == "drift" || mode == "uncertain" || mode == "rollback-failed" || mode == "strange-stuck"
			if err == nil || errors.Is(err, ErrPreserved) != preserve || f.exists != preserve || f.closed != (mode != "before") || f.deleted != (!preserve && mode != "before") {
				t.Fatal(err, f)
			}
			var differs Mismatch
			if f.strange && (!errors.As(err, &differs) || differs != "synthetic") {
				t.Fatal("unnamed difference", err)
			}
		})
	}
	// Simulate loss of the create handle before restricting the SID.
	f := &stagedFake{onRestrict: func() error { panic("interrupted") }}
	record := func(Installation) error { t.Fatal("recorded incomplete installation"); return nil }
	func() {
		defer func() {
			if recover() != "interrupted" {
				t.Fatal("missing interruption")
			}
		}()
		stage(t.Context(), Installation{}, f.create, record)
	}()
	if !f.closed || !f.exists || f.config.StartType != windows.SERVICE_DISABLED {
		t.Fatal("interrupted stage was not disabled")
	}
	if err := stage(t.Context(), Installation{}, f.create, record); !errors.Is(err, windows.ERROR_SERVICE_EXISTS) {
		t.Fatal(err)
	}
}

func TestRegistrationDrift(t *testing.T) {
	cfg := mgr.Config{ServiceType: 16, StartType: 4, ErrorControl: 1, BinaryPathName: "\"host\"", DisplayName: "WinRei Host", ServiceStartName: "NT SERVICE\\WinReiHost", SidType: 3}
	for _, mode := range []string{"exact", "extension", "trailing", "wrong-type", "enabled"} {
		names := []string{"Type", "Start", "ErrorControl", "ImagePath", "DisplayName", "ObjectName", "ServiceSidType"}
		if mode == "extension" {
			names = append(names, "FailureActions")
		}
		got := plainRegistration(cfg, names, func(name string, buf []byte) (int, uint32, error) {
			numbers := map[string]byte{"Type": 16, "Start": 4, "ServiceSidType": 3, "ErrorControl": 1}
			if n, found := numbers[name]; found {
				if mode == "enabled" && name == "Start" {
					n = 2
				}
				buf[0] = n
				return 4, registry.DWORD, nil
			}
			value := map[string]string{"ImagePath": cfg.BinaryPathName, "DisplayName": cfg.DisplayName, "ObjectName": cfg.ServiceStartName}[name]
			for i, u := range windows.StringToUTF16(value) {
				binary.LittleEndian.PutUint16(buf[2*i:], u)
			}
			if name == "ImagePath" && mode != "wrong-type" {
				if mode == "trailing" {
					return len(buf) + 2, registry.EXPAND_SZ, nil
				}
				return len(buf), registry.EXPAND_SZ, nil
			}
			return len(buf), registry.SZ, nil
		})
		if want := map[string]string{"extension": "FailureActions", "trailing": "ImagePath", "wrong-type": "ImagePath", "enabled": "Start"}[mode]; got != want {
			t.Fatal(mode, got)
		}
	}
}

func TestServiceImageACL(t *testing.T) {
	for s, want := range map[string]bool{
		"O:BAG:SYD:P(A;;FA;;;SY)(A;;FA;;;BA)(A;;FRFX;;;BU)": true,
		"O:SYG:SYD:P(A;;FA;;;SY)(A;;FW;;;BU)":               false,
		"O:BUG:SYD:P(A;;FA;;;SY)":                           false,
		"O:BAG:SYD:P(A;;FA;;;SY)(A;;WD;;;WD)":               false,
		"O:BAG:SY":                                          false,
	} {
		sd, err := windows.SecurityDescriptorFromString(s)
		if err != nil || imageACL(sd, nil) != want {
			t.Fatal(s, err)
		}
	}
}

func TestServiceImagePin(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "WinReiHost.exe")
	if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	f, err := pinPart(path, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("edit"), 0600); err == nil {
		t.Fatal("image mutable")
	}
	f.Close()
	if f, err = pinPart(path, true); err == nil {
		f.Close()
		t.Fatal("accepted image as folder")
	}
	if err = os.Link(path, path+".alias"); err != nil {
		t.Fatal(err)
	}
	if f, err = pinPart(path, false); err == nil {
		f.Close()
		t.Fatal("hardlink")
	}
	if err = os.Remove(path + ".alias"); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path+":extra", []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if f, err = pinPart(path, false); err == nil {
		f.Close()
		t.Fatal("alternate data stream")
	}
}
