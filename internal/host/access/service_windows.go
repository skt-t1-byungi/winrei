package access

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"github.com/skt-t1-byungi/winrei/internal/host/local"
	"golang.org/x/crypto/ssh"
	"golang.org/x/sys/windows"
)

// HostKeyFile is the protected machine key inside the ledger directory.
const HostKeyFile = "host-ed25519.dpapi"

const keyFile = HostKeyFile

// ErrHostKey separates a key protection failure from a ledger failure.
var ErrHostKey = errors.New("machine key unavailable")

// ServiceLedger is separate from the interactive user's preview policy.
// Keep it open until the listener and all associated connections stop.
type ServiceLedger struct {
	Policy  Policy
	HostKey ssh.Signer
	root    *os.File
	secret  ed25519.PrivateKey
	consent *Consent
}

func (l *ServiceLedger) Close() error {
	l.consent.close()
	clear(l.secret)
	l.HostKey = nil
	return l.root.Close()
}

// OpenServiceLedger never provisions keys or imports an interactive grant.
func OpenServiceLedger(dir string) (*ServiceLedger, error) {
	return serviceLedger(dir, serviceSID(), false)
}

// CreateServiceHostKey is an explicit, create-only installation step.
// An existing or damaged key must never trigger automatic replacement.
func CreateServiceHostKey(dir string) error {
	_, err := serviceLedger(dir, serviceSID(), true)
	return err
}

func serviceSID() *windows.SID {
	var session uint32
	if windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &session) != nil || session != 0 {
		return nil
	}
	sid, _, _, err := windows.LookupSID("", "NT SERVICE\\WinReiHost")
	if err != nil {
		return nil
	}
	current, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil || !current.User.Sid.Equals(sid) {
		return nil
	}
	return sid
}

func serviceLedger(dir string, owner *windows.SID, create bool) (*ServiceLedger, error) {
	if owner == nil || !filepath.IsAbs(dir) || filepath.Clean(dir) != dir || len(filepath.VolumeName(dir)) != 2 || len(dir) <= 3 || strings.Contains(dir[2:], ":") {
		return nil, ErrDenied
	}
	volume, err := windows.UTF16PtrFromString(dir[:3])
	if err != nil || windows.GetDriveType(volume) != windows.DRIVE_FIXED {
		return nil, ErrDenied
	}
	root, err := secureFile(0, "\\??\\"+dir, owner, false)
	if err != nil {
		return nil, ErrDenied
	}
	keep := false
	defer func() {
		if !keep {
			root.Close()
		}
	}()
	// Prevent aliases or Win32 path normalization from resolving subsequent
	// policy reads to a different directory than the one checked above.
	buf := make([]uint16, len(dir)+8)
	n, err := windows.GetFinalPathNameByHandle(windows.Handle(root.Fd()), &buf[0], uint32(len(buf)), 0)
	if err != nil || n >= uint32(len(buf)) || !strings.EqualFold(windows.UTF16ToString(buf[:n]), "\\\\?\\"+dir) {
		return nil, ErrDenied
	}
	policy := Policy{Dir: dir}
	// Initialize the policy under the service identity before provisioning.
	// Verify the actual records and lock files too, never just the parent.
	for _, name := range []string{"access.lock", "records.lock", "access.dat"} {
		f, err := secureFile(windows.Handle(root.Fd()), name, owner, false)
		if err != nil {
			return nil, ErrDenied
		}
		f.Close()
	}
	state, err := policy.Snapshot()
	if err != nil {
		return nil, ErrDenied
	}
	private, err := hostKey(root, owner, state.Device, create)
	if err != nil {
		return nil, errors.Join(ErrDenied, ErrHostKey, err)
	}
	if create {
		return nil, nil
	}
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		clear(private)
		return nil, ErrDenied
	}
	keep = true
	prompt := &Consent{pair: &Pairing{Policy: policy}, device: state.Device, host: signer.PublicKey().Marshal(), newCode: randomCode}
	return &ServiceLedger{Policy: policy, HostKey: signer, root: root, secret: private, consent: prompt}, nil
}

// Open a local directory or one fixed leaf without following reparse points.
// Hold the directory against renames for the lifetime of the service.
func secureFile(root windows.Handle, path string, owner *windows.SID, create bool) (*os.File, error) {
	name, err := windows.NewNTUnicodeString(path)
	if err != nil {
		return nil, err
	}
	a := windows.OBJECT_ATTRIBUTES{RootDirectory: root, ObjectName: name, Attributes: windows.OBJ_DONT_REPARSE | windows.OBJ_CASE_INSENSITIVE}
	a.Length = uint32(unsafe.Sizeof(a))
	mode, share := uint32(windows.FILE_GENERIC_READ), uint32(windows.FILE_SHARE_READ)
	kind, disposition := uint32(windows.FILE_NON_DIRECTORY_FILE), uint32(windows.FILE_OPEN)
	if root == 0 {
		kind = windows.FILE_DIRECTORY_FILE
		share |= windows.FILE_SHARE_WRITE
	}
	if create {
		mode |= windows.FILE_GENERIC_WRITE
		disposition = windows.FILE_CREATE
	}
	var h windows.Handle
	if err = windows.NtCreateFile(&h, mode, &a, &windows.IO_STATUS_BLOCK{}, nil, 0, share, disposition, kind|windows.FILE_SYNCHRONOUS_IO_NONALERT, 0, 0); err != nil {
		return nil, err
	}
	var info windows.ByHandleFileInformation
	sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil || !restricted(sd, owner, root == 0) || windows.GetFileInformationByHandle(h, &info) != nil || info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || root != 0 && (info.NumberOfLinks != 1 || !local.SingleStream(h)) {
		windows.CloseHandle(h)
		return nil, ErrDenied
	}
	return os.NewFile(uintptr(h), path), nil
}

// Require the installation ACL exactly. A protected directory creates
// service-only child files. Extra, inherited directory, or partial grants
// require explicit repair, even if the current process can read the file.
func restricted(sd *windows.SECURITY_DESCRIPTOR, service *windows.SID, dir bool) bool {
	if sd == nil || !sd.IsValid() {
		return false
	}
	owner, _, err := sd.Owner()
	if err != nil || owner == nil || !owner.Equals(service) && !owner.IsWellKnown(windows.WinLocalSystemSid) {
		return false
	}
	flags, _, err := sd.Control()
	if err != nil || dir && flags&windows.SE_DACL_PROTECTED == 0 {
		return false
	}
	acl, _, err := sd.DACL()
	if err != nil || acl == nil || acl.AceCount != 2 {
		return false
	}
	var svc, system bool
	const fileAllAccess = 0x1f01ff
	for i := range uint32(acl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if windows.GetAce(acl, i, &ace) != nil || ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE || ace.Mask != fileAllAccess {
			return false
		}
		f := ace.Header.AceFlags
		if dir && f != windows.OBJECT_INHERIT_ACE|windows.CONTAINER_INHERIT_ACE || !dir && f != 0 && f != windows.INHERITED_ACE {
			return false
		}
		id := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		if id.Equals(service) {
			svc = true
		} else if id.IsWellKnown(windows.WinLocalSystemSid) {
			system = true
		}
	}
	return svc && system
}

// DPAPI runs as the service virtual account, without LOCAL_MACHINE or UI.
// Bind ciphertext to this installation. Never place plaintext on disk.
func hostKey(root *os.File, owner *windows.SID, device string, create bool) (ed25519.PrivateKey, error) {
	tag := []byte("WinReiHost/" + keyFile + "/" + device)
	entropy := windows.DataBlob{Size: uint32(len(tag)), Data: &tag[0]}
	var out windows.DataBlob
	if create {
		var seed [ed25519.SeedSize]byte
		defer clear(seed[:])
		rand.Read(seed[:])
		in := windows.DataBlob{Size: uint32(len(seed)), Data: &seed[0]}
		if err := windows.CryptProtectData(&in, nil, &entropy, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
			return nil, err
		}
		defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
		f, err := secureFile(windows.Handle(root.Fd()), keyFile, owner, true)
		if err != nil {
			return nil, err
		}
		if _, err = f.Write(unsafe.Slice(out.Data, out.Size)); err == nil {
			err = f.Sync()
		}
		if e := f.Close(); err == nil {
			err = e
		}
		return nil, err
	}
	f, err := secureFile(windows.Handle(root.Fd()), keyFile, owner, false)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	const limit = 64 << 10
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(b) == 0 || len(b) > limit {
		return nil, ErrDenied
	}
	in := windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
	if err = windows.CryptUnprotectData(&in, nil, &entropy, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	seed := unsafe.Slice(out.Data, out.Size)
	defer clear(seed)
	if len(seed) != ed25519.SeedSize {
		return nil, ErrDenied
	}
	return ed25519.NewKeyFromSeed(seed), nil
}
