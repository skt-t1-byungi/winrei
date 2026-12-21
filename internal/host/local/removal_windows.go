package local

import (
	"errors"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// SingleStream reports whether verifying the default data stream covers
// all file data. Fail closed on additional streams and enumeration errors.
func SingleStream(h windows.Handle) bool {
	var info struct {
		Next, NameBytes  uint32
		Size, Allocation int64
		Name             [32]uint16
	}
	err := windows.GetFileInformationByHandleEx(h, windows.FileStreamInfo, (*byte)(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
	return err == nil && info.Next == 0 && windows.UTF16ToString(info.Name[:]) == "::$DATA"
}

// PinRemoval denies writers and renames until Close. Verify ownership through
// this handle before marking the same file for deletion with DeletePinned.
func PinRemoval(name string) (*os.File, error) {
	path, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(path, windows.GENERIC_READ|windows.DELETE, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		return nil, os.ErrNotExist
	}
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(h), name)
	var info windows.ByHandleFileInformation
	if windows.GetFileInformationByHandle(h, &info) != nil || info.NumberOfLinks != 1 ||
		info.FileAttributes&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_READONLY) != 0 || !SingleStream(h) {
		f.Close()
		return nil, os.ErrPermission
	}
	return f, nil
}

func DeletePinned(f *os.File) error {
	if !SingleStream(windows.Handle(f.Fd())) {
		return os.ErrPermission
	}
	remove := byte(1)
	return windows.SetFileInformationByHandle(windows.Handle(f.Fd()), windows.FileDispositionInfo, &remove, 1)
}
