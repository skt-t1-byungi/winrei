package devices

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"time"
)

var (
	ErrAddress       = errors.New("enter a hostname or IP address without a scheme, port or account")
	ErrCode          = errors.New("enter the six digits displayed by the Windows Host")
	ErrExpired       = errors.New("pairing expired; request a new code on Windows")
	ErrProtocol      = errors.New("new PC pairing is unavailable in this build")
	ErrDenied        = errors.New("access denied; check approval and account permissions on Windows")
	errRefused       = fmt.Errorf("%w; this PC has no approval for this Mac", ErrDenied)
	ErrIdentity      = errors.New("PC identity or route conflict; verify the existing pairing before reconnecting")
	ErrPaused        = errors.New("WinRei is paused; resume on Windows")
	ErrOffline       = errors.New("PC offline; check the connection to the selected PC")
	ErrUnknown       = errors.New("authorization unknown; reconnect to the Windows Host")
	ErrCheckRequired = errors.New("readiness unconfirmed; run winrei inspect for the selected PC")
	ErrProbeUnknown  = errors.New("readiness command outcome unknown; check the Windows Host before running another check")
	ErrCommand       = errors.New("command check failed; verify command access on Windows")
	ErrTransfer      = errors.New("file check failed; verify transfer permissions and available space on Windows")
	ErrCredential    = errors.New("could not finish Keychain setup")
	ErrCheck         = errors.New("the PC shows other letters; decline there and start again with a new code")
	ErrUntracked     = errors.New("registration incomplete. Check Windows and remove any unused approval before trying again")
	ErrLocalRemoval  = errors.New("Windows confirmed removal. Restore access to the original Keychain and retry revoke on this Mac")
	ErrCleanup       = errors.New("test file cleanup failed; check the Host temporary directory")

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
	for _, known := range []error{context.Canceled, context.DeadlineExceeded, ErrCode, ErrCheck, ErrExpired, ErrLocalNetwork, ErrIdentity, ErrPaused, ErrOffline, errRefused, ErrDenied, ErrPending, ErrCleanup, ErrProbeUnknown} {
		if errors.Is(err, known) {
			return known
		}
	}
	return fallback
}

// PairingAvailable reports whether this store can enroll a PC. Only the store
// of the current user can, because the key belongs in its Keychain.
func (s *Store) PairingAvailable() bool { return s.host != nil || s.exchange != nil }

// Confirm shows the requesting name and the check value of one exchange. It
// returns nil only after the user has seen both on the PC. Anybody who knows
// the code can impersonate the PC, and nothing else on this Mac would notice.
type Confirm func(ctx context.Context, name, check string) error

// Pair trusts and stores the PC only after both the local comparison and the
// approval on Windows, in either order.
func (s *Store) Pair(ctx context.Context, address, code string, confirm Confirm) (Device, error) {
	if !validAddress(address) {
		return Device{}, ErrAddress
	}
	if !sixDigits.MatchString(code) {
		return Device{}, ErrCode
	}
	if !s.PairingAvailable() {
		return Device{}, ErrProtocol
	}
	if err := ctx.Err(); err != nil {
		return Device{}, err
	}
	// Don't request a second approval for a known route. Revalidate the
	// existing pairing instead. The update below also checks concurrent pairs.
	cfg, err := s.read()
	if err != nil {
		return Device{}, err
	}
	for _, p := range cfg.Paired {
		if routeKey(p.Address) == routeKey(address) {
			if p.State == "revocation-pending" {
				return Device{}, ErrPending
			}
			return Device{}, ErrIdentity
		}
	}
	macID, err := s.MacID()
	if err != nil {
		return Device{}, err
	}
	if s.host == nil {
		return s.register(ctx, macID, address, code, confirm, proveGrant)
	}
	a, err := s.host.enroll(ctx, macID, address, code)
	if err != nil {
		return Device{}, safeError(err, ErrDenied)
	}
	if !a.approved || !a.valid() || routeKey(a.Address) != routeKey(address) {
		return Device{}, ErrDenied
	}
	a.Scope = rand.Text()
	if err = s.remember(ctx, macID, a.pairing, a.expires); err != nil {
		return Device{}, err
	}
	return s.check(ctx, a.ID, a.Scope)
}

func (s *Store) remember(ctx context.Context, macID string, a pairing, expires time.Time) error {
	a.State, a.Desktop, a.RDP = "unknown", "unknown", "unknown"
	return s.update(func(cfg *settings) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if cfg.MacID != macID {
			return ErrIdentity
		}
		if !time.Now().Before(expires) {
			return ErrExpired
		}
		for _, p := range cfg.Paired {
			if p.ID == a.ID || routeKey(p.Address) == routeKey(a.Address) || p.HostKey == a.HostKey || p.Credential == a.Credential {
				return ErrIdentity
			}
		}
		cfg.Paired = append(cfg.Paired, a)
		return nil
	})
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
	if p.State == "revocation-pending" {
		return p.Device, ErrPending
	}
	conn, st, err := s.connect(ctx, *p)
	if err != nil {
		return Device{}, err
	}
	defer conn.close()
	if err := s.checkBinding(*p, st.address); err != nil {
		return Device{}, err
	}
	d := p.Device
	d.Address, d.Desktop, d.RDP = st.address, capability(st.desktop), capability(st.rdp)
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
	return s.check(ctx, id, "")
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
	if p.State == "revocation-pending" {
		return p.Device, ErrPending
	}
	if scope != "" && p.Scope != scope {
		return Device{}, ErrIdentity
	}
	before := *p
	checkErr := s.readiness(ctx, p)
	p.State = state(checkErr)
	err = s.update(func(c *settings) error {
		current, err := c.find(id)
		if err != nil {
			return err
		}
		if current.State == "revocation-pending" {
			return ErrPending
		}
		if *current != before || c.MacID != cfg.MacID {
			return ErrUnknown
		}
		if err := c.routeAvailable(id, p.Address); err != nil {
			return err
		}
		*current = *p
		return nil
	})
	if err != nil {
		return Device{}, err
	}
	return p.Device, checkErr
}

// Revoke disables local use first. After remote confirmation leave references
// to the missing ID in place so that another PC cannot silently take its place.
func (s *Store) Revoke(ctx context.Context, id string) error {
	var target pairing
	err := s.update(func(c *settings) error {
		p, err := c.find(id)
		if err != nil {
			return err
		}
		p.State = "revocation-pending"
		target = *p
		return nil
	})
	if err != nil {
		return err
	}
	if !target.RemoteRevoked {
		// A pinned Host that refuses this key has already removed it, for
		// example on Windows or by an earlier revoke whose reply was lost.
		conn, _, err := s.connect(ctx, target)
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
			i := slices.Index(c.Paired, target)
			if i < 0 {
				return ErrIdentity
			}
			target.RemoteRevoked = true
			c.Paired[i] = target
			return nil
		})
		if err != nil {
			return err
		}
	}
	return s.update(func(c *settings) error {
		i := slices.Index(c.Paired, target)
		if i < 0 {
			return ErrIdentity
		}
		if err := s.eraseCredential(target); err != nil {
			return err
		}
		c.Paired = slices.Delete(c.Paired, i, i+1)
		return nil
	})
}
