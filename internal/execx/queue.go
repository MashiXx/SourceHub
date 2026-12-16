package execx

import (
	"context"
	"fmt"
	"log"
	"runtime/debug"
	"sync"
	"sync/atomic"

	"sourcehub/internal/apperr"
)

// ErrQueueClosed is returned by Do/DoCtx after Close.
var ErrQueueClosed = apperr.New("repo_closed")

// Queue runs functions one at a time in FIFO order. One per repository,
// so mutating VCS commands never overlap (no index.lock races).
//
// Acceptance is decided under one mutex: a job is accepted iff it was
// appended before Close set closed. Accepted jobs always run (unless their
// caller gives up first); once Close has returned no job is accepted.
type Queue struct {
	mu      sync.Mutex
	pending []*job
	closed  bool
	wake    chan struct{} // buffered 1: "pending or closed changed"
}

const (
	jobPending int32 = iota
	jobStarted
	jobAbandoned
)

type job struct {
	fn    func() error
	state atomic.Int32
	done  chan error // buffered 1
}

func NewQueue() *Queue {
	q := &Queue{wake: make(chan struct{}, 1)}
	go q.worker()
	return q
}

func (q *Queue) signal() {
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

func (q *Queue) worker() {
	for {
		q.mu.Lock()
		if len(q.pending) > 0 {
			j := q.pending[0]
			q.pending[0] = nil
			q.pending = q.pending[1:]
			q.mu.Unlock()
			q.run(j)
			continue
		}
		closed := q.closed
		q.mu.Unlock()
		if closed {
			return
		}
		<-q.wake
	}
}

func (q *Queue) run(j *job) {
	if !j.state.CompareAndSwap(jobPending, jobStarted) {
		return // caller gave up (ctx done) before its turn
	}
	j.done <- runJob(j.fn)
}

// runJob runs fn and turns a panic into an "internal" error, so one buggy job
// can neither kill the queue worker (leaving every later caller blocked) nor
// crash the process from this goroutine.
func runJob(fn func() error) (err error) {
	defer func() {
		if v := recover(); v != nil {
			log.Printf("panic in queued job: %v\n%s", v, debug.Stack())
			err = apperr.New("internal").WithDetail(fmt.Sprint(v))
		}
	}()
	return fn()
}

// Do enqueues fn and blocks until it has run, returning its error.
func (q *Queue) Do(fn func() error) error { return q.DoCtx(context.Background(), fn) }

// DoCtx enqueues fn and blocks until it has run, returning its error.
// If ctx is done before fn starts, fn never runs and the ctx error is
// returned. Once fn has started, DoCtx waits for it. After Close it returns
// ErrQueueClosed without running fn.
func (q *Queue) DoCtx(ctx context.Context, fn func() error) error {
	if err := ctx.Err(); err != nil {
		return ctxError(err)
	}
	j := &job{fn: fn, done: make(chan error, 1)}
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		return ErrQueueClosed
	}
	q.pending = append(q.pending, j)
	q.mu.Unlock()
	q.signal()

	select {
	case err := <-j.done:
		return err
	case <-ctx.Done():
		if j.state.CompareAndSwap(jobPending, jobAbandoned) {
			return ctxError(ctx.Err())
		}
	}
	return <-j.done // already started: wait for it
}

// Close stops accepting work; jobs already accepted still run. Idempotent.
func (q *Queue) Close() {
	q.mu.Lock()
	q.closed = true
	q.mu.Unlock()
	q.signal()
}
