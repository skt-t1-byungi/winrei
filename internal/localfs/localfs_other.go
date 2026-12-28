//go:build !unix

package localfs

import "os"

// Local state is Mac-only. The packages must still build for repository-wide
// checks on Windows, so locks fail and link counts fail closed.

func LockFile(string) (*os.File, error) { return nil, os.ErrInvalid }
func LockDir(string) (*os.File, error)  { return nil, os.ErrInvalid }
func Identity(os.FileInfo) string       { return "" }
func SingleLink(os.FileInfo) bool       { return false }
