package execx

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestHelperProcess is invoked as a child process by other tests.
func TestHelperProcess(t *testing.T) {
	switch os.Getenv("EXECX_HELPER") {
	case "":
		return
	case "crlf":
		fmt.Fprint(os.Stderr, "a\rb\nc\n")
		os.Exit(0)
	case "stdout":
		fmt.Fprint(os.Stdout, "U  x.txt\nA  y.txt\n")
		fmt.Fprint(os.Stderr, "warn\n")
		os.Exit(0)
	case "echo-stdin":
		b, _ := io.ReadAll(os.Stdin)
		for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
			fmt.Fprintln(os.Stdout, "in:"+l)
		}
		os.Exit(0)
	case "two-lines-exit3":
		fmt.Fprint(os.Stdout, "one\ntwo\n")
		os.Exit(3)
	case "huge-line":
		big := strings.Repeat("é", 1536*1024) // 3 MB, no newline until the end
		fmt.Fprint(os.Stdout, big+"\nafter\n")
		os.Exit(0)
	case "url-straddle":
		// A credential URL whose password crosses MaxObservedLine.
		pad := strings.Repeat("x", 4070)
		fmt.Fprint(os.Stdout, pad+" https://user:supersecretpassword@example.com/repo.git tail\nafter\n")
		os.Exit(0)
	case "read-stdin":
		b, _ := io.ReadAll(os.Stdin)
		fmt.Fprintf(os.Stdout, "read %d bytes\n", len(b))
		os.Exit(0)
	case "sleep":
		time.Sleep(10 * time.Second)
		os.Exit(0)
	case "tree":
		helperTree()
	}
}

func helper(mode string) Runner {
	return Runner{Bin: os.Args[0], Env: []string{"EXECX_HELPER=" + mode}}
}

func TestRunReturnsStdout(t *testing.T) {
	out, err := Runner{Bin: "git"}.Run(context.Background(), t.TempDir(), "--version")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(out), "git version") {
		t.Fatalf("got %q", out)
	}
}

func TestRunNonZeroIsCmdError(t *testing.T) {
	_, err := Runner{Bin: "git", Env: []string{"GIT_CEILING_DIRECTORIES=" + os.TempDir()}}.Run(context.Background(), t.TempDir(), "rev-parse", "HEAD")
	var ce *CmdError
	if !errors.As(err, &ce) {
		t.Fatalf("want CmdError, got %T %v", err, err)
	}
	if ce.ExitCode == 0 || !strings.Contains(ce.Stderr, "not a git repository") {
		t.Fatalf("bad CmdError: %+v", ce)
	}
}

func TestStreamSplitsCarriageReturn(t *testing.T) {
	var lines []string
	err := helper("crlf").Stream(context.Background(), "", func(l string) { lines = append(lines, l) }, "-test.run=TestHelperProcess")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(lines, []string{"a", "b", "c"}) {
		t.Fatalf("got %q", lines)
	}
}

func TestStreamStdout(t *testing.T) {
	var lines []string
	err := helper("stdout").StreamStdout(context.Background(), "", func(l string) { lines = append(lines, l) }, "-test.run=TestHelperProcess")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(lines, []string{"U  x.txt", "A  y.txt"}) {
		t.Fatalf("got %q", lines)
	}
}

func TestStreamStdoutInput(t *testing.T) {
	var lines []string
	err := helper("echo-stdin").StreamStdoutInput(context.Background(), "", []byte("secret\nb\n"),
		func(l string) { lines = append(lines, l) }, "-test.run=TestHelperProcess")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(lines, []string{"in:secret", "in:b"}) {
		t.Fatalf("got %q", lines)
	}
	out, err := helper("echo-stdin").RunInput(context.Background(), "", []byte("x\n"), "-test.run=TestHelperProcess")
	if err != nil || strings.TrimSpace(string(out)) != "in:x" {
		t.Fatalf("RunInput %q %v", out, err)
	}
}

func TestStreamCancelKills(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(100 * time.Millisecond); cancel() }()
	start := time.Now()
	err := helper("sleep").Stream(ctx, "", nil, "-test.run=TestHelperProcess")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("cancel did not kill process")
	}
}

func TestQueueSerializes(t *testing.T) {
	q := NewQueue()
	var inFlight, maxInFlight int32
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = q.Do(func() error {
				n := atomic.AddInt32(&inFlight, 1)
				for {
					m := atomic.LoadInt32(&maxInFlight)
					if n <= m || atomic.CompareAndSwapInt32(&maxInFlight, m, n) {
						break
					}
				}
				time.Sleep(time.Millisecond)
				atomic.AddInt32(&inFlight, -1)
				return nil
			})
		}()
	}
	wg.Wait()
	if maxInFlight != 1 {
		t.Fatalf("max in flight = %d", maxInFlight)
	}
}
