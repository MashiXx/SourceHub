package execx

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
)

// ErrQueueClosed is returned by Do/DoCtx after Close.
var ErrQueueClosed = errors.New("repo đã đóng")

// Queue runs functions one at a time in FIFO order. One per repository,
// so mutating VCS commands never overlap (no index.lock races).
//
// The jobs channel is never closed, so a send can never panic; Close only
// closes quit. Jobs already queued when Close is called still run.
type Queue struct {
	jobs    chan *job
	quit    chan struct{} // closed by Close
	stopped chan struct{} // closed when the worker exits

	mu     sync.Mutex
	closed bool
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
	q := &Queue{
		jobs:    make(chan *job, 64),
		quit:    make(chan struct{}),
		stopped: make(chan struct{}),
	}
	go q.worker()
	return q
}

func (q *Queue) worker() {
	defer close(q.stopped)
	for {
		select {
		case j := <-q.jobs:
			q.run(j)
		case <-q.quit:
			for {
				select {
				case j := <-q.jobs:
					q.run(j)
				default:
					return
				}
			}
		}
	}
}

func (q *Queue) run(j *job) {
	if !j.state.CompareAndSwap(jobPending, jobStarted) {
		return // caller gave up (ctx done) before its turn
	}
	j.done <- j.fn()
}

// Do enqueues fn and blocks until it has run, returning its error.
func (q *Queue) Do(fn func() error) error { return q.DoCtx(context.Background(), fn) }

// DoCtx enqueues fn and blocks until it has run, returning its error.
// If ctx is done before fn starts (while enqueueing or waiting its turn),
// fn never runs and the ctx error is returned. Once fn has started, DoCtx
// waits for it. After Close it returns ErrQueueClosed.
func (q *Queue) DoCtx(ctx context.Context, fn func() error) error {
	if err := ctx.Err(); err != nil {
		return ctxError(err)
	}
	q.mu.Lock()
	closed := q.closed
	q.mu.Unlock()
	if closed {
		return ErrQueueClosed
	}

	j := &job{fn: fn, done: make(chan error, 1)}
	select {
	case q.jobs <- j:
	case <-ctx.Done():
		return ctxError(ctx.Err())
	case <-q.quit:
		return ErrQueueClosed
	}

	select {
	case err := <-j.done:
		return err
	case <-ctx.Done():
		if j.state.CompareAndSwap(jobPending, jobAbandoned) {
			return ctxError(ctx.Err())
		}
	case <-q.stopped:
		if j.state.CompareAndSwap(jobPending, jobAbandoned) {
			return ErrQueueClosed
		}
	}
	return <-j.done // already started: wait for it
}

// Close stops accepting work; jobs already queued still run. Idempotent.
func (q *Queue) Close() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if !q.closed {
		q.closed = true
		close(q.quit)
	}
}
