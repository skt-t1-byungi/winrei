package setup

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"unsafe"

	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/local"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/discovery"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"golang.org/x/sys/windows"
)

// PrivateRule describes one inbound allow rule. It never authorizes or
// installs one. Revalidate the exact link, profile and approval before use.
// No wildcard, edge traversal, other service, subnet or address fallback.
type PrivateRule struct {
	Link                       discovery.Link
	Peer                       netip.Addr
	Service, Profile, Protocol string
	LocalPort                  uint16
}

const hostService = "WinReiHost"

func privateAddress(a netip.Addr) bool {
	return a.Zone() == "" && !a.Is4In6() && (a.IsPrivate() || netip.MustParsePrefix("100.64.0.0/10").Contains(a))
}

func FirewallPlan(link discovery.Link, peer netip.Addr) ([2]PrivateRule, error) {
	var rules [2]PrivateRule
	if link.Index == 0 || link.LUID == 0 || link.Network == (windows.GUID{}) ||
		!privateAddress(link.Address) || !privateAddress(peer) || peer == link.Address || peer.Is4() != link.Address.Is4() {
		return rules, discovery.ErrRouteDenied
	}
	for i, port := range [...]uint16{49731, 49732} {
		rules[i] = PrivateRule{link, peer, hostService, "Private", "TCP", port}
	}
	return rules, nil
}

func machineRoot() (string, error) {
	root, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil || !filepath.IsAbs(root) || len(filepath.VolumeName(root)) != 2 || filepath.Dir(root) != root[:3] {
		return "", ErrConflict
	}
	return filepath.Join(root, "WinRei", "Machine"), nil
}

func MachineLedgerDir() (string, error) {
	root, err := machineRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "Ledger"), nil
}

func virtualSID() (*windows.SID, error) {
	sid, _, _, err := windows.LookupSID("", "NT SERVICE\\"+hostService)
	if err != nil || sid == nil || !sid.IsValid() {
		return nil, access.ErrDenied
	}
	return sid, nil
}

// StageMachine is only for an explicitly approved privileged installer.
// An independent digest and an already deployed, trusted machine image are
// required. Never use this as a repair operation or a path to activation.
func StageMachine(ctx context.Context, digest [sha256.Size]byte, approve func() bool) error {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return access.ErrDenied
	}
	root, err := machineRoot()
	if err != nil {
		return err
	}
	return stageMachine(ctx, root, digest, approve, service.StageDisabled, virtualSID, "BA")
}

type stageDisabled func(context.Context, [32]byte, func(service.Installation) error) error

func stageMachine(ctx context.Context, root string, digest [32]byte, approve func() bool, stage stageDisabled, identity func() (*windows.SID, error), installer string) error {
	if digest == ([32]byte{}) || approve == nil {
		return access.ErrDenied
	}
	if _, err := os.Lstat(root); !errors.Is(err, os.ErrNotExist) {
		return service.ErrPreserved
	}
	if ctx.Err() != nil || !approve() {
		return access.ErrDenied
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// StageDisabled owns the only SCM creation handle. A callback error
	// requests guarded compensation before that handle is lost. Leave any
	// incomplete local evidence for review rather than deleting by name.
	return stage(ctx, digest, func(i service.Installation) error {
		if i.Digest != digest || i.Path != filepath.Join(filepath.Dir(root), "WinReiHost.exe") {
			return ErrConflict
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		sid, err := identity()
		if err != nil {
			return err
		}
		// Only SYSTEM and administrators can alter the receipt. The service
		// can read it and create its own protected ledger subdirectory.
		acl := "O:" + installer + "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;" + installer + ")(A;OICI;FRFX;;;" + sid.String() + ")(A;;0x4;;;" + sid.String() + ")"
		pin, err := machineFile(root, acl, true)
		if err != nil {
			return errors.Join(service.ErrPreserved, err)
		}
		defer pin.Close()
		if err = writeReceipt(root, digest, "O:"+installer+"D:P(A;;FA;;;SY)(A;;FA;;;"+installer+")(A;;FR;;;"+sid.String()+")"); err != nil {
			return errors.Join(service.ErrPreserved, err)
		}
		return ctx.Err()
	})
}

// Create a new object with its owner and ACL in place from the first
// handle. An empty ACL is only used to inspect an existing receipt.
// Never follow an ancestor junction or replace a pre-existing path.
func machineFile(path, acl string, directory bool) (*os.File, error) {
	var sd *windows.SECURITY_DESCRIPTOR
	mode, disposition := uint32(windows.FILE_GENERIC_READ), uint32(windows.FILE_OPEN)
	kind, share := uint32(windows.FILE_NON_DIRECTORY_FILE), uint32(windows.FILE_SHARE_READ)
	if acl != "" {
		var err error
		sd, err = windows.SecurityDescriptorFromString(acl)
		if err != nil {
			return nil, err
		}
		disposition = windows.FILE_CREATE
		if directory {
			kind = windows.FILE_DIRECTORY_FILE
			share |= windows.FILE_SHARE_WRITE
		} else {
			mode |= windows.FILE_GENERIC_WRITE
			share = 0
		}
	}
	name, err := windows.NewNTUnicodeString("\\??\\" + path)
	if err != nil {
		return nil, err
	}
	a := windows.OBJECT_ATTRIBUTES{ObjectName: name, Attributes: windows.OBJ_DONT_REPARSE | windows.OBJ_CASE_INSENSITIVE, SecurityDescriptor: sd}
	a.Length = uint32(unsafe.Sizeof(a))
	var h windows.Handle
	err = windows.NtCreateFile(&h, mode, &a, &windows.IO_STATUS_BLOCK{}, nil, 0,
		share, disposition, kind|windows.FILE_SYNCHRONOUS_IO_NONALERT, 0, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), path), nil
}

const stageReceipt = "disabled-service.dat"

// Keep only image identity. A receipt, even if exact, cannot authorize
// removal, automatic adoption, repair, or creation of a replacement key.
func writeReceipt(root string, digest [32]byte, acl string) error {
	f, err := machineFile(filepath.Join(root, stageReceipt), acl, false)
	if err != nil {
		return err
	}
	if _, err = f.Write(digest[:]); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return inspectReceipt(root, digest)
}

func inspectReceipt(root string, digest [32]byte) error {
	f, err := machineFile(filepath.Join(root, stageReceipt), "", false)
	if err != nil {
		return service.ErrPreserved
	}
	defer f.Close()
	h := windows.Handle(f.Fd())
	var info windows.ByHandleFileInformation
	if windows.GetFileInformationByHandle(h, &info) != nil || info.NumberOfLinks != 1 ||
		info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || !local.SingleStream(h) {
		return service.ErrPreserved
	}
	buf, err := io.ReadAll(io.LimitReader(f, int64(len(digest))+1))
	if err != nil || !bytes.Equal(buf, digest[:]) {
		return service.ErrPreserved
	}
	return nil
}

// InitializeMachineLedger runs once, under the actual service token, only
// during an approved provisioning action. Never invoke on ordinary startup.
// A crash, missing parent or existing ledger requires explicit review.
func InitializeMachineLedger(digest [32]byte) error {
	var session uint32
	if digest == ([32]byte{}) || windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &session) != nil || session != 0 {
		return access.ErrDenied
	}
	sid, err := virtualSID()
	user, e := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil || e != nil || !sid.Equals(user.User.Sid) {
		return access.ErrDenied
	}
	root, err := machineRoot()
	if err != nil {
		return err
	}
	return initLedger(root, digest, sid, access.CreateServiceHostKey)
}

func initLedger(root string, digest [32]byte, sid *windows.SID, provision func(string) error) error {
	if err := inspectReceipt(root, digest); err != nil {
		return err
	}
	dir := filepath.Join(root, "Ledger")
	id := sid.String()
	f, err := machineFile(dir, "O:"+id+"D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;"+id+")", true)
	if err != nil {
		return service.ErrPreserved
	}
	defer f.Close()
	p := access.Policy{Dir: dir}
	if err = p.Initialize(); err == nil {
		err = p.Pause(true)
	}
	if err == nil {
		err = provision(dir)
	}
	if err != nil {
		return errors.Join(service.ErrPreserved, err)
	}
	return nil
}
