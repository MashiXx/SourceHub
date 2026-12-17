//go:build darwin

package watch

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/fsnotify/fsevents"
)

// latency is how long FSEvents may coalesce before delivering (WatchOpts
// debounces again on top).
const latency = 50 * time.Millisecond

const (
	lostFlags    = fsevents.MustScanSubDirs | fsevents.KernelDropped | fsevents.UserDropped
	changedFlags = fsevents.ItemCreated | fsevents.ItemRemoved | fsevents.ItemRenamed | fsevents.ItemModified
	nameFlags    = fsevents.ItemCreated | fsevents.ItemRemoved | fsevents.ItemRenamed
)

// startDir watches dir and its whole subtree with one FSEvents stream. Unlike
// fsnotify's kqueue backend this holds no descriptor per file or directory
// (a 100k-file working tree exhausted the process's descriptors). want is
// unused (filtering happens on events, as on Windows). The returned channel
// is closed once the stream is stopped after ctx is done.
func startDir(ctx context.Context, dir string, _ func(string) bool, out chan<- event) (<-chan struct{}, error) {
	if fi, err := os.Stat(dir); err != nil {
		return nil, err
	} else if !fi.IsDir() {
		return nil, &os.PathError{Op: "watch", Path: dir, Err: syscall.ENOTDIR}
	}
	// FSEvents reports resolved paths; map them back under dir.
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		real = dir
	}
	// Changes made just before the start still arrive (fseventsd lags a little,
	// and assigns their IDs after the stream began): see before.
	start := time.Now()
	es := &fsevents.EventStream{
		Paths:   []string{dir},
		Latency: latency,
		Flags:   fsevents.FileEvents | fsevents.WatchRoot,
		Events:  make(chan []fsevents.Event, 64),
	}
	if err := es.Start(); err != nil {
		return nil, &os.PathError{Op: "watch", Path: dir, Err: err}
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		defer stopStream(es)
		send := func(ev event) bool {
			select {
			case out <- ev:
				return true
			case <-ctx.Done():
				return false
			}
		}
		rootGone := func() bool {
			_, err := os.Stat(dir)
			return err != nil && send(event{err: &os.PathError{Op: "watch", Path: dir, Err: os.ErrNotExist}})
		}
		for {
			select {
			case <-ctx.Done():
				return
			case batch := <-es.Events:
				for _, e := range batch {
					f := e.Flags
					if f&fsevents.RootChanged != 0 {
						if rootGone() {
							return
						}
						continue
					}
					if f&lostFlags != 0 {
						if !send(event{overflow: true}) {
							return
						}
						continue
					}
					if f&changedFlags == 0 {
						continue // metadata only (chmod, owner, xattr), like fsnotify's Chmod
					}
					p, ok := underRoot(e.Path, real, dir)
					if !ok {
						continue
					}
					if p == dir {
						if f&(fsevents.ItemRemoved|fsevents.ItemRenamed) != 0 && rootGone() {
							return
						}
						continue
					}
					if before(p, f, start) {
						continue
					}
					if !send(event{path: p, write: f&nameFlags == 0}) {
						return
					}
				}
			}
		}
	}()
	return done, nil
}

// underRoot maps an FSEvents path (resolved, e.g. /private/var/...) to the
// same path under dir; ok is false for paths outside the watched tree.
func underRoot(p, real, dir string) (string, bool) {
	p = filepath.Clean(p)
	for _, base := range []string{real, dir} {
		if p == base {
			return dir, true
		}
		if strings.HasPrefix(p, base+string(filepath.Separator)) {
			return filepath.Join(dir, p[len(base)+1:]), true
		}
	}
	return "", false
}

// before reports whether a create/modify event for p describes a change made
// before start: p's ctime (bumped by any content, metadata or name change) is
// older. Removals and renames can't be checked and always count.
func before(p string, f fsevents.EventFlags, start time.Time) bool {
	if f&(fsevents.ItemRemoved|fsevents.ItemRenamed) != 0 {
		return false
	}
	fi, err := os.Lstat(p)
	if err != nil {
		return false
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && time.Unix(st.Ctimespec.Unix()).Before(start)
}

// stopStream stops es while draining its channel, so a callback blocked on a
// send can't hold up the stop.
func stopStream(es *fsevents.EventStream) {
	stopped := make(chan struct{})
	go func() {
		for {
			select {
			case <-es.Events:
			case <-stopped:
				return
			}
		}
	}()
	es.Stop()
	close(stopped)
}
