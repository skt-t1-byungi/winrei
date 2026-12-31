//go:build winrei_sync

package main

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/client"
	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"github.com/skt-t1-byungi/winrei/internal/workspace/workspacetest"
)

func (f *fake) AcquireSync(ctx context.Context, t v1.Target) (workspace.Lease, error) {
	r := f.cases[t.Key.RequestID]
	if r.Key != t.Key || t.RunID != r.RunID || r.State != contract.Running {
		return nil, client.ErrScope
	}
	return f.Acquire(ctx, t.Key.DeviceID, t.Key.WorkspaceID)
}

func TestLiveSync(t *testing.T) {
	r := newRig(t)
	r.call(0, "run", "--live", "--background", "--", "serve")
	r.source("source.txt", "same")
	out, _ := r.call(0, "sync", "--json", "job-1")
	var got client.SyncResult
	if json.Unmarshal([]byte(out), &got) != nil || got.Sent != 1 || got.Bytes != 4 || got.RunID != "job-1" || got.InputID == r.f.starts[0].InputID || len(r.f.starts) != 1 {
		t.Fatal(out)
	}
	workspacetest.Check(t, r.copy(), "source.txt", "same")
}
