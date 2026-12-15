//go:build !windows

package watch

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/fsnotify/fsnotify"
)

// startDir watches dir with fsnotify, adding every subdirectory for which want
// returns true (and new ones as they appear). The returned channel is closed
// once the watcher is closed after ctx is done.
func startDir(ctx context.Context, dir string, want func(string) bool, out chan<- event) (<-chan struct{}, error) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	addTree(w, dir, want)

	done := make(chan struct{})
	go func() {
		defer close(done)
		defer w.Close()
		send := func(ev event) bool {
			select {
			case out <- ev:
				return true
			case <-ctx.Done():
				return false
			}
		}
		for {
			select {
			case <-ctx.Done():
				return
			case ev, ok := <-w.Events:
				if !ok {
					return
				}
				if ev.Op == fsnotify.Chmod {
					continue
				}
				if ev.Has(fsnotify.Create) {
					if fi, err := os.Stat(ev.Name); err == nil && fi.IsDir() && want(filepath.Clean(ev.Name)) {
						addTree(w, ev.Name, want)
					}
				}
				if !send(event{path: ev.Name, write: ev.Op == fsnotify.Write}) {
					return
				}
			case _, ok := <-w.Errors:
				if !ok {
					return
				}
				// Overflow or transient errors: treat as a change so the UI refreshes.
				if !send(event{overflow: true}) {
					return
				}
			}
		}
	}()
	return done, nil
}

// addTree adds dir and its wanted subdirectories. Errors are skipped.
func addTree(w *fsnotify.Watcher, dir string, want func(string) bool) {
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() && p != dir {
				return fs.SkipDir
			}
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		if !want(p) {
			return fs.SkipDir
		}
		_ = w.Add(p)
		return nil
	})
}
