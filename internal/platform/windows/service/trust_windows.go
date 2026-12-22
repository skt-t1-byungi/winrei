package service

import (
	"errors"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The service and the approved account run under different identities, so
// neither can open the other's process by default. Each side grants the
// other observation rights only: limited query and synchronize on the
// process, query on its token. No duplicate, memory, thread or terminate
// right ever crosses the boundary, in either direction.

// ExposeService lets one locally approved account recognize this service
// process. Call only in the service, before opening the launch endpoint.
func ExposeService(account *windows.SID) error {
	sid, err := serviceIdentity()
	if err != nil {
		return ErrHelper
	}
	return expose(windows.CurrentProcess(), sid, 0, account)
}

// exposeToService lets the service observe a process of the current login.
func exposeToService(process windows.Handle, owner *windows.SID, session uint32) error {
	sid, err := serviceIdentity()
	if err != nil {
		return ErrHelper
	}
	return expose(process, owner, session, sid)
}

func serviceIdentity() (*windows.SID, error) {
	sid, _, _, err := windows.LookupSID("", "NT SERVICE\\"+serviceName)
	return sid, err
}

func expose(process windows.Handle, owner *windows.SID, session uint32, reader *windows.SID) error {
	if owner == nil || !specificAccount(reader) {
		return ErrHelper
	}
	p, err := pinProcess(process)
	if err != nil {
		return ErrHelper
	}
	defer p.Close()
	if !matchesProcess(p, 0, session, owner) {
		return ErrHelper
	}
	var token windows.Token
	if err := windows.OpenProcessToken(process, windows.READ_CONTROL|windows.WRITE_DAC, &token); err != nil {
		return errors.Join(ErrHelper, err)
	}
	defer token.Close()
	if permit(windows.Handle(token), reader, windows.TOKEN_QUERY) != nil || permit(process, reader, peerRights) != nil {
		return ErrHelper
	}
	return nil
}

// specificAccount rejects groups such as Everyone, Users or Interactive.
// Only an individual account or service SID may be granted observation.
func specificAccount(sid *windows.SID) bool {
	if sid == nil || !sid.IsValid() {
		return false
	}
	id := sid.String()
	if strings.HasPrefix(id, "S-1-5-80-") { // NT SERVICE
		return strings.Count(id, "-") == 8
	}
	// Local, domain and Entra accounts. Their groups share the prefixes.
	// Fail closed if the type cannot be resolved locally.
	if !strings.HasPrefix(id, "S-1-5-21-") && !strings.HasPrefix(id, "S-1-12-1-") {
		return false
	}
	_, _, kind, err := sid.LookupAccount("")
	return err == nil && kind == windows.SidTypeUser
}

// permit merges one allow entry. Existing entries stay as they are. An
// absent DACL already grants everyone full access, so refuse to extend it.
func permit(object windows.Handle, reader *windows.SID, rights uint32) error {
	sd, err := windows.GetSecurityInfo(object, windows.SE_KERNEL_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	acl, _, err := sd.DACL()
	if err != nil || acl == nil {
		return ErrHelper
	}
	merged, err := windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{{
		AccessPermissions: windows.ACCESS_MASK(rights),
		AccessMode:        windows.GRANT_ACCESS,
		Inheritance:       windows.NO_INHERITANCE,
		Trustee: windows.TRUSTEE{
			TrusteeForm:  windows.TRUSTEE_IS_SID,
			TrusteeType:  windows.TRUSTEE_IS_UNKNOWN,
			TrusteeValue: windows.TrusteeValueFromSID(reader),
		},
	}}, acl)
	runtime.KeepAlive(reader) // the entry holds only a raw address
	if err != nil {
		return err
	}
	return windows.SetSecurityInfo(object, windows.SE_KERNEL_OBJECT, windows.DACL_SECURITY_INFORMATION, nil, nil, merged, nil)
}

// PinService finds the running service through the service manager, the
// only authority that maps the service name to a process. The second query
// happens while the process handle is held, so the ID cannot be reused:
// if it still names the running service, the handle is that service.
func PinService() (PinnedPeer, error) {
	sid, err := serviceIdentity()
	if err != nil {
		return nil, ErrHelper
	}
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return nil, ErrHelper
	}
	defer windows.CloseServiceHandle(m)
	h, err := windows.OpenService(m, windows.StringToUTF16Ptr(serviceName), windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return nil, ErrHelper
	}
	defer windows.CloseServiceHandle(h)
	return pinRunning(func() (uint32, error) {
		var s windows.SERVICE_STATUS_PROCESS
		var n uint32
		if err := windows.QueryServiceStatusEx(h, windows.SC_STATUS_PROCESS_INFO, (*byte)(unsafe.Pointer(&s)), uint32(unsafe.Sizeof(s)), &n); err != nil {
			return 0, err
		}
		if s.CurrentState != windows.SERVICE_RUNNING || s.ServiceType != windows.SERVICE_WIN32_OWN_PROCESS {
			return 0, ErrHelper
		}
		return s.ProcessId, nil
	}, sid, 0)
}

func pinRunning(query func() (uint32, error), sid *windows.SID, session uint32) (PinnedPeer, error) {
	return pinID(query, func(p Peer, id uint32) bool { return matchesProcess(p, id, session, sid) })
}

// pinID opens a process whose ID comes from an authority that keeps naming
// the same live process. Confirm again after opening, never before only.
func pinID(query func() (uint32, error), verify func(Peer, uint32) bool) (PinnedPeer, error) {
	id, err := query()
	if err != nil || id == 0 {
		return nil, ErrHelper
	}
	h, err := windows.OpenProcess(peerRights, false, id)
	if err != nil {
		return nil, ErrHelper
	}
	defer windows.CloseHandle(h)
	p, err := pinProcess(h)
	if err != nil {
		return nil, ErrHelper
	}
	if again, err := query(); err != nil || again != id || !verify(p, id) {
		p.Close()
		return nil, ErrHelper
	}
	return p, nil
}
