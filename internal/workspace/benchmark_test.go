//go:build unix

package workspace_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"github.com/skt-t1-byungi/winrei/internal/workspace/workspacetest"
)

// Keep both full scans and the disposable peer's independent byte checks
// in the timed sync path. Setup and the initial transfer are untimed.
func BenchmarkWorkspace(b *testing.B) {
	for _, mode := range []string{"preview", "repeat", "edit"} {
		b.Run(mode, func(b *testing.B) {
			opts := workspace.Options{Root: b.TempDir(), MacID: "mac", DeviceID: "pc"}
			host := workspacetest.New(b, opts.DeviceID)
			data := bytes.Repeat([]byte("package sample\nvar value = 1234\n"), 32)
			var file string
			const count = 1000
			for i := range count {
				dir := filepath.Join(opts.Root, fmt.Sprint(i/100))
				if i%100 == 0 {
					if err := os.Mkdir(dir, 0700); err != nil {
						b.Fatal(err)
					}
				}
				file = filepath.Join(dir, fmt.Sprintf("file%d.go", i))
				if err := os.WriteFile(file, data, 0600); err != nil {
					b.Fatal(err)
				}
			}
			syncFiles := func(want int) {
				sent := -1
				err := workspace.Sync(b.Context(), opts, host, func(v workspace.Verified) error { sent = v.Sent; return nil })
				if err != nil || sent != want {
					b.Fatalf("sent %d, want %d: %v", sent, want, err)
				}
			}
			if mode != "preview" {
				syncFiles(count)
			}
			b.ReportAllocs()
			for b.Loop() {
				switch mode {
				case "preview":
					m, err := workspace.Preview(b.Context(), opts)
					if err != nil || len(m.Files) != count {
						b.Fatalf("selected %d: %v", len(m.Files), err)
					}
				case "repeat":
					syncFiles(0)
				case "edit":
					data[len(data)-2] ^= 1
					if err := os.WriteFile(file, data, 0600); err != nil {
						b.Fatal(err)
					}
					syncFiles(1)
				}
			}
		})
	}
}
