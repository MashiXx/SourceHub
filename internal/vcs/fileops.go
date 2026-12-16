package vcs

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"sourcehub/internal/apperr"
	"sourcehub/internal/fsx"
)

// CheckMove validates a rename/move of from to to inside the working copy
// root and returns both as clean slash-separated root-relative paths. isAdmin
// says whether a path component is the VCS's own folder (.git / .svn).
//
// Refused: an empty target (move_target_empty), a path outside the root
// (path_outside_repo), absolute or invalid paths (invalid_path), admin
// folders (path_in_admin_dir), a missing source (move_source_missing), the
// same path (move_same_path), a folder moved into itself (move_into_self),
// a target that already exists (move_target_exists) and a target below a
// symlink/junction (path_through_link). A change of letter case only is
// allowed on case-insensitive file systems (source and target are then the
// same file).
func CheckMove(root, from, to string, isAdmin func(string) bool) (fromRel, toRel string, err error) {
	if strings.TrimSpace(to) == "" {
		return "", "", apperr.New("move_target_empty")
	}
	fromRel, fromAbs, err := cleanInside(root, from, isAdmin)
	if err != nil {
		return "", "", err
	}
	toRel, toAbs, err := cleanInside(root, to, isAdmin)
	if err != nil {
		return "", "", err
	}
	fi, err := os.Lstat(fromAbs)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", "", apperr.New("move_source_missing", "path", fromRel)
		}
		return "", "", err
	}
	if fromRel == toRel {
		return "", "", apperr.New("move_same_path", "path", toRel)
	}
	if fi.IsDir() && strings.HasPrefix(toRel, fromRel+"/") {
		return "", "", apperr.New("move_into_self", "path", fromRel, "target", toRel)
	}
	if ti, err := os.Lstat(toAbs); err == nil {
		if !(os.SameFile(fi, ti) && strings.EqualFold(fromRel, toRel)) {
			return "", "", apperr.New("move_target_exists", "path", toRel)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", "", err
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", "", err
	}
	for _, rel := range []string{fromRel, toRel} {
		link, err := fsx.HasLinkParent(rootAbs, rel)
		if err != nil {
			return "", "", err
		}
		if link {
			return "", "", apperr.New("path_through_link", "path", rel)
		}
	}
	return fromRel, toRel, nil
}

// cleanInside resolves rel below root. It returns the clean slash-separated
// relative path and the absolute path.
func cleanInside(root, rel string, isAdmin func(string) bool) (string, string, error) {
	if strings.TrimSpace(rel) == "" || filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" ||
		strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, `\`) {
		return "", "", apperr.New("invalid_path", "path", rel)
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", "", err
	}
	abs := filepath.Clean(filepath.Join(rootAbs, filepath.FromSlash(strings.ReplaceAll(rel, `\`, "/"))))
	sub, err := filepath.Rel(rootAbs, abs)
	if err != nil || sub == "." || sub == ".." || strings.HasPrefix(sub, ".."+string(filepath.Separator)) || filepath.IsAbs(sub) {
		return "", "", apperr.New("path_outside_repo", "path", rel)
	}
	key := filepath.ToSlash(sub)
	for _, part := range strings.Split(key, "/") {
		if isAdmin != nil && isAdmin(part) {
			return "", "", apperr.New("path_in_admin_dir", "path", rel)
		}
	}
	return key, abs, nil
}
