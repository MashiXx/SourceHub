package fsx

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"unicode/utf8"
)

// Errors of ReplaceText (callers map them to their own coded errors).
var (
	ErrLinkParent = errors.New("fsx: a parent directory is a symlink or junction")
	ErrChanged    = errors.New("fsx: the file changed since it was read")
	ErrNotRegular = errors.New("fsx: not a regular file")
	ErrNotUTF8    = errors.New("fsx: the file is not valid UTF-8")
)

// ReplaceText replaces root/rel (slash- or OS-separated) with content, but
// only while the file's current bytes equal expected ("" also matches a
// missing file, which is then created with newPerm; an existing file keeps
// its permissions). The current file must be a regular, valid UTF-8 file
// (the expected text went through the UI as a string).
//
// content goes to a temporary file in the same directory that is renamed
// over the original, so a failure never leaves a half-written file. A
// directory between root and rel that is a link is refused (the write would
// land outside the tree). Both checks run again right before the rename to
// narrow the window for another process changing the file meanwhile.
func ReplaceText(ctx context.Context, root, rel, expected, content string, newPerm fs.FileMode) error {
	abs := filepath.Join(root, filepath.FromSlash(rel))
	check := func() (fs.FileMode, bool, error) {
		link, err := HasLinkParent(root, rel)
		if err != nil {
			return 0, false, err
		}
		if link {
			return 0, false, ErrLinkParent
		}
		return CheckText(abs, expected)
	}
	perm, exists, err := check()
	if err != nil {
		return err
	}
	if !exists {
		perm = newPerm
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	dir := filepath.Dir(abs)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(abs)+".sourcehub-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	done := false
	defer func() {
		if !done {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.WriteString(content); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, perm); err != nil {
		return err
	}
	if _, _, err := check(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, abs); err != nil {
		return err
	}
	done = true
	return nil
}

// CheckText compares the file at abs with expected (see ReplaceText). It
// returns the file's permissions and whether it exists.
func CheckText(abs, expected string) (fs.FileMode, bool, error) {
	fi, err := os.Lstat(abs)
	if errors.Is(err, fs.ErrNotExist) {
		if expected != "" {
			return 0, false, ErrChanged
		}
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if !fi.Mode().IsRegular() {
		return 0, false, ErrNotRegular
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return 0, false, err
	}
	if !utf8.Valid(data) {
		return 0, false, ErrNotUTF8
	}
	if !bytes.Equal(data, []byte(expected)) {
		return 0, false, ErrChanged
	}
	return fi.Mode().Perm(), true, nil
}

// FileHash is the SHA-256 (hex) of the file at abs (not followed when it is
// a link: the link's target path is hashed then), "" when it does not exist.
func FileHash(abs string) (string, error) {
	fi, err := os.Lstat(abs)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var data []byte
	switch {
	case fi.Mode()&fs.ModeSymlink != 0:
		t, err := os.Readlink(abs)
		if err != nil {
			return "", err
		}
		data = []byte("link:" + t)
	case fi.Mode().IsRegular():
		data, err = os.ReadFile(abs)
		if err != nil {
			return "", err
		}
	default:
		data = []byte("dir")
	}
	return HashBytes(data), nil
}

// HashBytes is the SHA-256 (hex) FileHash gives for a regular file holding data.
func HashBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
