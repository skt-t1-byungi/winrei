package workspace

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"unicode/utf8"
)

var ErrConflictChanged = errors.New("conflict changed; compare the latest versions")

// Comparison is transient. Store only the fingerprints in the activity log.
type Comparison struct {
	Mac, Windows     string
	Binary, TooLarge bool
	// The sizes stand in for the text of a file that is binary or too large.
	MacSize, WindowsSize int64
}

const reviewLimit = 256 << 10

type reviewBuffer struct{ b bytes.Buffer }

func (v *reviewBuffer) Write(p []byte) (int, error) {
	if len(p) > reviewLimit-v.b.Len() {
		return 0, ErrConflictChanged
	}
	return v.b.Write(p)
}
func (v *reviewBuffer) text(c *Comparison) string {
	if !utf8.Valid(v.b.Bytes()) || bytes.IndexByte(v.b.Bytes(), 0) >= 0 {
		c.Binary = true
		return ""
	}
	return v.b.String()
}

func unchanged(m Manifest, inv Inventory, selected []Conflict) error {
	files := Index(m.Files)
	if err := validateInventory(files, inv); err != nil {
		return err
	}
	for _, c := range selected {
		if !c.matches(Conflict{m.WorkspaceID, c.Path, optional(inv.Owned, c.Path), optional(files, c.Path), optional(inv.Current, c.Path)}) {
			return ErrConflictChanged
		}
	}
	return nil
}

// Review reads the exact two versions shown in the receipt. Refuse stale
// metadata and bound even a peer that streams more than the advertised size.
func Review(ctx context.Context, opts Options, peer Peer, c Conflict) (Comparison, error) {
	var result Comparison
	err := withLease(ctx, opts, peer, func(root *os.Root, lease Lease, m Manifest) error {
		inv, err := lease.Inspect(ctx, m.Files)
		if err != nil {
			return err
		}
		if err = unchanged(m, inv, []Conflict{c}); err != nil {
			return err
		}
		noText := func() {
			result.Mac, result.Windows = "", ""
			if c.Mac != nil {
				result.MacSize = c.Mac.Size
			}
			if c.Windows != nil {
				result.WindowsSize = c.Windows.Size
			}
		}
		if (c.Mac != nil && c.Mac.Size > reviewLimit) || (c.Windows != nil && c.Windows.Size > reviewLimit) {
			result.TooLarge = true
			noText()
			return nil
		}
		if c.Windows != nil {
			if err = opts.checkAccess(); err != nil {
				return err
			}
			var remote reviewBuffer
			if err = lease.Read(ctx, *c.Windows, &remote); err != nil {
				return err
			}
			if int64(remote.b.Len()) != c.Windows.Size || fmt.Sprintf("%x", sha256.Sum256(remote.b.Bytes())) != c.Windows.SHA256 {
				return ErrConflictChanged
			}
			result.Windows = remote.text(&result)
		}
		if c.Mac != nil {
			var local reviewBuffer
			file, err := fingerprint(ctx, root, c.Path, &local, nil)
			if err != nil {
				return err
			}
			if file != *c.Mac {
				return ErrConflictChanged
			}
			result.Mac = local.text(&result)
		}
		if result.Binary {
			noText()
		}
		if err = opts.checkAccess(); err != nil {
			return err
		}
		return ctx.Err()
	})
	if err != nil {
		return Comparison{}, err
	}
	return result, nil
}

// ApplyMac commits only selected managed sources. The inventory preserves
// ownership of every untouched file, including unresolved remote edits. No
// file retirement, unrelated source sync or command launch is performed.
func ApplyMac(ctx context.Context, opts Options, peer Peer, selected []Conflict, record func() error) error {
	if len(selected) == 0 || record == nil {
		return ErrConflictChanged
	}
	return withLease(ctx, opts, peer, func(root *os.Root, lease Lease, m Manifest) error {
		// Inspect the existing ledger, without adding any foreign paths.
		inv, err := lease.Inspect(ctx, nil)
		if err != nil {
			return err
		}
		if err = unchanged(m, inv, selected); err != nil {
			return err
		}
		changes := ChangeSet{Before: inv}
		owned, current := maps.Clone(inv.Owned), maps.Clone(inv.Current)
		seen := map[string]bool{}
		for _, c := range selected {
			if c.Owned == nil || c.Mac == nil || seen[c.Path] || same(c.Windows, c.Owned) {
				return ErrConflictChanged
			}
			seen[c.Path] = true
			changes.UseMac = append(changes.UseMac, c.Path)
			owned[c.Path] = *c.Mac
			if !same(c.Mac, c.Windows) {
				changes.Send = append(changes.Send, *c.Mac)
			}
		}
		for _, name := range slices.Sorted(maps.Keys(owned)) {
			changes.Files = append(changes.Files, owned[name])
		}
		// A v1 upload must use the snapshot of the exact intended proposal.
		// Some peers can commit a selected subset while preserving unrelated
		// edits. Ask the peer to check this before sending a single byte.
		if reviewer, ok := lease.(interface {
			PrepareReview(context.Context, ChangeSet) error
		}); ok {
			if err := reviewer.PrepareReview(ctx, changes); err != nil {
				return err
			}
		}
		for _, f := range changes.Send {
			if err = stage(ctx, root, lease, f, opts.CheckAccess); err != nil {
				return err
			}
			if current == nil {
				current = make(map[string]File)
			}
			current[f.Path] = f
		}
		fresh, err := Preview(ctx, opts)
		if err != nil {
			return err
		}
		if err = unchanged(fresh, inv, selected); err != nil {
			return err
		}
		if err = opts.checkAccess(); err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		if err = lease.Commit(ctx, changes); err != nil {
			return err
		}
		if err := record(); err != nil {
			return err
		}
		after, err := lease.Inspect(ctx, nil)
		if err != nil {
			return err
		}
		if !maps.Equal(after.Owned, owned) || !maps.Equal(after.Current, current) {
			return ErrConflictChanged
		}
		return nil
	})
}
