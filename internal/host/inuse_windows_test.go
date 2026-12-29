package host

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/host/local"
)

func TestInUse(t *testing.T) {
	h, who, r, _ := fixture(t, "stdout")
	base := h.base(who, r.Key)
	if inUse(h.Policy.Dir) {
		t.Fatal("no workspace yet")
	}
	if err := os.MkdirAll(base, 0700); err != nil {
		t.Fatal(err)
	}
	lock, err := local.Lock(filepath.Join(base, "workspace.lock"), false)
	if err != nil {
		t.Fatal(err)
	}
	if !inUse(h.Policy.Dir) {
		t.Fatal("missed a running command")
	}
	if err = lock.Close(); err != nil || inUse(h.Policy.Dir) {
		t.Fatal("still busy after the command", err)
	}
}
