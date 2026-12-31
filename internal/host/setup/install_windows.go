package setup

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unsafe"

	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/prereq"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/discovery"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	ErrInstalled = errors.New("a WinRei Host installation or service already exists")
	ErrPorts     = errors.New("port 49731 or 49732 is in use")
	ErrDeclined  = errors.New("setup was not approved")
	ErrChanged   = errors.New("the network, account or program changed during setup")
	ErrLeftover  = errors.New("some WinRei files could not be removed")
	ErrUndone    = errors.New("setup failed and was undone")
	ErrManual    = errors.New("manual cleanup needed")
)

// at names the step that failed for the error number. Something that setup
// can't prove to be WinRei's counts as that, wherever it turned up.
func at(step service.Step, err error) error {
	if errors.Is(err, service.ErrPreserved) {
		step = service.StepRecords
	}
	return service.At(step, err)
}

// Plan is everything setup will do, computed without changing anything.
type Plan struct {
	Selection
	AccountName   string // local display only
	Administrator bool
	Address       netip.Addr
	Digest        [sha256.Size]byte
	Dir           string
	Rules         [2]Rule
}

func (p Plan) Image() string { return filepath.Join(p.Dir, "WinReiHost.exe") }

// NewPlan selects the account signed in to this session, even if another
// administrator approved the elevation, and the network in use now.
func NewPlan(ctx context.Context) (Plan, error) {
	p := Plan{}
	sid, name, err := sessionAccount()
	if err != nil {
		return p, at(service.StepPlan, err)
	}
	route, err := CurrentRoute()
	if err != nil {
		return p, at(service.StepRoute, err)
	}
	iface, err := net.InterfaceByIndex(int(route.Link.Index))
	if err != nil {
		return p, at(service.StepRoute, err)
	}
	root, err := machineRoot()
	if err != nil {
		return p, at(service.StepPlan, err)
	}
	exe, err := os.Executable()
	if err != nil {
		return p, at(service.StepPlan, err)
	}
	if p.Digest, err = digest(exe); err != nil {
		return p, at(service.StepPlan, err)
	}
	p.Selection = Selection{Account: sid.String(), Name: "Windows PC", Network: route.Network()}
	p.AccountName, p.Administrator, p.Address, p.Dir = name, administrator(sid), route.Link.Address, filepath.Dir(root)
	p.Rules = firewallRules(p.Network, iface.Name, p.Image())
	if err := p.check(ctx, systemShell); err != nil {
		return p, err
	}
	return p, machineInstaller().checkEntries(p.Image(), p.Account)
}

// check finds conflicts before anyone is asked to approve.
func (p Plan) check(ctx context.Context, run powershell) error {
	if _, err := p.encode(); err != nil {
		return at(service.StepPlan, err)
	}
	if _, err := os.Lstat(p.Dir); !errors.Is(err, os.ErrNotExist) {
		return at(service.StepInstalled, ErrInstalled)
	}
	if present, err := service.Present(); err != nil || present {
		return at(service.StepInstalled, errors.Join(ErrInstalled, err))
	}
	if err := discovery.PortsFree(p.Address); err != nil {
		return at(service.StepPorts, errors.Join(ErrPorts, err))
	}
	return checkFirewall(ctx, run, p.Rules)
}

type controls interface {
	Provision(context.Context) error
	Automatic() error
	Start(context.Context) error
	Stop(context.Context) error
	Running() (bool, error)
	Remove(context.Context) error
}

type installer struct {
	run      powershell
	stage    stageDisabled
	identity func() (*windows.SID, error)
	control  func(service.Installation) controls
	owner    string // of machine files, as an SDDL SID
	login    loginEntry
	apps     appsEntry
	// Only the installed program needs Windows to retire a running image.
	retire    func(string) error
	keepImage string // approved destination for an unverified legacy replacement
}

func machineInstaller() installer {
	return installer{
		run: systemShell, stage: service.StageDisabled, identity: virtualSID,
		control: func(i service.Installation) controls { return service.Controls{Image: i} },
		owner:   "BA",
		apps:    appsEntry{registry.LOCAL_MACHINE, appsKey},
		login:   loginEntry{registry.LOCAL_MACHINE, `Software\Microsoft\Windows\CurrentVersion\Run`},
	}
}

// Install runs elevated. approve can show the plan, if the user has not
// agreed yet. Any failure after that removes everything this call added, or
// reports what stayed.
func Install(ctx context.Context, approve func(Plan) bool) error {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return at(service.StepElevate, access.ErrDenied)
	}
	p, err := NewPlan(ctx)
	if err != nil {
		return err
	}
	if approve == nil || !approve(p) {
		return ErrDeclined
	}
	again, err := NewPlan(ctx)
	if err != nil {
		return err
	}
	if again != p {
		return at(service.StepChanged, ErrChanged)
	}
	exe, err := os.Executable()
	if err != nil {
		return at(service.StepPlan, err)
	}
	return machineInstaller().install(ctx, p, exe)
}

func (in installer) install(ctx context.Context, p Plan, source string) (err error) {
	if err := in.checkEntries(p.Image(), p.Account); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	image := service.Installation{Path: p.Image(), Digest: p.Digest}
	machine, receipt := machinePaths(image.Path)
	acl := "O:" + in.owner + "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;" + in.owner + ")(A;OICI;FRFX;;;BU)"
	dir, err := machineFile(p.Dir, acl, true)
	if err != nil {
		return at(service.StepFiles, err)
	}
	// The directory is new and ours, so everything below can be undone, even
	// after a timeout. Release it first.
	defer func() {
		dir.Close()
		if err != nil {
			_, unrecorded := os.Lstat(receipt)
			undo := in.remove(context.WithoutCancel(ctx), image)
			switch {
			case undo == nil:
				undo = ErrUndone
			case errors.Is(unrecorded, os.ErrNotExist):
				// --machine-remove would refuse without the receipt.
				undo = errors.Join(undo, ErrManual)
			}
			err = errors.Join(err, undo)
		}
	}()
	if err = deploy(source, image, imageFileACL(in.owner)); err != nil {
		return at(service.StepFiles, err)
	}
	if err = stageMachine(ctx, machine, p.Digest, p.Selection, func() bool { return true }, in.stage, in.identity, in.owner); err != nil {
		return at(service.StepService, err)
	}
	if err = addFirewall(ctx, in.run, p.Rules); err != nil {
		return err
	}
	control := in.control(image)
	if err = control.Provision(ctx); err != nil {
		return at(service.StepService, err)
	}
	if err = control.Start(ctx); err != nil {
		return at(service.StepService, err)
	}
	if err := in.enableLogin(image, p.Account); err != nil {
		return err
	}
	return in.apps.register(image, in.owner)
}

func (in installer) checkEntries(image, account string) error {
	if err := in.login.check(image, account); err != nil {
		return err
	}
	return in.apps.check(image)
}

func imageFileACL(owner string) string {
	return "O:" + owner + "D:P(A;;FA;;;SY)(A;;FA;;;" + owner + ")(A;;FRFX;;;BU)"
}

func deploy(source string, image service.Installation, acl string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := machineFile(image.Path, acl, false)
	if err != nil {
		return err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(out, h), in)
	if err = errors.Join(err, out.Sync(), out.Close()); err != nil {
		return err
	}
	if [sha256.Size]byte(h.Sum(nil)) != image.Digest {
		return ErrChanged
	}
	return nil
}

// Remove runs elevated. It also finishes a removal that stopped halfway.
func Remove(ctx context.Context, approve func(dir, backup string, activity Activity) bool) error {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return at(service.StepElevate, access.ErrDenied)
	}
	root, err := machineRoot()
	if err != nil {
		return at(service.StepPlan, err)
	}
	image, err := installation(root, service.Present)
	if err != nil {
		return at(service.StepRecords, err)
	}
	in := machineInstaller()
	if err := in.apps.check(image.Path); err != nil {
		return err
	}
	if err := in.login.checkRemoval(image.Path); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return at(service.StepPlan, err)
	}
	installed := strings.EqualFold(exe, image.Path)
	if _, e := os.Lstat(image.Path); installed || !errors.Is(e, os.ErrNotExist) {
		in.keepImage, err = removalBackup(image, !installed)
		if err != nil {
			return err
		}
	}
	if installed {
		in.retire = deleteOnRestart
	}
	machine, _ := loadMachine(root)
	// An absent selection (e.g. final cleanup on a retry) has no usable SID.
	if err := confirmRemoval(filepath.Dir(root), func() Activity { return workerActivity(machine.SID) }, func(dir string, activity Activity) bool {
		return approve != nil && approve(dir, in.keepImage, activity)
	}); err != nil {
		return err
	}
	return in.remove(ctx, image)
}

// A job can start while the user reads the warning. Never act on an earlier
// idle result after it has become uncertain.
func confirmRemoval(dir string, check func() Activity, approve func(string, Activity) bool) error {
	before := check()
	if before == ActivityBusy {
		return service.At(service.StepBusy, ErrChanged)
	}
	if approve == nil || !approve(dir, before) {
		return ErrDeclined
	}
	after := check()
	if after == ActivityBusy {
		return service.At(service.StepBusy, ErrChanged)
	}
	if before == ActivityIdle && after != ActivityIdle {
		return service.At(service.StepChanged, ErrChanged)
	}
	return nil
}

// installation identifies what to remove. Without a receipt only the end of
// an interrupted removal qualifies: no service, no program, no ledger.
func installation(root string, present func() (bool, error)) (service.Installation, error) {
	image := service.Installation{Path: filepath.Join(filepath.Dir(root), "WinReiHost.exe")}
	digest, err := readRecord(root, stageReceipt)
	if err == nil && len(digest) == len(image.Digest) {
		image.Digest = [sha256.Size]byte(digest)
		return image, nil
	}
	for _, name := range []string{filepath.Join(root, stageReceipt), image.Path, filepath.Join(root, "Ledger")} {
		if _, e := os.Lstat(name); !errors.Is(e, os.ErrNotExist) {
			return image, errors.Join(service.ErrPreserved, err)
		}
	}
	if here, e := present(); e != nil || here {
		return image, errors.Join(service.ErrPreserved, e)
	}
	return image, nil
}

// remove closes the network first, then the service, then known files. It
// never lists a directory to decide what to delete. An unknown file keeps
// its directory and is reported. The receipt goes last, and only after
// everything before it, so the same command can finish the work later.
func (in installer) remove(ctx context.Context, image service.Installation) error {
	err := removeFirewall(ctx, in.run)
	// Stop the service even if a rule stays, so nothing listens behind it.
	limited, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if err = errors.Join(err, at(service.StepService, in.control(image).Remove(limited))); err != nil {
		return errors.Join(err, ErrLeftover)
	}
	done, err := restorePrivilege()
	if err != nil {
		return errors.Join(at(service.StepDelete, err), ErrLeftover)
	}
	defer done()
	machine, receipt := machinePaths(image.Path)
	ledger := filepath.Join(machine, "Ledger")
	if err := in.login.remove(image.Path); err != nil {
		return errors.Join(ErrLeftover, err)
	}
	for _, name := range []string{
		filepath.Join(ledger, access.HostKeyFile), filepath.Join(ledger, "access.dat"), filepath.Join(ledger, "access.lock"), filepath.Join(ledger, "records.lock"), ledger,
	} {
		if err := discard(ctx, name); err != nil {
			return deletionError(err)
		}
	}
	if err := in.removeProgram(ctx, image); err != nil {
		return deletionError(err)
	}
	// Keep the pending receipt and previous EXE until the running image is
	// gone. A failed removal during an interrupted update still needs both.
	for _, name := range slices.Concat(updateCopies(image.Path), []string{
		receipt + incoming, receipt + previous, filepath.Join(machine, appsReceipt+incoming), filepath.Join(machine, appsReceipt),
		filepath.Join(machine, loginReceipt), filepath.Join(machine, selectionFile), receipt, machine, filepath.Dir(image.Path),
	}) {
		if err := discard(ctx, name); err != nil {
			return deletionError(err)
		}
	}
	return nil
}

func deletionError(err error) error {
	if errors.Is(err, windows.ERROR_DIR_NOT_EMPTY) {
		err = errors.Join(ErrManual, err) // an unknown file stays on every try
	}
	return errors.Join(ErrLeftover, at(service.StepDelete, err))
}

// discard deletes one file or empty directory without following links. A
// helper that is just closing may hold its image for a moment.
func discard(ctx context.Context, name string) error {
	for try := 0; ; try++ {
		h, err := openDelete(name)
		if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
			return nil
		}
		if err == nil {
			remove := byte(1)
			err = errors.Join(windows.SetFileInformationByHandle(h, windows.FileDispositionInfo, &remove, 1), windows.CloseHandle(h))
			if err == nil {
				return nil
			}
		}
		if try == 20 || ctx.Err() != nil || errors.Is(err, windows.ERROR_DIR_NOT_EMPTY) {
			return fmt.Errorf("%s: %w", filepath.Base(name), err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// openDelete asks for nothing but deletion. CreateFile would also ask for the
// attributes, which the restore privilege does not grant.
func openDelete(name string) (windows.Handle, error) {
	if !filepath.IsAbs(name) {
		return 0, windows.ERROR_INVALID_NAME
	}
	path, err := windows.NewNTUnicodeString("\\??\\" + name)
	if err != nil {
		return 0, err
	}
	a := windows.OBJECT_ATTRIBUTES{ObjectName: path, Attributes: windows.OBJ_CASE_INSENSITIVE}
	a.Length = uint32(unsafe.Sizeof(a))
	var h windows.Handle
	err = windows.NtCreateFile(&h, windows.DELETE|windows.SYNCHRONIZE, &a, &windows.IO_STATUS_BLOCK{}, nil, 0,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, windows.FILE_OPEN,
		windows.FILE_OPEN_FOR_BACKUP_INTENT|windows.FILE_OPEN_REPARSE_POINT|windows.FILE_SYNCHRONOUS_IO_NONALERT, 0, 0)
	if status, ok := errors.AsType[windows.NTStatus](err); ok {
		err = status.Errno()
	}
	return h, err
}

// restorePrivilege lets an administrator delete the ledger, whose files
// admit only the service. Without elevation it does nothing.
func restorePrivilege() (func(), error) {
	const name = "SeRestorePrivilege"
	none := func() {}
	if !windows.GetCurrentProcessToken().IsElevated() {
		return none, nil
	}
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &token); err != nil {
		return none, fmt.Errorf("%s: %w", name, err)
	}
	p := windows.Tokenprivileges{PrivilegeCount: 1}
	set := func(attributes uint32) error {
		p.Privileges[0].Attributes = attributes
		return windows.AdjustTokenPrivileges(token, false, &p, 0, nil, nil)
	}
	undo := func() { set(0); token.Close() }
	err := windows.LookupPrivilegeValue(nil, windows.StringToUTF16Ptr(name), &p.Privileges[0].Luid)
	if err == nil {
		err = set(windows.SE_PRIVILEGE_ENABLED)
	}
	// Windows reports success even if the token does not hold it.
	if err == nil && !enabled(token, p.Privileges[0].Luid) {
		err = windows.ERROR_PRIVILEGE_NOT_HELD
	}
	if err != nil {
		undo()
		return none, fmt.Errorf("%s: %w", name, err)
	}
	return undo, nil
}

func enabled(token windows.Token, privilege windows.LUID) bool {
	buf := make([]uint64, 512)
	size := uint32(len(buf) * 8)
	if windows.GetTokenInformation(token, windows.TokenPrivileges, (*byte)(unsafe.Pointer(&buf[0])), size, &size) != nil {
		return false
	}
	for _, p := range (*windows.Tokenprivileges)(unsafe.Pointer(&buf[0])).AllPrivileges() {
		if p.Luid == privilege {
			return p.Attributes&windows.SE_PRIVILEGE_ENABLED != 0
		}
	}
	return false
}

var (
	wtsQuery    = windows.NewLazySystemDLL("wtsapi32.dll").NewProc("WTSQuerySessionInformationW")
	localGroups = windows.NewLazySystemDLL("netapi32.dll").NewProc("NetUserGetLocalGroups")
)

// sessionAccount asks Windows who is signed in to this desktop session.
func sessionAccount() (*windows.SID, string, error) {
	var session uint32
	if err := windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &session); err != nil || session == 0 {
		return nil, "", ErrChanged
	}
	query := func(class uintptr) string {
		var s *uint16
		var n uint32
		ok, _, _ := wtsQuery.Call(0, uintptr(session), class, uintptr(unsafe.Pointer(&s)), uintptr(unsafe.Pointer(&n)))
		if ok == 0 || s == nil {
			return ""
		}
		defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(s)))
		return windows.UTF16PtrToString(s)
	}
	const userName, domainName = 5, 7
	user, domain := query(userName), query(domainName)
	if user == "" || domain == "" {
		return nil, "", ErrChanged
	}
	sid, _, kind, err := windows.LookupSID("", domain+`\`+user)
	if err != nil || kind != windows.SidTypeUser {
		return nil, "", errors.Join(ErrChanged, err)
	}
	return sid, user, nil
}

// administrator decides only which warning to show. Say yes if unsure.
func administrator(sid *windows.SID) bool {
	me, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err == nil && me.User.Sid.Equals(sid) {
		return prereq.Inspect().Identity != "standard"
	}
	user, domain, _, err := sid.LookupAccount("")
	if err != nil {
		return true
	}
	admins, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return true
	}
	group, _, _, err := admins.LookupAccount("")
	if err != nil {
		return true
	}
	name := windows.StringToUTF16Ptr(domain + `\` + user)
	var buf *[1 << 16]*uint16
	var read, total uint32
	const indirect, everything = 1, ^uint32(0)
	if status, _, _ := localGroups.Call(0, uintptr(unsafe.Pointer(name)), 0, indirect, uintptr(unsafe.Pointer(&buf)), uintptr(everything), uintptr(unsafe.Pointer(&read)), uintptr(unsafe.Pointer(&total))); status != 0 || buf == nil {
		return true
	}
	defer windows.NetApiBufferFree((*byte)(unsafe.Pointer(buf)))
	for _, g := range buf[:min(int(read), len(buf))] {
		if windows.UTF16PtrToString(g) == group {
			return true
		}
	}
	return read != total
}
