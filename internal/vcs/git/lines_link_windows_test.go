//go:build windows

package git

import (
	"os"
	"path/filepath"
	"testing"
)

// Finding 5: discarding lines must not write through a junction to a directory
// outside the repository.
func TestSetWorkingContentRefusesJunctionParent(t *testing.T) {
	parent := t.TempDir()
	outside := filepath.Join(parent, "outside")
	writeFile(t, outside, "a.txt", "keep\n")
	dir := filepath.Join(parent, "repo")
	writeFile(t, dir, "base.txt", "x\n")
	run := gitIn(t, dir)
	run("init", "-q", "-b", "main")
	mklinkJunction(t, filepath.Join(dir, "link"), outside)

	r := openTest(t, dir)
	err := r.SetWorkingContent(bg, "link/a.txt", "keep\n", "overwritten\n")
	if !isCode(err, "discard_link") {
		t.Fatalf("err = %v, want discard_link", err)
	}
	if b, _ := os.ReadFile(filepath.Join(outside, "a.txt")); string(b) != "keep\n" {
		t.Fatalf("outside file = %q", b)
	}
}
