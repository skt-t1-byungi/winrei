//go:build darwin && cgo && winrei_sync

package client

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// Real FSEvents with a temporary name beside the target. The scripted peer
// also checks upload slot hashes and the expanded input after each commit.
func TestLiveSyncEditorSave(t *testing.T) {
	c, pc := scripted(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	o, err := c.Run(ctx, Options{Program: "serve", Dir: ".", Live: true, Background: true})
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	err = c.Watch(ctx, o.RunID, func(r SyncResult) error {
		if count == 0 {
			if r.Scope != "" || r.Sent != 0 {
				t.Fatal(r)
			}
		} else {
			if r.Scope != "changes" || !slices.Equal(r.Paths, []string{"empty"}) || r.Sent != 1 || r.Deleted != 0 || string(pc.uploads[len(pc.uploads)-1]) != fmt.Sprint(count) {
				t.Fatalf("save %d: scope=%q paths=%q sent=%d", count, r.Scope, r.Paths, r.Sent)
			}
			if count == 5 {
				cancel()
				return nil
			}
		}
		count++
		tmp := filepath.Join(c.Root, "empty.tmp")
		if err := os.WriteFile(tmp, []byte(fmt.Sprint(count)), 0600); err != nil {
			return err
		}
		return os.Rename(tmp, filepath.Join(c.Root, "empty"))
	})
	if err != nil || count != 5 || pc.starts != 1 {
		t.Fatal(err, count, pc.starts)
	}
}
