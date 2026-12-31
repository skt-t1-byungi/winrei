package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/skt-t1-byungi/winrei/internal/client"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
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
		_, err := fmt.Fprintf(c.out, "winrei: %s · %s · files verified · %d sent (%d bytes), %d removed\n", pcName(c.pc), short(r.RunID), r.Sent, r.Bytes, r.Deleted)
		return err
	}
	var err error
	if watch {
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
	if conflict, ok := errors.AsType[client.SyncConflict](err); ok {
		n := c.differ(conflict.Files)
		n.text = "Sync stopped. Files changed on " + pcName(c.pc) + "."
		n.hint("Review with winrei conflict %s. Finish the running job before resolving.", short(conflict.ID))
		_, files := changes(conflict.Files)
		n.facts = map[string]any{"state": "conflict", "request": conflict.ID, "files": files}
		return c.stop("conflict", n)
	}
	if errors.Is(err, sshwire.Fault("busy")) {
		return c.stop("busy", notice{text: "Another transfer is using this project. Check for another watcher."})
	}
	code, n := c.explain("sync-failed", err)
	n.hint("Check the run with winrei status %s before resuming sync.", short(id))
	return c.stop(code, n)
}
