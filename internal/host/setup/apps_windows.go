package setup

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	appsKey     = `Software\Microsoft\Windows\CurrentVersion\Uninstall\WinReiHost`
	appsReceipt = "installed-apps.dat"
	appsOwner   = "WinReiInstall"
)

var renameKey = windows.NewLazySystemDLL("advapi32.dll").NewProc("RegRenameKey")

// The packager sets this to the same version as the Host's version resource.
var displayVersion = "0.0.1-preview"

type appsEntry struct {
	root registry.Key
	path string
}

func appsStrings(image, version string) map[string]string {
	return map[string]string{
		"DisplayName":     "WinRei Host",
		"DisplayIcon":     image,
		"InstallLocation": filepath.Dir(image),
		"Publisher":       "WinRei",
		"DisplayVersion":  version,
		"UninstallString": `"` + image + `" --machine-remove`,
	}
}

func appsMarker(id, version string, image service.Installation) string {
	return id + " " + hex.EncodeToString(image.Digest[:]) + " " + version
}

// A successful update may leave a mapped backup for later cleanup.
// Distinguish it from an interrupted update that has not run yet.
func (a appsEntry) confirmed(image service.Installation) (bool, error) {
	key, err := registry.OpenKey(a.root, a.path, registry.READ)
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer key.Close()
	dir, _ := machinePaths(image.Path)
	id, err := appsID(dir)
	if err != nil {
		return false, err
	}
	marker, _, err := key.GetStringValue(appsOwner)
	return marker == appsMarker(id, displayVersion, image), err
}

// The first value binds the key to a random ID in the protected installation
// directory and records the version we wrote. Allow missing fields after an
// interruption, but never adopt another key or replace an edited field.
func appsVersion(key registry.Key, image, id string, staged bool) (string, error) {
	info, err := key.Stat()
	if err != nil || info.SubKeyCount != 0 || info.MaxValueLen > 2*260 || info.ValueCount > 9 {
		return "", errors.Join(service.ErrPreserved, err)
	}
	// Only a private staging name derived from our receipt can be
	// empty. An empty public key might have been created by someone else.
	if staged && info.ValueCount == 0 {
		return "", nil
	}
	marker, _, err := key.GetStringValue(appsOwner)
	tail, ok := strings.CutPrefix(marker, id+" ")
	version := tail // early preview markers have no image digest
	if hash, v, hasDigest := strings.Cut(tail, " "); hasDigest {
		digest, decodeErr := hex.DecodeString(hash)
		if decodeErr != nil || len(digest) != 32 {
			return "", service.ErrPreserved
		}
		version = v
	}
	if err != nil || id == "" || !ok || version == "" {
		return "", errors.Join(service.ErrPreserved, err)
	}
	fields := appsStrings(image, version)
	fields[appsOwner] = marker
	names, err := key.ReadValueNames(-1)
	if err != nil {
		return "", err
	}
	for _, name := range names {
		switch name {
		case "NoModify", "NoRepair":
			v, typ, err := key.GetIntegerValue(name)
			if err != nil || typ != registry.DWORD || v != 1 {
				return "", errors.Join(service.ErrPreserved, err)
			}
		default:
			want, known := fields[name]
			if ok, err := registration(key, name, want); !known || !ok || err != nil {
				return "", errors.Join(service.ErrPreserved, err)
			}
		}
	}
	return version, nil
}

func appsID(dir string) (string, error) {
	if _, err := os.Lstat(filepath.Join(dir, appsReceipt)); errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	id, err := readRecord(dir, appsReceipt)
	// rand.Text is base32 with at least 128 bits.
	if err != nil || len(id) < 26 || strings.Trim(string(id), "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567") != "" {
		return "", errors.Join(service.ErrPreserved, err)
	}
	return string(id), nil
}

func (a appsEntry) check(image string) error {
	return a.inspect(image, false)
}

func (a appsEntry) remove(image string) error {
	return a.inspect(image, true)
}

func (a appsEntry) inspect(image string, remove bool) (err error) {
	defer func() { err = at(service.StepRecords, err) }()
	dir, _ := machinePaths(image)
	id, err := appsID(dir)
	if err != nil {
		return err
	}
	path := a.path
	key, err := registry.OpenKey(a.root, path, registry.READ)
	if errors.Is(err, registry.ErrNotExist) && id != "" {
		path += "-" + id
		key, err = registry.OpenKey(a.root, path, registry.READ)
	}
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer key.Close()
	_, err = appsVersion(key, image, id, path != a.path)
	if err == nil && remove {
		err = registry.DeleteKey(a.root, path)
	}
	return err
}

func (a appsEntry) register(installed service.Installation, owner string) (err error) {
	defer func() { err = at(service.StepRecords, err) }()
	image := installed.Path
	dir, _ := machinePaths(image)
	id, err := appsID(dir)
	if err != nil {
		return err
	}
	if id == "" {
		// A short write must never publish an invalid ownership record.
		// Like the update receipt, .new is reserved for staging.
		tmp := filepath.Join(dir, appsReceipt+incoming)
		if err := os.Remove(tmp); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		id = rand.Text()
		if err := writeRecord(dir, appsReceipt+incoming, []byte(id), "O:"+owner+"D:P(A;;FA;;;SY)(A;;FA;;;"+owner+")"); err != nil {
			return err
		}
		dst := filepath.Join(dir, appsReceipt)
		if err := windows.MoveFileEx(windows.StringToUTF16Ptr(tmp), windows.StringToUTF16Ptr(dst), windows.MOVEFILE_WRITE_THROUGH); err != nil {
			return err
		}
	}
	key, err := registry.OpenKey(a.root, a.path, registry.READ|registry.SET_VALUE)
	staged := errors.Is(err, registry.ErrNotExist)
	if staged {
		// Publish the fixed key only once it can be identified after a crash.
		key, _, err = registry.CreateKey(a.root, a.path+"-"+id, registry.READ|registry.WRITE|windows.DELETE)
	}
	if err != nil {
		return err
	}
	defer key.Close()
	version, err := appsVersion(key, image, id, staged)
	if err != nil {
		return err
	}
	// Delete the old version before changing the marker, so a retry
	// never mistakes our interrupted update for a user edit.
	if version != "" && version != displayVersion {
		if err := key.DeleteValue("DisplayVersion"); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
	}
	if err := key.SetStringValue(appsOwner, appsMarker(id, displayVersion, installed)); err != nil {
		return err
	}
	if staged {
		// RegRenameKey refuses to overwrite a key that appeared meanwhile.
		name := windows.StringToUTF16Ptr(filepath.Base(a.path))
		if code, _, _ := renameKey.Call(uintptr(key), 0, uintptr(unsafe.Pointer(name))); code != 0 {
			return windows.Errno(code)
		}
	}
	for name, value := range appsStrings(image, displayVersion) {
		if err := key.SetStringValue(name, value); err != nil {
			return err
		}
	}
	for _, name := range []string{"NoModify", "NoRepair"} {
		if err := key.SetDWordValue(name, 1); err != nil {
			return err
		}
	}
	return nil
}
