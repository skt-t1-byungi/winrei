//go:build unix

package workspace

import (
	"fmt"
	"os"
	"syscall"
)

// Include the directory identity to avoid carrying grants and ownership to
// a different checkout moved into the same pathname.
func checkout(info os.FileInfo) string {
	stat := info.Sys().(*syscall.Stat_t)
	return fmt.Sprintf("%d:%d", stat.Dev, stat.Ino)
}
