package svn

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"sourcehub/internal/vcs"
)

func TestDiscardCheckedVerifiesInsideQueue(t *testing.T) {
	f := newFixture(t)
	p := filepath.Join(f.wc, "a.txt")
	os.WriteFile(p, []byte("base\n"), 0o644)
	sv(t, f.wc, "add", "a.txt")
	sv(t, f.wc, "commit", "-m", "a")
	os.WriteFile(p, []byte("edit 1\n"), 0o644)
	errChanged := errors.New("changed")

	started, release := make(chan struct{}), make(chan struct{})
	held := make(chan error, 1)
	go func() {
		held <- f.repo.queue.Do(func() error {
			close(started)
			<-release
			return os.WriteFile(p, []byte("edit 2\n"), 0o644)
		})
	}()
	<-started
	res := make(chan error, 1)
	go func() {
		res <- f.repo.DiscardChecked(bg, []vcs.FileChange{{Path: "a.txt", Kind: vcs.Modified}}, func(context.Context) error {
			b, _ := os.ReadFile(p)
			if string(b) != "edit 1\n" {
				return errChanged
			}
			return nil
		})
	}()
	time.Sleep(300 * time.Millisecond)
	close(release)
	if err := <-held; err != nil {
		t.Fatal(err)
	}
	if err := <-res; !errors.Is(err, errChanged) {
		t.Fatalf("err = %v", err)
	}
	if b, _ := os.ReadFile(p); string(b) != "edit 2\n" {
		t.Fatalf("file was reverted: %q", b)
	}
}
