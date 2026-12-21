package host

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	"github.com/skt-t1-byungi/winrei/internal/host/local"
	"github.com/skt-t1-byungi/winrei/internal/host/tree"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

func TestRecheckReusedAndExisting(t *testing.T) {
	h, who, r, in := fixture(t, "stdout")
	j, _, err := h.Start(who, r, in, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = j.Wait(); err != nil {
		t.Fatal(err)
	}
	r.RequestID = "wrong-size"
	oldID := r.InputID
	in.Files[0].Size++
	r.InputID = workspace.InputID(in.Files)
	if _, result, e := h.Start(who, r, Input{Files: in.Files}, Options{}); e == nil || result.State != contract.TransferFailed {
		t.Fatal("accepted false size")
	}
	in.Files[0].Size--
	base := h.base(who, r.Key)
	// Simulate a crash between committing tree ownership and accepted.dat.
	added := []byte("new source")
	in.Files = append(in.Files, workspace.File{Path: "added.txt", Size: int64(len(added)), SHA256: fmt.Sprintf("%x", sha256.Sum256(added))})
	in.Payload["added.txt"] = added
	tr, err := tree.Open(base)
	if err != nil {
		t.Fatal(err)
	}
	var release func()
	if err = in.prepare(tr, workspace.InputID(in.Files), false, &release); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(base, "work", "added.txt")
	if err = os.WriteFile(path, []byte("other data"), 0600); err == nil {
		t.Error("pinned write allowed")
	}
	release()
	r.InputID = oldID
	r.RequestID = "stale"
	if _, result, e := h.Start(who, r, Input{}, Options{Existing: true}); e == nil || result.State != contract.TransferFailed {
		t.Fatal("accepted stale manifest")
	}
	if b, e := os.ReadFile(path); e != nil || string(b) != string(added) {
		t.Fatal("existing deleted an edit")
	}
}

func TestConcurrentLookup(t *testing.T) {
	h, who, r, in := fixture(t, "exit-7")
	for i := range 6 {
		r.RequestID = fmt.Sprint(i)
		j, _, err := h.Start(who, r, in, Options{NoRetain: true})
		if err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		for range 2 {
			wg.Go(func() {
				for {
					select {
					case <-j.done:
						return
					default:
					}
					if _, _, err := h.Lookup(who, r.Key); err != nil {
						t.Error(err)
						return
					}
				}
			})
		}
		wg.Wait()
		if result, e := j.Wait(); e != nil || result.Exit.Code != 7 {
			t.Fatal("lost exit during concurrent lookup", e)
		}
	}
}

func TestDescendantHoldsLease(t *testing.T) {
	h, who, r, in := fixture(t, "spawn")
	j, _, err := h.Start(who, r, in, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer j.Wait()
	base := h.base(who, r.Key)
	stop := filepath.Join(base, "work", r.Dir, "release")
	defer os.WriteFile(stop, nil, 0600)
	deadline := time.Now().Add(5 * time.Second)
	for {
		var saved contract.Result
		if local.Read(receipt(base, r.Key), &saved) == nil && saved.Exit != nil && saved.Exit.Code == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("parent exit not observed")
		}
		time.Sleep(20 * time.Millisecond)
	}
	r.RequestID = "competing"
	r.Args[2] = "stdout"
	if _, _, err = h.Start(who, r, in, Options{}); !errors.Is(err, ErrBusy) {
		t.Fatal("workspace released before grandchild exit", err)
	}
	if out, lease, err := h.Lookup(who, j.key); err != nil || out.Exit == nil || lease != j {
		t.Fatal("missing family")
	}
	if h.Cancel(who, j.key, j.id, false) == nil {
		t.Fatal("silent force")
	}
	if err = h.Cancel(who, j.key, j.id, true); err != nil {
		t.Fatal(err)
	}
}
