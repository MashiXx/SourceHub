package execx

// Queue runs functions one at a time in FIFO order. One per repository,
// so mutating VCS commands never overlap (no index.lock races).
type Queue struct {
	jobs chan job
}

type job struct {
	fn   func() error
	done chan error
}

func NewQueue() *Queue {
	q := &Queue{jobs: make(chan job, 64)}
	go func() {
		for j := range q.jobs {
			j.done <- j.fn()
		}
	}()
	return q
}

// Do enqueues fn and blocks until it has run, returning its error.
func (q *Queue) Do(fn func() error) error {
	done := make(chan error, 1)
	q.jobs <- job{fn: fn, done: done}
	return <-done
}

// Close stops the worker after queued jobs finish. Do must not be called after Close.
func (q *Queue) Close() { close(q.jobs) }
