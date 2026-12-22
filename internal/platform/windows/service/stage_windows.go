package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"reflect"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

// Name is the only service this package creates, starts or removes.
const Name = "WinReiHost"

const serviceName = Name

var ErrPreserved = errors.New("service state uncertain or changed; preserved for review")

// Installation is evidence for an installer, not authority to reopen or
// remove a service by name. The record must live outside the service key.
type Installation struct {
	Path   string
	Digest [sha256.Size]byte
}

// StageDisabled requires explicit installer approval, an independently
// trusted build digest and a durable, create-only record writer. It never
// elevates, enables, starts, repairs or adopts a service. A crash loses
// the creation handle; even an identical existing service is then a conflict.
// Do not run alongside another privileged service manager: Windows has no
// atomic compare-and-delete primitive for intervening administrator edits.
func StageDisabled(ctx context.Context, expected [sha256.Size]byte, record func(Installation) error) error {
	if record == nil || expected == [sha256.Size]byte{} {
		return ErrImage
	}
	path, release, err := pinImage(expected)
	if err != nil {
		return err
	}
	defer release()
	return stage(ctx, Installation{path, expected}, createDisabled, record)
}

type createdService interface {
	check(mgr.Config) error
	restrict() error
	Delete() error
	Close() error
}

func registered(image Installation, start, sid uint32) mgr.Config {
	return mgr.Config{
		DisplayName:      "WinRei Host",
		BinaryPathName:   "\"" + image.Path + "\"",
		ServiceType:      windows.SERVICE_WIN32_OWN_PROCESS,
		ServiceStartName: "NT SERVICE\\" + serviceName,
		StartType:        start,
		ErrorControl:     windows.SERVICE_ERROR_NORMAL,
		SidType:          sid,
	}
}

func stage(ctx context.Context, image Installation, create func(mgr.Config) (createdService, error), record func(Installation) error) (result error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	config := registered(image, windows.SERVICE_DISABLED, windows.SERVICE_SID_TYPE_NONE)
	h, err := create(config)
	if err != nil {
		return err
	}
	defer func() { result = errors.Join(result, h.Close()) }()
	// Never infer ownership from a name or receipt. Only this original
	// CreateService handle can compensate a failed installation step.
	rollback := func(cause error) error {
		if err := h.check(config); err != nil {
			return errors.Join(cause, ErrPreserved, err)
		}
		if err := h.Delete(); err != nil {
			return errors.Join(cause, ErrPreserved, err)
		}
		return cause
	}
	// The original handle proves that this service is new and ours, so an
	// unexpected registration can go at once. No receipt exists yet.
	if err = h.check(config); err != nil {
		if e := h.Delete(); e != nil {
			return errors.Join(err, ErrPreserved, e)
		}
		return err
	}
	if err = ctx.Err(); err != nil {
		return rollback(err)
	}
	if err = h.restrict(); err != nil {
		return rollback(err)
	}
	config.SidType = windows.SERVICE_SID_TYPE_RESTRICTED
	if err = h.check(config); err != nil {
		return errors.Join(ErrPreserved, err)
	}
	if err = ctx.Err(); err != nil {
		return rollback(err)
	}
	if err = record(image); err != nil {
		return rollback(err)
	}
	if err = h.check(config); err != nil {
		return errors.Join(ErrPreserved, err)
	}
	return nil
}

type scmService struct {
	*mgr.Service
	security string
}

// mgr.CreateService also performs unchecked cleanup on partial failure.
// Request only the rights needed to inspect, restrict and roll back.
func createDisabled(c mgr.Config) (createdService, error) {
	path, err := windows.UTF16PtrFromString(c.BinaryPathName)
	if err != nil {
		return nil, err
	}
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CREATE_SERVICE)
	if err != nil {
		return nil, err
	}
	defer windows.CloseServiceHandle(m)
	const rights = windows.SERVICE_QUERY_STATUS | windows.SERVICE_QUERY_CONFIG | windows.SERVICE_CHANGE_CONFIG | windows.READ_CONTROL | windows.DELETE
	h, err := windows.CreateService(m, windows.StringToUTF16Ptr(serviceName), windows.StringToUTF16Ptr(c.DisplayName),
		rights, c.ServiceType, c.StartType, c.ErrorControl, path, nil, nil, nil, windows.StringToUTF16Ptr(c.ServiceStartName), nil)
	if err != nil {
		return nil, err
	}
	return &scmService{Service: &mgr.Service{Name: serviceName, Handle: h}}, nil
}

func (s *scmService) restrict() error {
	sid := uint32(windows.SERVICE_SID_TYPE_RESTRICTED)
	return windows.ChangeServiceConfig2(s.Handle, windows.SERVICE_CONFIG_SERVICE_SID_INFO, (*byte)(unsafe.Pointer(&sid)))
}

// Mismatch names the first registration setting that differs. Never its
// contents. Whether the service stays is the caller's decision.
type Mismatch string

func (m Mismatch) Error() string { return "service setting differs: " + string(m) }

func (s *scmService) check(want mgr.Config) error { return s.match(want, true) }

func (s *scmService) match(want mgr.Config, stopped bool) error {
	// DeleteService also removes subkeys. Preserve any extension, even one
	// not returned by QueryServiceConfig (triggers, failure actions, etc.).
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, "SYSTEM\\CurrentControlSet\\Services\\"+serviceName, registry.READ)
	if err != nil {
		return err
	}
	defer key.Close()
	stat, err := key.Stat()
	if err != nil || stat.SubKeyCount != 0 {
		return errors.Join(Mismatch("subkeys"), err)
	}
	names, err := key.ReadValueNames(0)
	if err != nil {
		return err
	}
	if differs := plainRegistration(want, names, key.GetValue); differs != "" {
		return Mismatch(differs)
	}
	cfg, err := s.Config()
	if err != nil || len(cfg.Dependencies) != 0 {
		return errors.Join(Mismatch("dependencies"), err)
	}
	cfg.Dependencies = nil
	if !reflect.DeepEqual(cfg, want) {
		return Mismatch("configuration")
	}
	sd, err := windows.GetSecurityInfo(s.Handle, windows.SE_SERVICE, windows.OWNER_SECURITY_INFORMATION|windows.GROUP_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil || sd == nil || !sd.IsValid() {
		return errors.Join(Mismatch("security"), err)
	}
	acl := sd.String()
	if acl == "" || s.security != "" && acl != s.security {
		return Mismatch("security")
	}
	s.security = acl
	status, err := s.Query()
	if err != nil || stopped && (status.State != svc.Stopped || status.ProcessId != 0) {
		return errors.Join(Mismatch("status"), err)
	}
	after, err := key.Stat()
	if err != nil || after.SubKeyCount != 0 || after.ValueCount != stat.ValueCount || !after.ModTime().Equal(stat.ModTime()) {
		return errors.Join(Mismatch("registry key"), err)
	}
	return nil
}

// Exact bytes matter: SCM string views can hide edits after a NUL.
func plainRegistration(c mgr.Config, names []string, get func(string, []byte) (int, uint32, error)) (differs string) {
	number := func(v uint32) []byte { return binary.LittleEndian.AppendUint32(nil, v) }
	stringValue := func(s string) []byte {
		var b []byte
		for _, u := range windows.StringToUTF16(s) {
			b = binary.LittleEndian.AppendUint16(b, u)
		}
		return b
	}
	type entry struct {
		kind uint32
		data []byte
	}
	values := map[string]entry{
		"Type":         {registry.DWORD, number(c.ServiceType)},
		"Start":        {registry.DWORD, number(c.StartType)},
		"ErrorControl": {registry.DWORD, number(c.ErrorControl)},
		"ImagePath":    {registry.EXPAND_SZ, stringValue(c.BinaryPathName)},
		"ObjectName":   {registry.SZ, stringValue(c.ServiceStartName)},
		"DisplayName":  {registry.SZ, stringValue(c.DisplayName)},
	}
	if c.SidType != windows.SERVICE_SID_TYPE_NONE {
		values["ServiceSidType"] = entry{registry.DWORD, number(c.SidType)}
	}
	for name, v := range values {
		buf := make([]byte, len(v.data))
		n, kind, err := get(name, buf)
		if err != nil || n != len(buf) || kind != v.kind || !bytes.Equal(buf, v.data) {
			return name
		}
	}
	for _, name := range names {
		if _, known := values[name]; !known {
			return name
		}
	}
	return ""
}
