package workspace

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/skt-t1-byungi/winrei/internal/localfs"
)

// ErrFullSync is returned only before staging. Never repeat a commit in
// response to a missing acknowledgement or failed source recheck.
var ErrFullSync = errors.New("live update requires a full workspace inspection")

// ChangeLease permits only replacements of already owned files. A true
// response binds Commit to that exact base and proposal. Commit rechecks
// the old versions and verifies the new ones before publishing ownership.
type ChangeLease interface {
	Lease
	InspectChanges(context.Context, []File, []File) (bool, error)
}

// SyncChanges updates a watcher's private manifest, in its original order.
// Events select previously accepted entries, never new paths or deletions.
// The result verifies the edited files only. The caller owns the lease and
// must still perform regular full inspections, even under continuous edits.
func SyncChanges(ctx context.Context, opts Options, lease ChangeLease, base Manifest, paths []string) (Manifest, Verified, error) {
	if !opts.Live || opts.Replacing || opts.GrantLive || base.SelectionID == "" ||
		opts.LastVerified != base.InputID || len(paths) == 0 || len(paths) > 256 ||
		len(base.markers) != 0 || len(opts.Grants) != 0 {
		return Manifest{}, Verified{}, ErrFullSync
	}
	// Only bytes at these exact, known paths are candidates for upload.
	// Reject aliases, duplicate events and partial matches rather than
	// silently discarding any of the caller's dirty set.
	selected := make(map[string]bool, len(paths))
	for _, name := range paths {
		selected[name] = true
	}
	var indices []int
	for i, f := range base.Files {
		if selected[f.Path] {
			if (names{}).add(f.Path) != nil || (config{}).exclude(f.Path, false, false) != "" {
				return Manifest{}, Verified{}, ErrFullSync
			}
			indices = append(indices, i)
			delete(selected, f.Path)
		}
	}
	if len(indices) != len(paths) || InputID(base.Files) != base.InputID {
		return Manifest{}, Verified{}, ErrFullSync
	}
	dir, err := project(opts.Root)
	if err != nil {
		return Manifest{}, Verified{}, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return Manifest{}, Verified{}, err
	}
	defer root.Close()

	next := base
	next.Files = slices.Clone(base.Files)
	changes := ChangeSet{Files: next.Files}
	var total int64
	verify := func(first bool) error {
		if err := opts.checkAccess(); err != nil {
			return err
		}
		if err := base.checkChanges(ctx, root, opts, paths); err != nil {
			return err
		}
		for _, i := range indices {
			file, err := changedFile(ctx, root, opts, base.Files[i].Path)
			if err != nil {
				if first && errors.Is(err, ErrSourceChanged) {
					return ErrFullSync
				}
				return err
			}
			if file != next.Files[i] {
				if !first {
					return ErrSourceChanged
				}
				next.Files[i] = file
				changes.Send = append(changes.Send, file)
				total += file.Size
			}
		}
		return ctx.Err()
	}
	if err := verify(true); err != nil {
		return Manifest{}, Verified{}, err
	}
	next.InputID = InputID(next.Files)
	if opts.CheckInput != nil {
		if err := opts.CheckInput(next); err != nil {
			return Manifest{}, Verified{}, err
		}
	}
	if len(changes.Send) == 0 {
		return base, Verified{}, nil
	}
	ok, err := lease.InspectChanges(ctx, base.Files, next.Files)
	if err != nil {
		return Manifest{}, Verified{}, err
	}
	if !ok {
		return Manifest{}, Verified{}, ErrFullSync
	}
	// A live lease can wait behind another writer. Check both the Git
	// selection and the project identity again before any upload.
	if err := base.checkChanges(ctx, root, opts, paths); err != nil {
		return Manifest{}, Verified{}, err
	}
	for _, f := range changes.Send {
		check := func() error {
			if err := opts.checkAccess(); err != nil {
				return err
			}
			if err := base.beforeUpload(root, opts, f.Path); err != nil {
				return err
			}
			source, err := openEdit(root, f.Path, opts.WatchOutput)
			if err != nil {
				return err
			}
			return source.Close()
		}
		if err := stage(ctx, root, lease, f, opts.WatchOutput, check); err != nil {
			return Manifest{}, Verified{}, err
		}
	}
	if err := verify(false); err != nil {
		return Manifest{}, Verified{}, err
	}
	if err := lease.Commit(ctx, changes); err != nil {
		return Manifest{}, Verified{}, err
	}
	if err := verify(false); err != nil {
		return Manifest{}, Verified{}, err
	}
	return next, Verified{WorkspaceID: next.WorkspaceID, InputID: next.InputID, Architecture: next.Architecture, Sent: len(changes.Send), Bytes: total}, nil
}

// Revalidate the checkout, permission markers and Git selection at the same
// boundaries as a full live sync. Each Stage also checks rules after reading
// the private snapshot, including the index and the active branch.
func (m Manifest) checkChanges(ctx context.Context, root *os.Root, opts Options, paths []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	id, err := ID(opts)
	if err != nil || id != m.WorkspaceID {
		return ErrSelectionChanged
	}
	opened, err := root.Stat(".")
	current, statErr := os.Stat(opts.Root)
	if err != nil || statErr != nil || !os.SameFile(opened, current) {
		return ErrSelectionChanged
	}
	markers, err := permissionMarkers(opts, id)
	if err != nil || len(markers) != 0 {
		return ErrSelectionChanged
	}
	git, err := gitFiles(ctx, root.Name(), paths...)
	if err != nil {
		return err
	}
	if (git == nil) != (m.rules == nil) {
		return ErrSelectionChanged
	}
	if m.rules != nil {
		if err := m.rules.checkIgnoreRules(ctx, root.Name(), config{Exclude: m.exclude}); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
		for name, mark := range m.rules.marks {
			if got, err := ruleStamp(name); err != nil || got != mark {
				return ErrSelectionChanged
			}
		}
	}
	for _, name := range paths {
		if err := m.beforeUpload(root, opts, name); err != nil {
			return err
		}
		if git != nil && !git.contains(root, name) {
			return ErrSourceChanged
		}
	}
	return nil
}

// os.Root contains traversal, but a link to another directory within the
// project or a case-only rename can still alias a newly excluded path.
func openEdit(root *os.Root, name string, output os.FileInfo) (*os.File, error) {
	for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
		if _, err := root.Lstat(dir + "/.git"); !errors.Is(err, os.ErrNotExist) {
			return nil, ErrSourceChanged
		}
	}
	f, err := openExcept(root, name, output)
	if err != nil {
		return nil, sourceReadError(err)
	}
	if actual, err := localfs.FilePath(f); err != nil || actual != f.Name() {
		f.Close()
		return nil, ErrSourceChanged
	}
	return f, nil
}

func changedFile(ctx context.Context, root *os.Root, opts Options, name string) (File, error) {
	src, err := openEdit(root, name, opts.WatchOutput)
	if err != nil {
		return File{}, err
	}
	defer src.Close()
	var check detector
	file, err := fingerprintOpen(ctx, src, name, &check, nil)
	if err != nil {
		return File{}, sourceReadError(err)
	}
	if check.private || check.sensitive {
		return File{}, ErrSourceChanged
	}
	return file, nil
}

// WatchCandidates filters only names excluded at the last full inspection.
// A trailing slash identifies a directory event. Policy files, new names
// outside known outputs, and sensitive exclusions still need inspection.
// The periodic scan independently checks the entire selection.
func (m Manifest) WatchCandidates(ctx context.Context, root string, events []string) []string {
	if len(m.outputs) == 0 {
		return events
	}
	var keep, git []string
	for _, event := range events {
		name := strings.TrimSuffix(event, "/")
		if name == "." || !fs.ValidPath(name) {
			return events
		}
		lower := strings.ToLower(name)
		if lower == "winrei.yaml" || path.Base(lower) == ".gitignore" || strings.Contains("/"+lower+"/", "/.git/") {
			keep = append(keep, event)
			continue
		}
		p := name
		for p != "." && m.outputs[p] == "" {
			p = path.Dir(p)
		}
		switch m.outputs[p] {
		case generatedOutput:
			// A directory replaced by a regular file may now be an input.
			if p == event {
				keep = append(keep, event)
			}
		case explicitlyExcluded:
			continue
		case platformMetadata:
			if p != event {
				keep = append(keep, event)
			}
		case gitIgnored:
			// An ignored or empty directory can gain an eligible child.
			// Ask Git only about these literal paths, as a single batch.
			git = append(git, name)
		default:
			keep = append(keep, event)
		}
	}
	if len(git) > 0 {
		files, err := gitFiles(ctx, root, git...)
		if err != nil || files == nil || len(files) != 0 {
			return events
		}
	}
	return keep
}
