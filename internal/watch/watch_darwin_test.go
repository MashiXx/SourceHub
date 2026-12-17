//go:build darwin

package watch

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func openFDs(t *testing.T) int {
	t.Helper()
	ents, err := os.ReadDir("/dev/fd")
	if err != nil {
		t.Fatal(err)
	}
	return len(ents)
}

// A large working tree must not cost one descriptor per file or directory
// (kqueue does): a 100k-file repo used up the process's descriptors and every
// later open (settings, layouts, git) failed with "too many open files".
func TestWatchFDsDoNotGrowWithTree(t *testing.T) {
	root := t.TempDir()
	for d := range 20 {
		dir := filepath.Join(root, fmt.Sprintf("d%02d", d))
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for f := range 100 {
			if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%03d.txt", f)), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	before := openFDs(t)
	n := startWatch(t, root, nil, 30*time.Millisecond)
	if grown := openFDs(t) - before; grown > 50 {
		t.Fatalf("watching 2020 entries opened %d descriptors", grown)
	}
	write(t, filepath.Join(root, "d07", "f042.txt"))
	if !waitFor(n, 1, 3*time.Second) {
		t.Fatal("no change reported for a nested file")
	}
}

// FSEvents reports resolved paths (/private/var/... for /var/...): events must
// still be mapped back under the watched root so classify/ignore apply.
func TestWatchSymlinkedRoot(t *testing.T) {
	real := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(real, "skip"), 0o755); err != nil {
		t.Fatal(err)
	}
	n := startWatch(t, link, func(d string) bool { return d == filepath.Join(link, "skip") }, 30*time.Millisecond)
	write(t, filepath.Join(link, "skip", "x.txt"))
	if waitFor(n, 1, 500*time.Millisecond) {
		t.Fatal("change under an ignored dir was reported")
	}
	write(t, filepath.Join(link, "y.txt"))
	if !waitFor(n, 1, 3*time.Second) {
		t.Fatal("no change reported through a symlinked root")
	}
}
