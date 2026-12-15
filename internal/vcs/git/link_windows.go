//go:build windows

package git

import (
	"io/fs"
	"os"

	"golang.org/x/sys/windows"
)

// nameSurrogate is the reparse-tag bit marking tags that redirect to another
// name: symlinks, junctions (mount points) and similar. Cloud-file
// placeholders (OneDrive) and dedup files are reparse points without it and
// behave like ordinary files/directories.
const nameSurrogate = 0x20000000

// isLink reports whether p itself (not followed) is a symlink, junction or
// other name-surrogate reparse point.
func isLink(p string) (bool, error) {
	fi, err := os.Lstat(p)
	if err != nil {
		return false, err
	}
	if fi.Mode()&fs.ModeSymlink != 0 {
		return true, nil
	}
	u, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return false, err
	}
	attrs, err := windows.GetFileAttributes(u)
	if err != nil {
		return false, &os.PathError{Op: "GetFileAttributes", Path: p, Err: err}
	}
	if attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT == 0 {
		return false, nil
	}
	var fd windows.Win32finddata
	h, err := windows.FindFirstFile(u, &fd)
	if err != nil {
		return true, nil // a reparse point we can't inspect: treat as a link (refuse)
	}
	windows.FindClose(h)
	return fd.Reserved0&nameSurrogate != 0, nil
}
