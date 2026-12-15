//go:build !windows

package fsx

import (
	"io/fs"
	"os"
)

// IsLink reports whether p itself (not followed) is a symbolic link.
func IsLink(p string) (bool, error) {
	fi, err := os.Lstat(p)
	if err != nil {
		return false, err
	}
	return fi.Mode()&fs.ModeSymlink != 0, nil
}
