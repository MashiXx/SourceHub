package execx

import (
	"context"
	"errors"
	"testing"
	"time"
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
	if ErrQueueClosed.Error() != "repo đã đóng" {
		t.Fatalf("text %q", ErrQueueClosed.Error())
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
