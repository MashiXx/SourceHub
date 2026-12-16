package app

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"sourcehub/internal/execx"
	"sourcehub/internal/fsx"
	"sourcehub/internal/redact"
)

// EventConsoleLines carries new console lines; payload []ConsoleLine, in Seq
// order. Lines may also be in a ConsoleHistory() result fetched meanwhile:
// the frontend merges by Seq.
const EventConsoleLines = "console:lines"

const (
	// consoleRingSize is how many lines the app keeps (all repos together).
	consoleRingSize = 5000
	// consoleFlushEvery is the minimum spacing of console:lines events.
	consoleFlushEvery = 50 * time.Millisecond
	// consoleMaxPending bounds raw events waiting to be processed. Only reached
	// if processing stalls; then the oldest out/err lines are dropped (never
	// start/exit) and counted — they would have left the ring anyway.
	consoleMaxPending = 50000
)

// ConsoleLine is one line of the console. Text has passed redact.
type ConsoleLine struct {
	Seq    uint64 `json:"seq"`
	Proc   uint64 `json:"proc"`
	RepoID string `json:"repoId"`
	Kind   string `json:"kind"`  // cmd | out | err | exit
	Text   string `json:"text"`  // cmd: "bin args…" (redacted, paths under the repo relative); out/err: the line; exit: ""
	Class  string `json:"class"` // write | network | read
	User   bool   `json:"user"`  // started by a user action (startOp)
	Code   int    `json:"code"`  // exit: exit code (-1: could not start / killed)
	Millis int64  `json:"millis"`
	Time   int64  `json:"time"` // unix ms when it happened
}

// ConsoleHistory returns the lines kept (oldest first, at most 5000).
func (a *App) ConsoleHistory() []ConsoleLine { return a.console.history() }

// ConsoleClear forgets every kept line; running processes keep reporting.
func (a *App) ConsoleClear() { a.console.clear() }

// consoleRepoFor returns the open repo whose root contains dir (the deepest
// one when nested), compared by fsx.PathKey; "" when none.
func (a *App) consoleRepoFor(dir string) (id, root string) {
	if dir == "" {
		return "", ""
	}
	key := fsx.PathKey(dir)
	a.mu.Lock()
	defer a.mu.Unlock()
	for rid, r := range a.repos {
		if len(rid) > len(id) && pathKeyWithin(key, rid) {
			id, root = rid, r.info.Root
		}
	}
	return id, root
}

// pathKeyWithin reports whether key equals base or lies below it.
func pathKeyWithin(key, base string) bool {
	if !strings.HasPrefix(key, base) {
		return false
	}
	if len(key) == len(base) || os.IsPathSeparator(base[len(base)-1]) {
		return true
	}
	return os.IsPathSeparator(key[len(base)])
}

// consoleClock is time for the console; a fake in tests.
type consoleClock interface {
	Now() time.Time
	After(d time.Duration) <-chan time.Time
}

type realClock struct{}

func (realClock) Now() time.Time                         { return time.Now() }
func (realClock) After(d time.Duration) <-chan time.Time { return time.After(d) }

// pendingEvent is a raw process event and when it was observed.
type pendingEvent struct {
	ev execx.ProcEvent
	at int64
}

type consoleProc struct {
	repoID string
	class  string
	user   bool
	keep   bool // record out/err lines
}

// console turns process events into redacted, classified lines, keeps the
// last consoleRingSize of them and emits them in batches.
//
// observe runs on the processes' pipe goroutines, so it only appends to
// pending under mu. Redaction, classification and repo lookup happen in
// drain (the flusher goroutine, or ConsoleHistory), never on a pipe.
type console struct {
	emit    func([]ConsoleLine)
	resolve func(dir string) (id, root string)
	clock   consoleClock

	mu      sync.Mutex // guards pending, dropped
	pending []pendingEvent
	dropped uint64
	kick    chan struct{}

	dmu    sync.Mutex // drain: guards everything below
	procs  map[uint64]*consoleProc
	ring   []ConsoleLine // circular, len ≤ consoleRingSize
	head   int           // index of the oldest line once the ring is full
	outbox []ConsoleLine // processed, not yet emitted (≤ consoleRingSize)
	seq    uint64
}

func newConsole(emit func([]ConsoleLine), resolve func(dir string) (string, string), clock consoleClock) *console {
	return &console{
		emit:    emit,
		resolve: resolve,
		clock:   clock,
		kick:    make(chan struct{}, 1),
		procs:   map[uint64]*consoleProc{},
	}
}

// consoleWants is the execx output filter: background commands that are not
// writes (status, log… run on refresh; svn status -u, log/cat/list URL run by
// history, blame, the repo browser and the post-op remote refresh) report only
// start/exit, so they cannot evict the output of an update or pull from the
// ring nor dump whole files into the console.
// Credential helpers (git credential…, svn auth) never report output: it
// carries passwords in clear (password=…).
func consoleWants(bin string, args []string, user bool) bool {
	if secretCommand(bin, args) {
		return false
	}
	return user || classifyCommand(bin, args) == "write"
}

// secretCommand reports commands whose output holds credentials.
func secretCommand(bin string, args []string) bool {
	switch strings.ToLower(binName(bin)) {
	case "git":
		sub, _ := gitSub(args)
		return sub == "credential" || strings.HasPrefix(sub, "credential-")
	case "svn":
		sub, _ := svnSub(args)
		return sub == "auth"
	}
	return false
}

// observe is the execx observer. It never blocks on I/O.
func (c *console) observe(ev execx.ProcEvent) {
	at := c.clock.Now().UnixMilli()
	c.mu.Lock()
	if len(c.pending) >= consoleMaxPending {
		c.dropOldestLineLocked()
	}
	c.pending = append(c.pending, pendingEvent{ev: ev, at: at})
	c.mu.Unlock()
	select {
	case c.kick <- struct{}{}:
	default:
	}
}

// dropOldestLineLocked removes the oldest pending out/err event (start/exit
// are kept so commands stay complete); c.mu must be held.
func (c *console) dropOldestLineLocked() {
	for i, p := range c.pending {
		if p.ev.Kind == "out" || p.ev.Kind == "err" {
			c.pending = append(c.pending[:i], c.pending[i+1:]...)
			c.dropped++
			return
		}
	}
	c.pending = c.pending[1:]
	c.dropped++
}

// drain processes pending events into the ring and the outbox.
func (c *console) drain() {
	c.dmu.Lock()
	defer c.dmu.Unlock()
	c.drainLocked()
}

func (c *console) drainLocked() {
	c.mu.Lock()
	batch := c.pending
	c.pending = nil
	dropped := c.dropped
	c.dropped = 0
	c.mu.Unlock()
	if dropped > 0 {
		log.Printf("console: dropped %d output lines (processing fell behind)", dropped)
	}
	for _, p := range batch {
		if line, ok := c.lineFor(p); ok {
			c.addLocked(line)
		}
	}
	c.trimOutboxLocked()
}

// lineFor turns one event into a console line (ok=false: not recorded).
func (c *console) lineFor(p pendingEvent) (ConsoleLine, bool) {
	ev := p.ev
	if ev.Kind == "start" {
		id, root := c.resolve(ev.Dir)
		cls := classifyCommand(ev.Bin, ev.Args)
		c.procs[ev.Proc] = &consoleProc{repoID: id, class: cls, user: ev.User, keep: consoleWants(ev.Bin, ev.Args, ev.User)}
		return ConsoleLine{Proc: ev.Proc, RepoID: id, Kind: "cmd", Text: commandText(ev.Bin, ev.Args, root),
			Class: cls, User: ev.User, Time: p.at}, true
	}
	pr := c.procs[ev.Proc]
	if pr == nil {
		return ConsoleLine{}, false
	}
	line := ConsoleLine{Proc: ev.Proc, RepoID: pr.repoID, Kind: ev.Kind, Class: pr.class, User: pr.user, Time: p.at}
	switch ev.Kind {
	case "exit":
		delete(c.procs, ev.Proc)
		line.Code, line.Millis = ev.Code, ev.Millis
		return line, true
	case "out", "err":
		if !pr.keep {
			return ConsoleLine{}, false
		}
		line.Text = redact.Text(ev.Line)
		// git prints progress and failures on the same stream; a failure line is an error.
		if line.Kind == "out" && (strings.HasPrefix(ev.Line, "fatal:") || strings.HasPrefix(ev.Line, "error:")) {
			line.Kind = "err"
		}
		return line, true
	}
	return ConsoleLine{}, false
}

// addLocked numbers line and appends it to the ring and the outbox; dmu held.
func (c *console) addLocked(line ConsoleLine) {
	c.seq++
	line.Seq = c.seq
	if len(c.ring) < consoleRingSize {
		c.ring = append(c.ring, line)
	} else {
		c.ring[c.head] = line
		c.head = (c.head + 1) % consoleRingSize
	}
	c.outbox = append(c.outbox, line)
}

// trimOutboxLocked keeps the newest consoleRingSize unsent lines (older ones
// have left the ring too; the frontend keeps no more). Called once per drain
// so a large drain stays linear; dmu held.
func (c *console) trimOutboxLocked() {
	if extra := len(c.outbox) - consoleRingSize; extra > 0 {
		n := copy(c.outbox, c.outbox[extra:])
		clear(c.outbox[n:])
		c.outbox = c.outbox[:n]
	}
}

// history drains pending events and returns the ring, oldest first.
func (c *console) history() []ConsoleLine {
	c.dmu.Lock()
	defer c.dmu.Unlock()
	c.drainLocked()
	out := make([]ConsoleLine, 0, len(c.ring))
	out = append(out, c.ring[c.head:]...)
	return append(out, c.ring[:c.head]...)
}

// clear forgets kept and unsent lines (and anything pending).
func (c *console) clear() {
	c.dmu.Lock()
	defer c.dmu.Unlock()
	c.drainLocked()
	c.ring, c.head, c.outbox = nil, 0, nil
}

// takeOutbox drains, then returns and empties the outbox.
func (c *console) takeOutbox() []ConsoleLine {
	c.dmu.Lock()
	defer c.dmu.Unlock()
	c.drainLocked()
	out := c.outbox
	c.outbox = nil
	return out
}

// run emits console:lines until ctx is done: at most one event per
// consoleFlushEvery, each carrying every line processed since the last one.
// The first lines after a quiet period go out at once.
func (c *console) run(ctx context.Context) {
	defer recoverLog("console")
	var last time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.kick:
		}
		if wait := last.Add(consoleFlushEvery).Sub(c.clock.Now()); wait > 0 {
			select {
			case <-ctx.Done():
				return
			case <-c.clock.After(wait):
			}
		}
		if lines := c.takeOutbox(); len(lines) > 0 {
			last = c.clock.Now()
			c.emit(lines)
		}
	}
}

// commandText is the console form of a command line: program base name and
// redacted arguments, absolute paths under root shown relative to it, and
// arguments with spaces quoted.
func commandText(bin string, args []string, root string) string {
	var b strings.Builder
	b.WriteString(binName(bin))
	var rootKey string
	if root != "" {
		rootKey = fsx.PathKey(root)
	}
	for _, a := range redact.Args(args) {
		if rootKey != "" && filepath.IsAbs(a) && pathKeyWithin(fsx.PathKey(a), rootKey) {
			if rel, err := filepath.Rel(root, a); err == nil {
				a = rel
			}
		}
		b.WriteByte(' ')
		if a == "" || strings.ContainsAny(a, " \t\"") {
			b.WriteByte('"')
			b.WriteString(strings.ReplaceAll(a, `"`, `\"`))
			b.WriteByte('"')
		} else {
			b.WriteString(a)
		}
	}
	return b.String()
}

// binName is the program's base name without .exe, lower-case-insensitive.
// Splits on both separators so a Windows path is handled on any OS.
func binName(bin string) string {
	if i := strings.LastIndexAny(bin, `/\`); i >= 0 {
		bin = bin[i+1:]
	}
	if len(bin) > 4 && strings.EqualFold(bin[len(bin)-4:], ".exe") {
		bin = bin[:len(bin)-4]
	}
	return bin
}

// classifyCommand labels a git or svn command line "write" (changes the
// working copy, index, refs or repository), "network" (talks to a remote
// without being a local write) or "read". Anything else is "read".
func classifyCommand(bin string, args []string) string {
	switch strings.ToLower(binName(bin)) {
	case "git":
		return classifyGit(args)
	case "svn":
		return classifySVN(args)
	}
	return "read"
}

// gitValueOpts are git global options that take the next argument as value.
var gitValueOpts = map[string]bool{
	"-c": true, "-C": true, "--git-dir": true, "--work-tree": true, "--namespace": true,
	"--super-prefix": true, "--config-env": true, "--exec-path": false, "--list-cmds": false,
}

// positionals returns args that do not start with '-'.
func positionals(args []string) []string {
	var out []string
	for _, a := range args {
		if a == "--" {
			break
		}
		if !strings.HasPrefix(a, "-") {
			out = append(out, a)
		}
	}
	return out
}

func hasAny(args []string, flags ...string) bool {
	for _, a := range args {
		if a == "--" {
			return false
		}
		for _, f := range flags {
			if a == f || (strings.HasPrefix(f, "--") && strings.HasPrefix(a, f+"=")) {
				return true
			}
		}
	}
	return false
}

func firstPositional(args []string) string {
	if p := positionals(args); len(p) > 0 {
		return p[0]
	}
	return ""
}

// gitSub returns the git subcommand after the global options, and its arguments.
func gitSub(args []string) (string, []string) {
	i := 0
	for i < len(args) && strings.HasPrefix(args[i], "-") {
		if gitValueOpts[args[i]] {
			i++
		}
		i++
	}
	if i >= len(args) {
		return "", nil
	}
	return args[i], args[i+1:]
}

func classifyGit(args []string) string {
	sub, rest := gitSub(args)
	switch sub {
	case "fetch", "pull", "push", "clone", "ls-remote":
		return "network"
	case "submodule":
		switch firstPositional(rest) {
		case "update", "add":
			return "network"
		case "init", "deinit", "sync", "set-url", "set-branch", "absorbgitdirs":
			return "write"
		}
		return "read"
	case "lfs":
		switch firstPositional(rest) {
		case "pull", "fetch", "push":
			return "network"
		case "checkout", "install", "track", "untrack", "migrate", "prune", "lock", "unlock":
			return "write"
		}
		return "read"
	case "commit", "merge", "rebase", "cherry-pick", "revert", "reset", "checkout", "switch",
		"add", "rm", "mv", "update-index", "apply", "restore", "am", "clean", "update-ref", "init", "gc":
		return "write"
	case "branch":
		if hasAny(rest, "-d", "-D", "--delete", "-m", "-M", "--move", "-c", "-C", "--copy",
			"-f", "--force", "-u", "--set-upstream-to", "--unset-upstream", "--edit-description") {
			return "write"
		}
		if !hasAny(rest, "-l", "--list", "-a", "--all", "-r", "--remotes", "--contains", "--merged", "--no-merged", "--points-at", "--show-current", "--format") &&
			len(positionals(rest)) > 0 {
			return "write" // git branch <name> [<start>]
		}
		return "read"
	case "tag":
		if hasAny(rest, "-l", "--list", "--contains", "--merged", "--no-merged", "--points-at", "-v", "--verify") || len(positionals(rest)) == 0 && !hasAny(rest, "-d", "--delete") {
			return "read"
		}
		return "write"
	case "stash":
		switch firstPositional(rest) {
		case "list", "show":
			return "read"
		}
		return "write"
	case "worktree":
		switch firstPositional(rest) {
		case "add", "remove", "move", "prune", "lock", "unlock", "repair":
			return "write"
		}
		return "read"
	case "remote":
		switch firstPositional(rest) {
		case "add", "remove", "rm", "rename", "set-url", "set-head", "set-branches":
			return "write"
		case "update", "prune":
			return "network"
		}
		return "read"
	case "config":
		if hasAny(rest, "--get", "--get-all", "--get-regexp", "--get-urlmatch", "--get-color", "--get-colorbool", "-l", "--list", "get", "list") {
			return "read"
		}
		if hasAny(rest, "--unset", "--unset-all", "--add", "--replace-all", "--rename-section", "--remove-section", "set", "unset") ||
			len(positionals(rest)) >= 2 {
			return "write"
		}
		return "read"
	case "notes":
		switch firstPositional(rest) {
		case "", "list", "show":
			return "read"
		}
		return "write"
	}
	return "read"
}

// svnValueOpts are svn options that take the next argument as value.
var svnValueOpts = map[string]bool{
	"--username": true, "--password": true, "--config-option": true, "--config-dir": true,
	"--trust-server-cert-failures": true,
}

var svnWrite = map[string]bool{
	"update": true, "up": true, "switch": true, "sw": true, "merge": true, "commit": true, "ci": true,
	"checkout": true, "co": true, "export": true, "copy": true, "cp": true, "move": true, "mv": true,
	"rename": true, "ren": true, "delete": true, "del": true, "remove": true, "rm": true, "add": true,
	"revert": true, "resolve": true, "resolved": true, "lock": true, "unlock": true,
	"propset": true, "pset": true, "ps": true, "propdel": true, "pdel": true, "pd": true,
	"changelist": true, "cl": true, "cleanup": true, "import": true, "mkdir": true,
	"upgrade": true, "relocate": true, "patch": true,
}

// svnSub returns the svn subcommand (first non-option) and every other argument.
func svnSub(args []string) (string, []string) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "-") {
			if svnValueOpts[a] {
				i++
			}
			continue
		}
		return a, append(append([]string(nil), args[:i]...), args[i+1:]...)
	}
	return "", nil
}

func classifySVN(args []string) string {
	sub, rest := svnSub(args)
	if sub == "" {
		return "read"
	}
	if svnWrite[sub] {
		return "write"
	}
	if (sub == "status" || sub == "st" || sub == "stat") && hasAny(rest, "-u", "--show-updates") {
		return "network"
	}
	for _, a := range rest {
		if strings.Contains(a, "://") || strings.HasPrefix(a, "^/") {
			return "network"
		}
	}
	return "read"
}
