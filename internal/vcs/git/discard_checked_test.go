package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"sourcehub/internal/vcs"
)

// The verification of DiscardChecked runs inside the queue job, after an
// earlier queued mutation: it must see that mutation and refuse.
func TestDiscardCheckedVerifiesInsideQueue(t *testing.T) {
	dir, run := newTestRepo(t)
	commitFile(t, dir, run, "a.txt", "base\n", "init")
	writeFile(t, dir, "a.txt", "edit 1\n")
	r := openTest(t, dir)
	errChanged := errors.New("changed")
	err := afterQueuedMutation(t, r, func() { writeFile(t, dir, "a.txt", "edit 2\n") }, func() error {
		return r.DiscardChecked(bg, []vcs.FileChange{{Path: "a.txt", Kind: vcs.Modified}}, func(context.Context) error {
			b, _ := os.ReadFile(filepath.Join(dir, "a.txt"))
			if string(b) != "edit 1\n" {
				return errChanged
			}
			return nil
		})
	})
	if !errors.Is(err, errChanged) {
		t.Fatalf("err = %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(b) != "edit 2\n" {
		t.Fatalf("file was discarded: %q", b)
	}
}
