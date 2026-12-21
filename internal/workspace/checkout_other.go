//go:build !unix

package workspace

import "os"

// Mac source identity is unsupported on other platforms. The package must
// still build for Windows Host contributors running repository-wide checks.
func checkout(os.FileInfo) string { return "" }
