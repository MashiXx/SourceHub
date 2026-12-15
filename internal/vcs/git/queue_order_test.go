package git

import (
	"errors"
	"testing"
	"time"

	"sourcehub/internal/vcs"
)

// afterQueuedMutation occupies r's write queue with a job that runs mutate,
// starts call while that job is held, and returns call's result. A method that
// does its reads/validation outside the queue sees the state before mutate and
// acts on stale decisions; one that runs entirely inside a queue job must
// observe mutate.
func afterQueuedMutation(t *testing.T, r *Repo, mutate func(), call func() error) error {
	t.Helper()
	started := make(chan struct{})
	release := make(chan struct{})
	held := make(chan error, 1)
	go func() {
		held <- r.queue.Do(func() error {
			close(started)
			<-release
			mutate()
			return nil
		})
	}()
	<-started
	res := make(chan error, 1)
	go func() { res <- call() }()
	time.Sleep(300 * time.Millisecond) // time for any (racy) pre-queue reads
	close(release)
	if err := <-held; err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-res:
		return err
	case <-time.After(30 * time.Second):
		t.Fatal("call did not finish")
		return nil
	}
}

func TestUnstageSeesQueuedRename(t *testing.T) {
	dir, run := newTestRepo(t)
	commitFile(t, dir, run, "a.txt", "same content here\n", "init")
	r := openTest(t, dir)

	err := afterQueuedMutation(t, r, func() { run("mv", "a.txt", "b.txt") }, func() error {
		return r.Unstage(bg, []string{"b.txt"})
	})
	if err != nil {
		t.Fatal(err)
	}
	st, err := r.Status(bg)
	if err != nil {
		t.Fatal(err)
	}
	// The rename staged by the earlier job is undone as a whole.
	assertChanges(t, "staged", st.Staged, []vcs.FileChange{})
}

func TestPushRevalidatesRemoteInQueue(t *testing.T) {
	bare := newBare(t)
	dir, run := newTestRepo(t)
	commitFile(t, dir, run, "a.txt", "a\n", "init")
	run("remote", "add", "origin", bare)
	r := openTest(t, dir)

	err := afterQueuedMutation(t, r, func() { run("remote", "remove", "origin") }, func() error {
		return r.Push(bg, vcs.PushOptions{}, nil)
	})
	if !errors.Is(err, ErrNoRemote) {
		t.Fatalf("err = %v, want ErrNoRemote (decided after the queued removal)", err)
	}
}

func TestPullRevalidatesBranchInQueue(t *testing.T) {
	bare := seededRemote(t)
	dir, run := cloneOf(t, bare)
	r := openTest(t, dir)

	err := afterQueuedMutation(t, r, func() { run("checkout", "-q", "--detach") }, func() error {
		return r.Pull(bg, vcs.PullOptions{}, nil)
	})
	if !errors.Is(err, ErrDetached) {
		t.Fatalf("err = %v, want ErrDetached (decided after the queued checkout)", err)
	}
}
