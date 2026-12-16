package execx

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"sourcehub/internal/apperr"
)

func TestQueueCtxCancelledWhileWaiting(t *testing.T) {
	q := NewQueue()
	defer q.Close()
	release := make(chan struct{})
	started := make(chan struct{})
	go q.Do(func() error { close(started); <-release; return nil })
	<-started

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	ran := false
	start := time.Now()
	err := q.DoCtx(ctx, func() error { ran = true; return nil })
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want DeadlineExceeded, got %v", err)
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("took %v", d)
	}
	close(release)
	if err := q.Do(func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	if ran {
		t.Fatal("cancelled job ran")
	}
}

func TestQueueCtxAlreadyDone(t *testing.T) {
	q := NewQueue()
	defer q.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	ran := false
	if err := q.DoCtx(ctx, func() error { ran = true; return nil }); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
	if ran {
		t.Fatal("ran")
	}
}

func TestQueueStartedJobIsAwaited(t *testing.T) {
	q := NewQueue()
	defer q.Close()
	ctx, cancel := context.WithCancel(context.Background())
	want := errors.New("boom")
	err := q.DoCtx(ctx, func() error { cancel(); time.Sleep(50 * time.Millisecond); return want })
	if !errors.Is(err, want) {
		t.Fatalf("got %v", err)
	}
}

func TestQueueDoAfterClose(t *testing.T) {
	q := NewQueue()
	q.Close()
	err := q.Do(func() error { return nil })
	if !errors.Is(err, ErrQueueClosed) {
		t.Fatalf("got %v", err)
	}
	if apperr.Code(err) != "repo_closed" {
		t.Fatalf("code %q", err.Error())
	}
}

func TestQueueCloseTwice(t *testing.T) {
	q := NewQueue()
	q.Close()
	q.Close()
}

func TestQueueCloseRunsQueuedJobs(t *testing.T) {
	q := NewQueue()
	release := make(chan struct{})
	started := make(chan struct{})
	go q.Do(func() error { close(started); <-release; return nil })
	<-started
	res := make(chan error, 1)
	go func() { res <- q.Do(func() error { return nil }) }()
	time.Sleep(50 * time.Millisecond)
	q.Close()
	close(release)
	select {
	case err := <-res:
		if err != nil && !errors.Is(err, ErrQueueClosed) {
			t.Fatalf("got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("queued Do hung after Close")
	}
}

// TestQueueCloseIsDeterministic hammers Do concurrently with Close: every Do
// either ran its job (accepted before Close) or returned ErrQueueClosed without
// running it, and no Do started after Close returned is accepted.
func TestQueueCloseIsDeterministic(t *testing.T) {
	for round := 0; round < 50; round++ {
		q := NewQueue()
		var closedDone atomic.Bool
		var wg sync.WaitGroup
		const n = 64
		errs := make([]error, n)
		ran := make([]atomic.Bool, n)
		late := make([]bool, n)
		start := make(chan struct{})
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				if i%3 == 0 {
					runtime.Gosched()
				}
				late[i] = closedDone.Load()
				errs[i] = q.Do(func() error { ran[i].Store(true); return nil })
			}()
		}
		close(start)
		runtime.Gosched()
		q.Close()
		closedDone.Store(true)
		wg.Wait()
		for i := 0; i < n; i++ {
			switch {
			case errs[i] == nil:
				if !ran[i].Load() {
					t.Fatalf("round %d job %d: accepted but not run", round, i)
				}
				if late[i] {
					t.Fatalf("round %d job %d: accepted after Close returned", round, i)
				}
			case errors.Is(errs[i], ErrQueueClosed):
				if ran[i].Load() {
					t.Fatalf("round %d job %d: rejected but ran", round, i)
				}
			default:
				t.Fatalf("round %d job %d: %v", round, i, errs[i])
			}
		}
		if err := q.Do(func() error { t.Error("ran after Close"); return nil }); !errors.Is(err, ErrQueueClosed) {
			t.Fatalf("Do after Close = %v", err)
		}
	}
}

func TestQueuePanicIsErrorAndWorkerSurvives(t *testing.T) {
	q := NewQueue()
	defer q.Close()
	err := q.Do(func() error { panic("boom") })
	if apperr.Code(err) != "internal" {
		t.Fatalf("panic should become an internal error, got %v", err)
	}
	ran := false
	if err := q.Do(func() error { ran = true; return nil }); err != nil || !ran {
		t.Fatalf("later job must still run: ran=%v err=%v", ran, err)
	}
}
