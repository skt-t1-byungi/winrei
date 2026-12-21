package service

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"github.com/skt-t1-byungi/winrei/internal/host/local"
	"golang.org/x/sys/windows"
)

var ErrImage = errors.New("untrusted service image")

// Pin both directories and the executable until SCM staging has finished.
// Never consume a user-supplied path, environment expansion, or tray copy.
func pinImage(digest [sha256.Size]byte) (string, func(), error) {
	root, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil || !filepath.IsAbs(root) || len(filepath.VolumeName(root)) != 2 ||
		filepath.Dir(root) != root[:3] || strings.ContainsAny(root[2:], "%\":") {
		return "", nil, ErrImage
	}
	volume, err := windows.UTF16PtrFromString(root[:3])
	if err != nil || windows.GetDriveType(volume) != windows.DRIVE_FIXED {
		return "", nil, ErrImage
	}
	trusted, _, _, err := windows.LookupSID("", "NT SERVICE\\TrustedInstaller")
	if err != nil {
		return "", nil, ErrImage
	}
	dir := filepath.Join(root, "WinRei")
	path := filepath.Join(dir, "WinReiHost.exe")
	var pins []*os.File
	release := func() {
		for _, f := range pins {
			f.Close()
		}
	}
	for _, name := range []string{root, dir, path} {
		f, err := pinPart(name, name != path)
		if err != nil {
			release()
			return "", nil, ErrImage
		}
		pins = append(pins, f)
		sd, err := windows.GetSecurityInfo(windows.Handle(f.Fd()), windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
		if err != nil || !imageACL(sd, trusted) {
			release()
			return "", nil, ErrImage
		}
	}
	h := sha256.New()
	n, err := io.Copy(h, pins[2])
	if err != nil || n == 0 || !bytes.Equal(h.Sum(nil), digest[:]) {
		release()
		return "", nil, ErrImage
	}
	return path, release, nil
}

func pinPart(name string, dir bool) (*os.File, error) {
	path, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, ErrImage
	}
	share, flags := uint32(windows.FILE_SHARE_READ), uint32(windows.FILE_FLAG_OPEN_REPARSE_POINT)
	if dir {
		share |= windows.FILE_SHARE_WRITE
		flags |= windows.FILE_FLAG_BACKUP_SEMANTICS
	}
	h, err := windows.CreateFile(path, windows.GENERIC_READ, share, nil, windows.OPEN_EXISTING, flags, 0)
	if err != nil {
		return nil, ErrImage
	}
	var info windows.ByHandleFileInformation
	buf := make([]uint16, len(name)+8)
	n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
	if err != nil || n >= uint32(len(buf)) || windows.UTF16ToString(buf[:n]) != "\\\\?\\"+name ||
		windows.GetFileInformationByHandle(h, &info) != nil || info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 ||
		(info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0) != dir ||
		!dir && (info.NumberOfLinks != 1 || !local.SingleStream(h)) {
		windows.CloseHandle(h)
		return nil, ErrImage
	}
	return os.NewFile(uintptr(h), name), nil
}

// Only system installation identities may own or write the image or its
// containers. Fail closed on unknown ACE types instead of emulating access.
func imageACL(sd *windows.SECURITY_DESCRIPTOR, installer *windows.SID) bool {
	if sd == nil || !sd.IsValid() {
		return false
	}
	trusted := func(id *windows.SID) bool {
		return id != nil && (id.IsWellKnown(windows.WinLocalSystemSid) ||
			id.IsWellKnown(windows.WinBuiltinAdministratorsSid) || installer != nil && id.Equals(installer))
	}
	owner, _, err := sd.Owner()
	if err != nil || !trusted(owner) {
		return false
	}
	acl, _, err := sd.DACL()
	if err != nil || acl == nil || acl.AceCount == 0 {
		return false
	}
	const readExecute = windows.FILE_GENERIC_READ | windows.FILE_GENERIC_EXECUTE
	for i := range uint32(acl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if windows.GetAce(acl, i, &ace) != nil || ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			return false
		}
		if ace.Header.AceFlags&windows.INHERIT_ONLY_ACE != 0 {
			continue
		}
		if ace.Mask&^readExecute != 0 && !trusted((*windows.SID)(unsafe.Pointer(&ace.SidStart))) {
			return false
		}
	}
	return true
}
