package devices

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"time"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
)

var (
	ErrAddress       = errors.New("enter a hostname or IP address without a scheme, port or account")
	ErrCode          = errors.New("enter the six digits displayed by the Windows Host; if it says that a Mac you don't know connected, disconnect that one there")
	ErrExpired       = errors.New("pairing expired; request a new code on Windows")
	ErrProtocol      = errors.New("new PC pairing is unavailable in this build")
	ErrDenied        = errors.New("access denied; check approval and account permissions on Windows")
	errRefused       = fmt.Errorf("%w; this PC has no approval for this Mac", ErrDenied)
	ErrIdentity      = errors.New("another PC answered or its identity changed; pair again if you installed this PC again")
	ErrPaused        = errors.New("WinRei is paused; resume on Windows")
	ErrPairPaused    = fmt.Errorf("%w and pair again with a new code", ErrPaused)
	ErrOffline       = errors.New("PC offline; check the connection to the selected PC")
	ErrUnknown       = errors.New("authorization unknown; reconnect to the Windows Host")
	ErrCheckRequired = errors.New("readiness unconfirmed; run winrei inspect for the selected PC")
	ErrProbeUnknown  = errors.New("readiness command outcome unknown; check the Windows Host before running another check")
	ErrCommand       = errors.New("command check failed; verify command access on Windows")
	ErrTransfer      = errors.New("file check failed; verify transfer permissions and available space on Windows")
	ErrCredential    = errors.New("could not finish Keychain setup")
	ErrUntracked     = errors.New("registration incomplete. On Windows, remove only the entry you can identify as this attempt before trying again")
	ErrLocalRemoval  = errors.New("Windows confirmed the removal. This Mac still has to delete its key")
	ErrCleanup       = errors.New("test file cleanup failed; check the Host temporary directory")

	// ErrNoKey is about this Mac only. The PC may still accept the key.
	ErrNoKey error = noKey{}

	// The PC still accepts the stored key, so a new approval is unnecessary.
	errPaired = errors.New("already paired")

	// Only reported when the user's unlocked default keychain has no matching
	// item. This local result never proves remote revocation.
	errKeychainMissing = errors.New("approved credential not found in current keychain")
)

var (
	sixDigits = regexp.MustCompile(`^[0-9]{6}$`)
	dnsLabel  = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)
)

func validAddress(address string) bool {
	if ip, err := netip.ParseAddr(address); err == nil {
		return ip.Zone() == "" && !ip.IsUnspecified() && !ip.IsMulticast()
	}
	host := strings.TrimSuffix(address, ".")
	if len(host) > 253 || strings.Trim(host, "0123456789.") == "" {
		return false
	}
	for part := range strings.SplitSeq(host, ".") {
		if !dnsLabel.MatchString(part) {
			return false
		}
	}
	return true
}

func routeKey(address string) string {
	if ip, err := netip.ParseAddr(address); err == nil {
		return ip.Unmap().String()
	}
	return strings.ToLower(strings.TrimSuffix(address, "."))
}

// The synthetic enrollment backend is injected only in tests. Enrollment
// must bind one protected credential to one approved SSH host key, enforce
// attempt limits, expiry and replay protection, and never log the code.
// Reconnection, including rediscovery, must pin that key before authentication.
type backend interface {
	enroll(ctx context.Context, macID, address, code string) (approval, error)
	connect(context.Context, pairing) (session, error)
}

type approval struct {
	pairing
	expires  time.Time
	approved bool
}

// All methods use the same authenticated identity. The Host must recheck
// pause and permissions on every managed operation, including reused sessions.
type session interface {
	status(context.Context) (status, error)
	command(context.Context) error
	putTemp(ctx context.Context, name string, data []byte) error
	getTemp(ctx context.Context, name string) ([]byte, error)
	removeTemp(ctx context.Context, name string) error
	revoke(context.Context) error // success confirms this credential's remote removal
	close()
}

type status struct {
	id, hostKey, address string
	access, desktop, rdp string
}

// Never surface arbitrary backend errors: enrollment diagnostics in particular
// can contain secrets. Only return known recovery actions.
func safeError(err, fallback error) error {
	for _, known := range []error{context.Canceled, context.DeadlineExceeded, ErrCode, ErrExpired, ErrLocalNetwork, ErrIdentity, ErrPaused, ErrOffline, errRefused, ErrNoKey, ErrDenied, ErrPending, ErrCleanup, ErrProbeUnknown} {
		if errors.Is(err, known) {
			return known
		}
	}
	return fallback
}

// PairingAvailable reports whether this store can enroll a PC. Only the store
// of the current user can, because the key belongs in its Keychain.
func (s *Store) PairingAvailable() bool { return s.host != nil || s.exchange != nil }

type noKey struct{}

func (noKey) Error() string {
	return "this copy of WinRei cannot use its key for this PC; remove this Mac on the PC, and pair again to use it"
}
func (noKey) Is(err error) bool { return err == ErrDenied }

// Former is the stored PC at an address where the user is about to pair. Every
// Host starts with the same name, so the ID and the choices tell PCs apart.
type Former struct {
	Device
	Default  bool
	Projects []string // sorted
	// NoKey means that this copy of WinRei cannot use the stored key, so only
	// the user can remove it, on the PC.
	NoKey bool
}

// Stored tells before the code is used which PC a new one would replace. It
// is nil if there is none, or if several share the address. No PC is asked.
func (s *Store) Stored(address string) (*Former, error) {
	if !validAddress(address) {
		return nil, ErrAddress
	}
	cfg, err := s.read()
	if err != nil {
		return nil, err
	}
	p := cfg.onlyAt(address)
	if p == nil {
		return nil, nil
	}
	old := &Former{Device: p.shown(), Default: cfg.Default == p.ID, Projects: cfg.projectsFor(p.ID)}
	if s.credential != nil {
		_, err := s.config(context.Background(), *p)
		old.NoKey = errors.Is(err, ErrNoKey)
	}
	return old, nil
}

func (c *settings) onlyAt(address string) *pairing {
	var found *pairing
	for i := range c.Paired {
		p := &c.Paired[i]
		if p.pending() || routeKey(p.Address) != routeKey(address) {
			continue
		}
		if found != nil {
			return nil
		}
		found = p
	}
	return found
}

func (c *settings) projectsFor(id string) []string {
	var roots []string
	for root, target := range c.Projects {
		if target == id {
			roots = append(roots, root)
		}
	}
	slices.Sort(roots)
	return roots
}

// Paired is a PC that this Mac may use now, and what the user could not know
// before the code. It is filled even if the first readiness check failed.
type Paired struct {
	Device
	Kept     bool // nothing changed, because the stored key still works
	Replaced bool // the PC that was shown gave up its place
	// Twice means that the PC may still accept an older key of this Mac, which
	// is unusable here. Only the user can remove that entry, on the PC.
	Twice bool
}

// MacName is what the PC shows before this Mac has sent its real name. It lets
// the user tell this Mac from another one that used the code.
func (s *Store) MacName() (string, error) {
	id, err := s.MacID()
	return macName(id), err
}

// Pair trusts and stores the PC that proves the code from its screen. Nothing
// else is asked, so whoever knows the code can pose as that PC. It is also how
// a user repairs any connection, so no stored PC stands in its way. Only the
// one that Stored has shown, if any, may be replaced.
func (s *Store) Pair(ctx context.Context, address, code string, shown *Former) (Paired, error) {
	if !validAddress(address) {
		return Paired{}, ErrAddress
	}
	if !sixDigits.MatchString(code) {
		return Paired{}, ErrCode
	}
	if !s.PairingAvailable() {
		return Paired{}, ErrProtocol
	}
	if err := ctx.Err(); err != nil {
		return Paired{}, err
	}
	macID, err := s.MacID()
	if err != nil {
		return Paired{}, err
	}
	if s.host == nil {
		return s.register(ctx, macID, address, code, shown, proveGrant)
	}
	a, err := s.host.enroll(ctx, macID, address, code)
	if err != nil {
		return Paired{}, safeError(err, ErrDenied)
	}
	if !a.approved || !a.valid() || routeKey(a.Address) != routeKey(address) {
		return Paired{}, ErrDenied
	}
	a.Scope = rand.Text()
	next, err := s.settle(ctx, a.pairing, shown)
	if errors.Is(err, errPaired) {
		d, err := s.check(ctx, a.ID, "")
		return Paired{Device: d, Kept: true}, err
	}
	if err != nil {
		return Paired{}, err
	}
	pc, err := s.remember(ctx, macID, a.pairing, next, a.expires)
	if err != nil {
		return Paired{}, err
	}
	err = s.first(ctx, &pc)
	return pc, err
}

// first checks a PC right after it was saved. A failed check keeps it.
func (s *Store) first(ctx context.Context, pc *Paired) error {
	d, err := s.check(ctx, pc.ID, pc.Enrollment)
	if d.ID != "" {
		pc.Device = d
	}
	return err
}

// succession is what trusting a verified PC means for the stored ones.
type succession struct {
	repeats  string  // the same installation, whose stored key is finished
	replaces *Former // the installation and choices shown before the code
	leftover bool    // Windows may still accept the key of repeats
}

// settle runs once the exchange has proved which installation answers. It
// returns errPaired if Windows still accepts the key that is stored here.
func (s *Store) settle(ctx context.Context, pc pairing, shown *Former) (next succession, err error) {
	cfg, err := s.read()
	if err != nil {
		return next, err
	}
	// A PC that is already stored can't be another one installed again.
	for _, p := range cfg.Paired {
		if p.ID == pc.ID && p.HostKey == pc.HostKey {
			return s.again(ctx, p, pc.Address)
		}
		if p.ID == pc.ID || p.HostKey == pc.HostKey {
			return next, ErrIdentity
		}
	}
	var missing []pairing
	for _, p := range cfg.Paired {
		if p.pending() || routeKey(p.Address) != routeKey(pc.Address) {
			continue
		}
		address, conn, _ := s.elsewhere(ctx, p)
		if conn != nil {
			conn.close()
		}
		if address == "" {
			missing = append(missing, p)
		} else if err = s.move(p, address); err != nil {
			return next, err
		}
	}
	// With several, nobody can tell which one was installed again. Keep all.
	if len(missing) == 1 && shown != nil && missing[0].Scope == shown.Enrollment {
		next.replaces = shown
	}
	return next, ctx.Err()
}

// again handles a stored installation that shows a new code. Windows holds a
// second key beside the first, so find out what became of that one. A new key
// that stays unused lapses on Windows.
func (s *Store) again(ctx context.Context, p pairing, address string) (succession, error) {
	next := succession{repeats: p.Scope}
	conn, err := s.reach(ctx, p, address)
	switch {
	case errors.Is(err, errRefused): // removed on the PC
		return next, nil
	case errors.Is(err, ErrNoKey):
		next.leftover = true
		return next, nil
	case err != nil:
		return next, safeError(err, ErrDenied)
	}
	defer conn.close()
	if !p.pending() {
		return next, cmp.Or(s.move(p, address), errPaired)
	}
	// The user unpaired this PC and wants it back with a new key.
	if err := conn.revoke(ctx); err != nil {
		return next, safeError(err, ErrDenied)
	}
	return next, nil
}

func (s *Store) move(p pairing, address string) error {
	return s.update(func(c *settings) error {
		i := c.scope(p.Scope)
		if i < 0 || c.Paired[i].pending() {
			return ErrIdentity
		}
		c.Paired[i].Address = address
		return nil
	})
}

// remember publishes the approved PC. The pairing it replaces stays hidden
// with its key until Windows confirms the removal, if it ever can.
func (s *Store) remember(ctx context.Context, macID string, a pairing, next succession, expires time.Time) (Paired, error) {
	a.State, a.Desktop, a.RDP = "unknown", "unknown", "unknown"
	pc := Paired{Twice: next.leftover}
	var old, saved pairing
	err := s.update(func(cfg *settings) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if cfg.MacID != macID {
			return ErrIdentity
		}
		if !time.Now().Before(expires) {
			return ErrExpired
		}
		if i := cfg.scope(next.repeats); i >= 0 {
			old = cfg.Paired[i]
			a.Name, a.PCName = old.Name, old.PCName
			cfg.Paired = slices.Delete(cfg.Paired, i, i+1)
		}
		for _, p := range cfg.Paired {
			if p.ID == a.ID || p.HostKey == a.HostKey || p.Credential == a.Credential {
				return ErrIdentity
			}
		}
		// Another app or CLI may have moved the PC or changed its choices
		// during the exchange. Keep both PCs if the notice is now stale.
		p, shown := cfg.onlyAt(a.Address), next.replaces
		if shown != nil && p != nil && p.Scope == shown.Enrollment && p.ID == shown.ID &&
			(cfg.Default == p.ID) == shown.Default && slices.Equal(cfg.projectsFor(p.ID), shown.Projects) {
			p.State, p.Login, pc.Replaced = "revocation-pending", v1.Account{}, true
			a.Name = p.Name
			if cfg.Default == p.ID {
				cfg.Default = a.ID
			}
			for root, id := range cfg.Projects {
				if id == p.ID {
					cfg.Projects[root] = a.ID
				}
			}
		}
		// Commands that name no PC use the only one. Keep them there when a
		// second one comes, but never choose between several.
		others := cfg.list()
		cfg.Paired = append(cfg.Paired, a)
		if cfg.active(cfg.Default) == nil {
			switch len(others) {
			case 0:
				cfg.Default = a.ID
			case 1:
				cfg.Default = others[0].ID
			}
		}
		saved = a
		return nil
	})
	if err != nil {
		return Paired{}, err
	}
	if old.Scope != "" && !next.leftover {
		// Windows no longer accepts this key, so one that stays is harmless.
		old.RemoteRevoked = true
		_ = s.eraseCredential(old)
	}
	pc.Device, pc.Enrollment = saved.shown(), a.Scope
	return pc, nil
}

func (s *Store) connect(ctx context.Context, p pairing, capabilities ...string) (session, status, error) {
	var conn session
	var err error
	switch {
	case s.host != nil:
		conn, err = s.host.connect(ctx, p)
	case s.credential != nil:
		conn, err = s.connectSSH(ctx, p, capabilities)
	default:
		return nil, status{}, ErrProtocol
	}
	if err != nil {
		return nil, status{}, safeError(err, ErrUnknown)
	}
	st, err := conn.status(ctx)
	if err != nil {
		conn.close()
		return nil, status{}, safeError(err, ErrUnknown)
	}
	if st.id != p.ID || st.hostKey != p.HostKey || !validAddress(st.address) {
		conn.close()
		return nil, status{}, ErrIdentity
	}
	return conn, st, nil
}

func probe(ctx context.Context, conn session) (err error) {
	if err := conn.command(ctx); err != nil {
		return safeError(err, ErrCommand)
	}
	name := "winrei-" + rand.Text()
	data := []byte(rand.Text())
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		if conn.removeTemp(cleanup, name) != nil {
			err = errors.Join(err, ErrCleanup)
		}
	}()
	if err := conn.putTemp(ctx, name, bytes.Clone(data)); err != nil {
		return safeError(err, ErrTransfer)
	}
	got, err := conn.getTemp(ctx, name)
	if err != nil || !bytes.Equal(data, got) {
		return safeError(err, ErrTransfer)
	}
	return nil
}

func capability(value string) string {
	switch value {
	case "ready", "locked", "disconnected", "unavailable", "unsupported", "disabled":
		return value
	default:
		return "unknown"
	}
}

func (s *Store) readiness(ctx context.Context, p *pairing) error {
	p.Desktop, p.RDP = "unknown", "unknown"
	conn, st, err := s.connect(ctx, *p, "workspace", "foreground")
	if err != nil {
		return err
	}
	defer conn.close()
	p.Address, p.Desktop, p.RDP = st.address, capability(st.desktop), capability(st.rdp)
	// The PC only knows that Remote Desktop is turned on.
	if p.RDP == "ready" {
		switch {
		case s.answers == nil:
			p.RDP = "unknown"
		case !s.answers(ctx, p.Address):
			p.RDP = "unavailable"
		}
		if ctx.Err() != nil {
			p.RDP = "unknown"
		}
	}
	if err = st.authorized(); err != nil {
		return err
	}
	return probe(ctx, conn)
}

// Authorize authenticates a live status response without writing settings,
// starting commands or transferring probe files. Each operation must still
// enforce the same access and identity checks at the Host.
func (s *Store) Authorize(ctx context.Context, d Device) error {
	if d.Enrollment == "" {
		return ErrIdentity
	}
	_, err := s.live(ctx, d.ID, d.Enrollment)
	return err
}

// Live refreshes access and desktop status without a command, file write or
// settings change. A status response alone never promotes a PC to ready.
func (s *Store) Live(ctx context.Context, id string) (Device, error) {
	d, err := s.live(ctx, id, "")
	if err == nil && d.State != "ready" {
		d.State = "unknown"
		return d, ErrCheckRequired
	}
	return d, err
}

func (s *Store) live(ctx context.Context, id, enrollment string) (Device, error) {
	cfg, err := s.read()
	if err != nil {
		return Device{}, err
	}
	p, err := cfg.find(id)
	if err != nil {
		return Device{}, err
	}
	if enrollment != "" && p.Enrollment != enrollment {
		return Device{}, ErrIdentity
	}
	if p.pending() {
		return p.shown(), ErrPending
	}
	conn, st, err := s.connect(ctx, *p)
	if err != nil {
		return Device{}, err
	}
	defer conn.close()
	if err := s.checkBinding(*p); err != nil {
		return Device{}, err
	}
	d := p.shown()
	d.Address, d.Desktop, d.RDP = st.address, capability(st.desktop), capability(st.rdp)
	if d.RDP == "ready" && p.RDP != "ready" { // only Check tests the connection
		d.RDP = "unknown"
		if p.RDP == "unavailable" {
			d.RDP = p.RDP
		}
	}
	err = st.authorized()
	if err != nil {
		d.State = state(err)
	}
	return d, err
}

func (st status) authorized() error {
	switch st.access {
	case "allowed":
		return nil
	case "paused":
		return ErrPaused
	case "denied":
		return ErrDenied
	default:
		return ErrUnknown
	}
}

func state(err error) string {
	switch {
	case err == nil:
		return "ready"
	case errors.Is(err, ErrIdentity):
		return "identity-changed"
	case errors.Is(err, ErrPaused):
		return "paused"
	case errors.Is(err, ErrDenied):
		return "denied"
	case errors.Is(err, ErrOffline):
		return "offline"
	default:
		return "unknown"
	}
}

// Check refreshes capabilities for one exact ID. A successful check reports
// readiness at that instant only, never a grant for a future command.
func (s *Store) Check(ctx context.Context, id string) (Device, error) {
	d, err := s.check(ctx, id, "")
	if err != nil || s.names == nil || s.credential == nil {
		return d, err
	}
	if cfg, err := s.SSHConfig(ctx, d.ID, d.Enrollment); err == nil {
		name, login := s.names(ctx, cfg, false)
		s.learn(&d, name, login)
	}
	return d, nil
}

// learn stores what the PC calls itself and its account. Both are only hints for
// people, so nothing depends on whether they arrive or can be saved. What is
// missing stays as it is stored, because another check may have learned it.
func (s *Store) learn(d *Device, name string, login *v1.Account) {
	if !v1.ValidName(name) {
		name = ""
	}
	if login != nil && login.Name != "" && !v1.ValidName(login.Name) {
		login = nil
	}
	if (name == "" || name == d.PCName) && (login == nil || *login == d.Account) {
		return
	}
	_ = s.update(func(c *settings) error {
		i := c.scope(d.Enrollment)
		if i < 0 || c.Paired[i].pending() {
			return ErrNotFound
		}
		p := &c.Paired[i]
		if p.PCName = cmp.Or(name, p.PCName); login != nil {
			p.Login = *login
		}
		d.PCName, d.Account, d.Alias = p.PCName, p.Login, p.shown().Alias
		return nil
	})
}

func (s *Store) check(ctx context.Context, id, scope string) (Device, error) {
	cfg, err := s.read()
	if err != nil {
		return Device{}, err
	}
	p, err := cfg.find(id)
	if err != nil {
		return Device{}, err
	}
	if p.pending() {
		return p.shown(), ErrPending
	}
	if scope != "" && p.Scope != scope {
		return Device{}, ErrIdentity
	}
	before := *p
	checkErr := s.readiness(ctx, p)
	p.State, p.Checked = state(checkErr), time.Now().UTC().Truncate(time.Second)
	err = s.update(func(c *settings) error {
		current, err := c.find(id)
		if err != nil {
			return err
		}
		if current.pending() {
			return ErrPending
		}
		// A new name or the time of another check is no reason for doubt.
		p.Name, p.PCName, p.Login = current.Name, current.PCName, current.Login
		before.Name, before.PCName, before.Login, before.Checked = current.Name, current.PCName, current.Login, current.Checked
		if *current != before || c.MacID != cfg.MacID {
			return ErrUnknown
		}
		*current = *p
		return nil
	})
	if err != nil {
		return Device{}, err
	}
	return p.shown(), checkErr
}

// Revoke ends local use at once. ErrPending or ErrLocalRemoval means that Tidy
// finishes the rest. A project keeps its missing PC, so that another one cannot
// silently take its place. No other PC becomes the default.
func (s *Store) Revoke(ctx context.Context, id string) error {
	var target pairing
	err := s.update(func(c *settings) error {
		p, err := c.find(id)
		if err != nil {
			return err
		}
		p.State, p.Login = "revocation-pending", v1.Account{}
		if c.Default == id {
			c.Default = ""
		}
		target = *p
		return nil
	})
	if err != nil {
		return err
	}
	return s.finish(ctx, target)
}

// Tidy completes the removal of unpaired PCs that can be reached now. The user
// has already seen them go, so a failure only means another try later.
func (s *Store) Tidy(ctx context.Context) {
	cfg, err := s.read()
	if err != nil {
		return
	}
	for _, p := range cfg.Paired {
		if p.pending() && ctx.Err() == nil {
			_ = s.finish(ctx, p)
		}
	}
}

// finish may run in several WinRei processes at once. It names one key and one
// generation, so a repeated request cannot reach a newer approval.
func (s *Store) finish(ctx context.Context, target pairing) error {
	if !target.RemoteRevoked {
		// A pinned Host that refuses this key has already removed it, for
		// example on Windows or by an earlier revoke whose reply was lost.
		conn, _, err := s.connect(ctx, target)
		if errors.Is(err, ErrIdentity) {
			_, conn, err = s.elsewhere(ctx, target)
		}
		if err == nil {
			defer conn.close()
			if err = conn.revoke(ctx); err != nil {
				return errors.Join(ErrPending, safeError(err, ErrDenied))
			}
		} else if !errors.Is(err, errRefused) {
			return errors.Join(ErrPending, err)
		}
		// Record the acknowledgement before touching Keychain. Subsequent
		// cleanup attempts must not reconnect with a revoked credential.
		err = s.update(func(c *settings) error {
			if i := c.scope(target.Scope); i >= 0 {
				c.Paired[i].RemoteRevoked = true
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return s.update(func(c *settings) error {
		i := c.scope(target.Scope)
		if i < 0 {
			return nil
		}
		if err := s.eraseCredential(c.Paired[i]); err != nil {
			return err
		}
		c.Paired = slices.Delete(c.Paired, i, i+1)
		return nil
	})
}

// scope finds one exact pairing. A PC that was paired again has a new one.
func (c *settings) scope(scope string) int {
	return slices.IndexFunc(c.Paired, func(p pairing) bool { return p.Scope == scope })
}
