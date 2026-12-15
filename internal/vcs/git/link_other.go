//go:build !windows

package git

import (
	"io/fs"
	"os"
)

// isLink reports whether p itself (not followed) is a symbolic link.
func isLink(p string) (bool, error) {
	fi, err := os.Lstat(p)
	if err != nil {
		return false, err
	}
	return fi.Mode()&fs.ModeSymlink != 0, nil
}
