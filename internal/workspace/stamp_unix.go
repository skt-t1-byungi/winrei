//go:build darwin || linux

package workspace

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// Git can refer to a global file outside the project. Only observe metadata.
// Change time also catches in-place edits that restore the old length and mtime.
func ruleStamp(name string) (string, error) {
	var st unix.Stat_t
	if err := unix.Stat(name, &st); errors.Is(err, os.ErrNotExist) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	return fmt.Sprintf("%d:%d:%v:%v:%d", st.Dev, st.Ino, st.Ctim, st.Mtim, st.Size), nil
}
