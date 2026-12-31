package v1_test

import (
	"bytes"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
)

func TestLiveSync(t *testing.T) {
	h := v1.Hello{DeviceID: "pc", Capabilities: []string{"workspace", v1.SyncCapability}}
	q := &v1.Sync{Target: v1.Target{Key: contract.Key{DeviceID: "pc", WorkspaceID: "ws", RequestID: "req"}, RunID: "job"}}
	f := v1.Frame{Version: 1, Seq: 2, Op: "sync", Body: q}
	for _, caps := range [][]string{{"workspace"}, {v1.SyncCapability}, h.Capabilities} {
		peer := v1.Hello{DeviceID: h.DeviceID, Capabilities: caps}
		if (peer.CheckRequest(f, 2) == nil) != (len(caps) == 2 && v1.SyncEnabled) {
			t.Fatal(caps)
		}
	}
	if !v1.SyncEnabled {
		return
	}
	data, err := v1.Encode(f)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := v1.Read(bytes.NewReader(data))
	if err != nil || *decoded.Body.(*v1.Sync) != *q {
		t.Fatal("sync encoding", err)
	}
	for _, bad := range []string{"", "-job", "bad job"} {
		q.Target.RunID = bad
		if h.CheckRequest(f, 2) == nil {
			t.Fatal("invalid run", bad)
		}
	}
	q.Target.RunID = "job"
	q.Target.Key.DeviceID = "other"
	if h.CheckRequest(f, 2) == nil {
		t.Fatal("wrong PC")
	}
}
