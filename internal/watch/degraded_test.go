package watch

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"sourcehub/internal/apperr"
)

// linkedRoot makes root/.git a "gitdir:" file pointing at gitDir, whose
// commondir names common.
func linkedRoot(t *testing.T, gitDir, common string) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "wt")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".git"), []byte("gitdir: "+gitDir+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if common != "" {
		if err := os.MkdirAll(gitDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(gitDir, "commondir"), []byte(common+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// runOpts runs WatchOpts with start injected and collects degraded errors.
func runOpts(t *testing.T, root string, start func(context.Context, string, func(string) bool, chan<- event) (<-chan struct{}, error)) (func() []error, func()) {
	t.Helper()
	old := startDirFn
	startDirFn = start
	var mu sync.Mutex
	var got []error
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- WatchOpts(ctx, root, Options{Debounce: 20 * time.Millisecond, OnChange: func(bool) {},
			OnDegraded: func(err error) { mu.Lock(); got = append(got, err); mu.Unlock() }})
	}()
	stop := func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("WatchOpts returned %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Error("WatchOpts did not return after cancel")
		}
		startDirFn = old
	}
	t.Cleanup(func() { startDirFn = old })
	return func() []error {
		mu.Lock()
		defer mu.Unlock()
		return append([]error{}, got...)
	}, stop
}

func waitErrs(get func() []error, n int) []error {
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && len(get()) < n {
		time.Sleep(10 * time.Millisecond)
	}
	return get()
}

func checkDegraded(t *testing.T, err error, dir, reason string) {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != ErrDegraded || !strings.EqualFold(ae.Params["dir"].(string), dir) || ae.Params["reason"] != reason {
		t.Fatalf("degraded error = %#v", err)
	}
}

// Review round 3 item 8: an inaccessible linked git dir is reported, a
// missing one (here: the common dir) is skipped, and the root stays watched.
func TestWatchLinkedGitDirPermissionDegraded(t *testing.T) {
	gd := filepath.Join(t.TempDir(), "gitdir")
	root := linkedRoot(t, gd, filepath.Join(t.TempDir(), "missing-common"))
	get, stop := runOpts(t, root, func(ctx context.Context, dir string, want func(string) bool, out chan<- event) (<-chan struct{}, error) {
		if strings.EqualFold(dir, gd) {
			return nil, &os.PathError{Op: "watch", Path: dir, Err: fs.ErrPermission}
		}
		return startDir(ctx, dir, want, out)
	})
	errs := waitErrs(get, 1)
	time.Sleep(100 * time.Millisecond)
	errs = get()
	if len(errs) != 1 {
		t.Fatalf("degraded = %v", errs)
	}
	checkDegraded(t, errs[0], gd, "inaccessible")
	if !errors.Is(errs[0], fs.ErrPermission) {
		t.Fatal("cause not wrapped")
	}
	stop()
}

// A linked git dir that does not exist is skipped without a report, both
// when linkedGitDirs sees it missing and when the backend's start says so.
func TestWatchLinkedGitDirMissingSkipped(t *testing.T) {
	root := linkedRoot(t, filepath.Join(t.TempDir(), "gone"), "")
	get, stop := runOpts(t, root, startDir)
	time.Sleep(200 * time.Millisecond)
	if errs := get(); len(errs) != 0 {
		t.Fatalf("missing gitdir reported: %v", errs)
	}
	stop()

	gd := filepath.Join(t.TempDir(), "gitdir")
	root = linkedRoot(t, gd, "")
	if err := os.MkdirAll(gd, 0o755); err != nil {
		t.Fatal(err)
	}
	get, stop = runOpts(t, root, func(ctx context.Context, dir string, want func(string) bool, out chan<- event) (<-chan struct{}, error) {
		if strings.EqualFold(dir, gd) {
			os.RemoveAll(gd) // vanished between discovery and start
			return nil, &os.PathError{Op: "watch", Path: dir, Err: fs.ErrNotExist}
		}
		return startDir(ctx, dir, want, out)
	})
	time.Sleep(200 * time.Millisecond)
	if errs := get(); len(errs) != 0 {
		t.Fatalf("vanished gitdir reported: %v", errs)
	}
	stop()
}

// A linked git dir whose watcher fails later is reported; the root's watch
// keeps running.
func TestWatchLinkedGitDirRuntimeFailure(t *testing.T) {
	gd := filepath.Join(t.TempDir(), "gitdir")
	if err := os.MkdirAll(gd, 0o755); err != nil {
		t.Fatal(err)
	}
	root := linkedRoot(t, gd, "")
	get, stop := runOpts(t, root, func(ctx context.Context, dir string, want func(string) bool, out chan<- event) (<-chan struct{}, error) {
		if strings.EqualFold(dir, gd) {
			done := make(chan struct{})
			go func() {
				defer close(done)
				select {
				case out <- event{err: errors.New("backend broke")}:
				case <-ctx.Done():
				}
				<-ctx.Done()
			}()
			return done, nil
		}
		return startDir(ctx, dir, want, out)
	})
	errs := waitErrs(get, 1)
	if len(errs) != 1 {
		t.Fatalf("degraded = %v", errs)
	}
	checkDegraded(t, errs[0], gd, "error")
	stop() // WatchOpts must still be running and return nil
}

// The old entry point keeps working without a degraded callback.
func TestWatchWrapperIgnoresDegraded(t *testing.T) {
	gd := filepath.Join(t.TempDir(), "gitdir")
	root := linkedRoot(t, gd, "")
	if err := os.MkdirAll(gd, 0o755); err != nil {
		t.Fatal(err)
	}
	old := startDirFn
	t.Cleanup(func() { startDirFn = old })
	startDirFn = func(ctx context.Context, dir string, want func(string) bool, out chan<- event) (<-chan struct{}, error) {
		if strings.EqualFold(dir, gd) {
			return nil, fs.ErrPermission
		}
		return startDir(ctx, dir, want, out)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if err := Watch(ctx, root, nil, 10*time.Millisecond, func(bool) {}); err != nil {
		t.Fatal(err)
	}
}
