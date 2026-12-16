package execx

import (
	"context"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"
)

// recordObserver installs an observer for the test and returns its events.
func recordObserver(t *testing.T, want func(bin string, args []string, user bool) bool) func() []ProcEvent {
	t.Helper()
	var mu sync.Mutex
	var evs []ProcEvent
	fn := func(e ProcEvent) {
		mu.Lock()
		evs = append(evs, e)
		mu.Unlock()
	}
	if want == nil {
		SetObserver(fn)
	} else {
		SetObserverFiltered(fn, want)
	}
	t.Cleanup(func() { SetObserver(nil) })
	return func() []ProcEvent {
		mu.Lock()
		defer mu.Unlock()
		return append([]ProcEvent(nil), evs...)
	}
}

// procEvents keeps the events of the single process started with marker in its args.
func procEvents(evs []ProcEvent, marker string) []ProcEvent {
	var id uint64
	for _, e := range evs {
		if e.Kind == "start" && strings.Contains(strings.Join(e.Args, " "), marker) {
			id = e.Proc
		}
	}
	var out []ProcEvent
	for _, e := range evs {
		if id != 0 && e.Proc == id {
			out = append(out, e)
		}
	}
	return out
}

func TestObserverSeesStartOutExit(t *testing.T) {
	get := recordObserver(t, nil)
	dir := t.TempDir()
	_, err := helper("two-lines-exit3").Run(WithUser(context.Background()), dir, "-test.run=TestHelperProcess", "marker-a")
	if err == nil {
		t.Fatal("want exit error")
	}
	evs := procEvents(get(), "marker-a")
	var kinds []string
	for _, e := range evs {
		kinds = append(kinds, e.Kind)
	}
	if strings.Join(kinds, ",") != "start,out,out,exit" {
		t.Fatalf("kinds = %v (%+v)", kinds, evs)
	}
	if evs[1].Line != "one" || evs[2].Line != "two" {
		t.Fatalf("lines = %q %q", evs[1].Line, evs[2].Line)
	}
	st, ex := evs[0], evs[3]
	if st.Dir != dir || st.Bin == "" || !st.User {
		t.Fatalf("start = %+v", st)
	}
	if ex.Code != 3 || ex.Millis < 0 || !ex.User {
		t.Fatalf("exit = %+v", ex)
	}
}

func TestObserverStreamKinds(t *testing.T) {
	get := recordObserver(t, nil)
	// svn-style: progress on stdout ("out"), stderr is "err".
	if err := helper("stdout").StreamStdout(context.Background(), "", nil, "-test.run=TestHelperProcess", "marker-b"); err != nil {
		t.Fatal(err)
	}
	// git-style: progress on stderr, CR-split, delivered as "out".
	if err := helper("crlf").Stream(context.Background(), "", nil, "-test.run=TestHelperProcess", "marker-c"); err != nil {
		t.Fatal(err)
	}
	all := get()
	var b, c []string
	for _, e := range procEvents(all, "marker-b") {
		b = append(b, e.Kind+":"+e.Line)
	}
	for _, e := range procEvents(all, "marker-c") {
		c = append(c, e.Kind+":"+e.Line)
	}
	// stdout and stderr are copied by separate goroutines: order is only kept per stream.
	var bOut, bErr []string
	for _, l := range b {
		if strings.HasPrefix(l, "err:") {
			bErr = append(bErr, l)
		} else {
			bOut = append(bOut, l)
		}
	}
	if got := strings.Join(bOut, "|") + "/" + strings.Join(bErr, "|"); got != "start:|out:U  x.txt|out:A  y.txt|exit:/err:warn" {
		t.Errorf("StreamStdout events = %q", got)
	}
	if got := strings.Join(c, "|"); got != "start:|out:a|out:b|out:c|exit:" {
		t.Errorf("Stream events = %q", got)
	}
	for _, e := range procEvents(all, "marker-b") {
		if e.User {
			t.Errorf("background process flagged as user: %+v", e)
		}
	}
}

func TestObserverNeverSeesStdin(t *testing.T) {
	get := recordObserver(t, nil)
	if _, err := helper("read-stdin").RunInput(context.Background(), "", []byte("secret\n"), "-test.run=TestHelperProcess", "marker-d"); err != nil {
		t.Fatal(err)
	}
	if err := helper("read-stdin").StreamStdoutInput(context.Background(), "", []byte("secret\n"), nil, "-test.run=TestHelperProcess", "marker-e"); err != nil {
		t.Fatal(err)
	}
	evs := get()
	if len(procEvents(evs, "marker-d")) < 3 || len(procEvents(evs, "marker-e")) < 3 {
		t.Fatalf("events missing: %+v", evs)
	}
	for _, e := range evs {
		if strings.Contains(e.Line, "secret") || strings.Contains(strings.Join(e.Args, " "), "secret") {
			t.Fatalf("stdin leaked: %+v", e)
		}
	}
}

func TestObserverFilterSkipsOutput(t *testing.T) {
	get := recordObserver(t, func(bin string, args []string, user bool) bool { return false })
	if _, err := helper("stdout").Run(context.Background(), "", "-test.run=TestHelperProcess", "marker-f"); err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, e := range procEvents(get(), "marker-f") {
		kinds = append(kinds, e.Kind)
	}
	if strings.Join(kinds, ",") != "start,exit" {
		t.Fatalf("kinds = %v", kinds)
	}
}

func TestObserverStartFailure(t *testing.T) {
	get := recordObserver(t, nil)
	_, err := Runner{Bin: "definitely-not-a-binary-xyz"}.Run(context.Background(), "", "marker-g")
	if err == nil {
		t.Fatal("want error")
	}
	evs := procEvents(get(), "marker-g")
	if len(evs) != 2 || evs[1].Kind != "exit" || evs[1].Code != -1 {
		t.Fatalf("events = %+v", evs)
	}
}

func TestUserContext(t *testing.T) {
	if IsUser(context.Background()) {
		t.Fatal("background ctx is not user")
	}
	ctx, cancel := context.WithCancel(WithUser(context.Background()))
	defer cancel()
	if !IsUser(ctx) {
		t.Fatal("derived ctx lost the user flag")
	}
}

func TestObserverCapsLongLines(t *testing.T) {
	get := recordObserver(t, nil)
	// One 3 MB line without a newline on stdout (Run), and one long progress line (Stream).
	if _, err := helper("huge-line").Run(context.Background(), "", "-test.run=TestHelperProcess", "marker-h"); err != nil {
		t.Fatal(err)
	}
	if err := helper("huge-line").StreamStdout(context.Background(), "", nil, "-test.run=TestHelperProcess", "marker-i"); err != nil {
		t.Fatal(err)
	}
	for _, m := range []string{"marker-h", "marker-i"} {
		var lines []string
		for _, e := range procEvents(get(), m) {
			if e.Kind == "out" {
				lines = append(lines, e.Line)
			}
		}
		if len(lines) != 2 {
			t.Fatalf("%s: %d out lines", m, len(lines))
		}
		if len(lines[0]) > MaxObservedLine+len("…") || !strings.HasSuffix(lines[0], "…") || !strings.HasPrefix(lines[0], "éé") {
			t.Fatalf("%s: long line len %d suffix %q", m, len(lines[0]), lines[0][len(lines[0])-8:])
		}
		if !utf8.ValidString(lines[0]) {
			t.Fatalf("%s: truncated mid-rune", m)
		}
		if lines[1] != "after" {
			t.Fatalf("%s: second line = %q", m, lines[1])
		}
	}
}

// A long line is redacted before it is cut: a URL whose userinfo straddles the
// cut must not leak the start of its password.
func TestObserverRedactsBeforeTruncating(t *testing.T) {
	get := recordObserver(t, nil)
	if _, err := helper("url-straddle").Run(context.Background(), "", "-test.run=TestHelperProcess", "marker-u"); err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, e := range procEvents(get(), "marker-u") {
		if e.Kind == "out" {
			lines = append(lines, e.Line)
		}
	}
	if len(lines) != 2 || lines[1] != "after" {
		t.Fatalf("lines = %d", len(lines))
	}
	if strings.Contains(lines[0], "supers") || strings.Contains(lines[0], "user:") {
		t.Fatalf("credential leaked: %q", lines[0][len(lines[0])-40:])
	}
	if len(lines[0]) > MaxObservedLine+len("…") {
		t.Fatalf("line not capped: %d", len(lines[0]))
	}
	if !strings.Contains(lines[0], " https://example.com/") {
		t.Fatalf("redacted URL missing: %q", lines[0][len(lines[0])-60:])
	}
}

func TestTruncateLine(t *testing.T) {
	if s := truncateLine("short"); s != "short" {
		t.Fatal(s)
	}
	long := strings.Repeat("ệ", MaxObservedLine) // 3 bytes each
	got := truncateLine(long)
	if !utf8.ValidString(got) || len(got) > MaxObservedLine+len("…") || !strings.HasSuffix(got, "…") {
		t.Fatalf("len %d", len(got))
	}
}
