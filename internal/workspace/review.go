package workspace

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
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
		if !c.matches(Conflict{WorkspaceID: m.WorkspaceID, Path: c.Path, Owned: optional(inv.Owned, c.Path), Mac: optional(files, c.Path), Windows: optional(inv.Current, c.Path)}) {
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
