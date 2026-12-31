package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/skt-t1-byungi/winrei/internal/client"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

func (c *console) syncFiles(ctx context.Context, cli client.Client, id string, watch bool) int {
	emit := func(r client.SyncResult) error {
		if c.json {
			return json.NewEncoder(c.out).Encode(struct {
				State string `json:"state"`
				PC    string `json:"pc"`
				client.SyncResult
			}{"verified", c.name(), r})
		}
		scope := "files verified"
		if r.Scope == "changes" {
			scope = "changed files verified"
		}
		_, err := fmt.Fprintf(c.out, "winrei: %s · %s · %s · %d sent (%d bytes), %d removed\n", pcName(c.pc), short(r.RunID), scope, r.Sent, r.Bytes, r.Deleted)
		return err
	}
	var err error
	if watch {
		// Check identity inside each retryable source scan. A separate
		// preview can race editor saves and miss links added after attach.
		if out, ok := c.out.(*os.File); ok {
			info, e := out.Stat()
			if e != nil {
				return c.fail("sync-failed", e)
			}
			if info.Mode().IsRegular() {
				cli.WatchOutput = info
			}
		}
		err = cli.Watch(ctx, id, emit)
	} else {
		var r client.SyncResult
		r, err = cli.Sync(ctx, id)
		if err == nil {
			err = emit(r)
		}
	}
	if err == nil {
		return 0
	}
	if ctx.Err() != nil {
		return c.fail("sync-failed", ctx.Err())
	}
	if errors.Is(err, workspace.ErrWatchOutput) {
		return c.stop("watch-output", notice{text: "Write watch output outside the project or exclude the output file."})
	}
	if errors.Is(err, client.ErrUnstableSource) {
		return c.stop("source-busy", notice{text: "Source files kept changing. Pause writes or move generated output outside the project.", hints: []string{fmt.Sprintf("Recheck with winrei sync %s.", short(id))}})
	}
	if conflict, ok := errors.AsType[client.SyncConflict](err); ok {
		n := c.differ(conflict.Files)
		n.text = "Sync stopped. Files changed on " + pcName(c.pc) + "."
		n.hint("Review with winrei conflict %s. Finish the running job before resolving.", short(conflict.ID))
		_, files := changes(conflict.Files)
		n.facts = map[string]any{"state": "conflict", "request": conflict.ID, "files": files}
		return c.stop("conflict", n)
	}
	if errors.Is(err, sshwire.Fault("conflict")) {
		return c.stop("conflict", notice{text: "The PC could not apply the update. Check both copies for file locks, read-only files, extra links or streams.", hints: []string{fmt.Sprintf("Recheck with winrei sync %s. If blocked again, finish the job and release file locks before retrying with a new run.", short(id))}})
	}
	if errors.Is(err, sshwire.Fault("busy")) {
		return c.stop("busy", notice{text: "Another transfer is using this project. Check for another watcher."})
	}
	// A paused Host invalidates existing live grants. Reconnecting
	// or resuming access cannot revive the old writer.
	switch {
	case errors.Is(err, devices.ErrNoKey):
		// The Mac may not have contacted the PC. Keep the local key advice.
		return c.fail("sync-failed", err)
	case errors.Is(err, sshwire.Fault("paused")), errors.Is(err, devices.ErrPaused):
		return c.stop("paused", notice{text: "Access is paused on " + pcName(c.pc) + ". Resuming access will not restore this run's live writes.",
			hints: []string{fmt.Sprintf("After access resumes, check winrei status %s. Finish the old job before using winrei run --live again.", short(id))}})
	case errors.Is(err, sshwire.Fault("denied")), errors.Is(err, devices.ErrDenied):
		return c.stop("denied", notice{text: pcName(c.pc) + " denied the update. A revoked live grant cannot be restored.",
			hints: []string{fmt.Sprintf("Check PC access and winrei status %s. Finish the old job before using winrei run --live again.", short(id))}})
	}
	code, n := c.explain("sync-failed", err)
	n.hint("Check the run with winrei status %s before resuming sync.", short(id))
	return c.stop(code, n)
}
