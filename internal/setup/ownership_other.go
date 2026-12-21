//go:build !unix

package setup

import "os"

// Permission repair is Mac-only. Fail closed without a verifiable link count.
func singleLink(os.FileInfo) bool { return false }
