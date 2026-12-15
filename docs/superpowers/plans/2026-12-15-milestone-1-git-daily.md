# SourceHub — Milestone 1 (Git hằng ngày) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A Windows desktop app that replaces Fork for daily Git work: open repos in tabs, see local changes, stage/unstage per file, commit (incl. amend), fetch/pull/push with progress and cancel, history as a list, and a diff viewer.

**Architecture:** Go backend (Wails v2) shells out to the `git` CLI and parses machine-readable output (`status --porcelain=v2 -z`, `log -z --format=…`). A per-repo write queue serializes mutating commands. The Svelte 5 + TypeScript + Tailwind v4 frontend calls Go through Wails bindings and receives progress/refresh through Wails events. Diffs ship as full old/new text and render in CodeMirror 6 merge view (split or unified).

**Tech Stack:** Go 1.27, Wails v2 (latest), Svelte 5, Vite, TypeScript, Tailwind CSS v4 (`@tailwindcss/vite`), CodeMirror 6 (`codemirror`, `@codemirror/merge`, `@codemirror/language-data`), `@lucide/svelte`, `@fontsource-variable/inter`, `@fontsource/jetbrains-mono`, `github.com/fsnotify/fsnotify`, Vitest.

**Spec:** `docs/superpowers/specs/2026-12-15-source-control-client-design.md` (milestone = §9 "Mốc đầu tiên"). Visual references: `docs/design-refs/ref-overview.png`, `docs/design-refs/ref-desktop-software.png` (Setproduct "Material Desktop System").

**Not in this plan (later milestones):** commit graph, hunk/line staging, 3-way merge, rebase/merge/cherry-pick/reset UI, stash, branch create/rename/delete, clone/init, blame, command palette, SVN.

## Global Constraints

- App name: **SourceHub** (spec's "ControlSVN" was a placeholder; the repo is named SourceHub). Go module path: `sourcehub`.
- Code lives at the repo root `d:\mashicode\SourceHub` (spec §header says `ControlSVN`; superseded).
- All VCS work goes through the `git` CLI; never go-git, never cgo.
- Git must be ≥ 2.30; if missing or older, show a clear message with an install link (`https://git-scm.com/download/win`).
- Every git child process: env `GIT_TERMINAL_PROMPT=0`, `GIT_OPTIONAL_LOCKS=0` for read commands, args prefixed `-c core.quotepath=false -c color.ui=false`; on Windows `HideWindow` + `CREATE_NO_WINDOW` so no console flashes.
- Mutating commands for one repo run through that repo's queue (never two at once → no `index.lock` races).
- Destructive actions (discard, force-with-lease push) require a confirm dialog.
- The app never stores Git passwords (credential helper / SSH agent only).
- Settings JSON at `%APPDATA%\SourceHub\settings.json` (`os.UserConfigDir()`).
- Log pages are 500 commits; every long list uses the virtual list component.
- Fonts: Inter for UI, JetBrains Mono for code, bundled via fontsource (no network).
- Icons: Lucide only. No Fork/SmartSVN logos, names or icons.
- Release build `wails build -clean -trimpath -ldflags "-s -w"` → exe ≤ 20 MB.
- UI copy is Vietnamese (e.g. "Thay đổi cục bộ", "Lịch sử", "Commit", "Hủy").

## UI Style (from the reference kit — applies to every frontend task)

- **8px grid.** Control height 28px (compact), row height 28px, panel padding 8/12px, radius 6px (buttons, inputs), 8px (cards/dialogs).
- **Layout (Fork-like, 3 columns):** tab bar (36px) → app bar (56px) → body = sidebar (default 240px) | main (list) | detail (files + diff). Splitters are draggable; sizes persist in `localStorage` key `sh.layout.<name>`.
- **App bar:** square icon buttons 48×44px, Lucide icon 18px above a 11px caption ("Fetch", "Pull", "Push"); hover = surface-3 background; a segmented control for view switch where useful; right side: repo name + branch chip.
- **Sidebar:** section headers in 11px UPPERCASE, letter-spacing 0.06em, muted color, caret + count on the right (`▾ NHÁNH  12`). Nav items 28px; tree depth indented 16px and shaded by gray steps; selected row = accent-tinted background + accent text.
- **Tabs:** compact, 32px tall, label + repo-kind badge (`git`) + branch, close `×` on hover; active tab merges into the app bar surface.
- **Chips** (branch/tag/HEAD labels in history): pastel fill, 1px border of same hue, 11px text, height 18px.
- **Colors** as CSS variables in `app.css`, theme via `[data-theme]`, default follows `prefers-color-scheme`:

| token | dark | light |
|---|---|---|
| `--surface-0` (window/sidebar) | `#1e1f22` | `#f3f4f6` |
| `--surface-1` (panels) | `#26282c` | `#ffffff` |
| `--surface-2` (inputs, hover) | `#2f3136` | `#eef0f3` |
| `--surface-3` (active/pressed) | `#3a3d43` | `#e2e5ea` |
| `--border` | `#3a3d43` | `#dfe2e7` |
| `--text` / `--text-muted` | `#e6e7ea` / `#9a9ea6` | `#1f2328` / `#6b7280` |
| `--accent` | `#4c8dff` | `#2563eb` |
| `--added` / `--deleted` / `--modified` / `--renamed` / `--untracked` / `--conflict` | `#3fb950` / `#f85149` / `#d29922` / `#a371f7` / `#8b949e` / `#ff7b72` | `#1a7f37` / `#cf222e` / `#9a6700` / `#8250df` / `#6e7781` / `#d1242f` |

- Font sizes: 13px body, 12px secondary, 11px captions/headers. Shadows only on popovers/dialogs (`0 8px 24px rgb(0 0 0 / .28)`).

## Review Focus

1. **Paths with spaces, Vietnamese/Unicode characters and renames** — status, stage, diff must work on `thư mục/tệp mới.txt` and on `R` entries; expected: shown and staged exactly as named. (Task 3 test)
2. **Repo with no commits yet** (fresh `git init`) — status, log and unstage must not error; log is empty, unstage uses `git rm --cached`. (Tasks 3, 4 tests)
3. **Branch with no upstream / detached HEAD** — push sets upstream to `origin` (or the only remote); pull returns a clear Vietnamese error instead of git's raw text; detached HEAD shows short hash in tab. (Task 5 test)
4. **Binary or huge files in diff** — no attempt to render; show "Tệp nhị phân" / "Tệp quá lớn (> 2 MB)". (Task 4 test)
5. **Git missing or too old** — app opens and shows guidance instead of crashing. (Task 2 test)

---

### Task 1: Scaffold Wails + Svelte 5 + Tailwind project

**Files:**
- Create: `go.mod`, `main.go`, `app.go` (temporary, replaced in Task 7), `wails.json`, `frontend/**` (from template), `frontend/src/app.css`, `.gitignore`
- Test: build commands only

**Interfaces:**
- Produces: a buildable Wails app; `frontend/src/app.css` holding the color/size tokens from **UI Style**; `npm test` (vitest) wired in `frontend/package.json`.

- [ ] **Step 1: Install Wails CLI and check environment**

Run: `go install github.com/wailsapp/wails/v2/cmd/wails@latest` then `wails doctor`
Expected: doctor reports WebView2 installed, Go and npm found, "Your system is ready".

- [ ] **Step 2: Generate template in scratch dir and move into repo root**

Run `wails init -n sourcehub -t svelte-ts` in the scratchpad, copy its contents into the repo root (keep existing `docs/`), set module to `sourcehub` in `go.mod`, set `"name": "SourceHub"`, `"outputfilename": "SourceHub"` in `wails.json`.

- [ ] **Step 3: Upgrade frontend to Svelte 5 + Vite 6 + Tailwind v4 + Vitest**

In `frontend/`: install `svelte@5 @sveltejs/vite-plugin-svelte@5 vite@6 typescript tailwindcss @tailwindcss/vite vitest svelte-check`, plus `@lucide/svelte @fontsource-variable/inter @fontsource/jetbrains-mono`. Update `vite.config.ts` (svelte + tailwindcss plugins), `main.ts` to `mount(App, { target })`. Add `"test": "vitest run"`. Write `app.css`: `@import "tailwindcss";`, font imports, the CSS variables from **UI Style**, `[data-theme=light]` overrides, `@theme` mapping (`--color-surface-1: var(--surface-1)` etc.) so Tailwind classes like `bg-surface-1 text-muted` work.

- [ ] **Step 4: Verify dev and release builds**

Run: `wails build -clean -trimpath -ldflags "-s -w"`
Expected: `build/bin/SourceHub.exe` exists and is ≤ 20 MB; launching shows the template page styled with Inter on `--surface-0`.

- [ ] **Step 5: Commit**

`.gitignore`: `build/bin/`, `frontend/node_modules/`, `frontend/dist/`, `.playwright-mcp/`.
```bash
git add -A && git commit -m "chore: scaffold Wails + Svelte 5 + Tailwind v4"
```

---

### Task 2: Process runner, write queue, git discovery

**Files:**
- Create: `internal/execx/runner.go`, `internal/execx/proc_windows.go`, `internal/execx/proc_other.go`, `internal/execx/queue.go`, `internal/vcs/git/binary.go`
- Test: `internal/execx/runner_test.go`, `internal/execx/queue_test.go`, `internal/vcs/git/binary_test.go`

**Interfaces:**
- Produces:
  - `type Runner struct { Bin string; Env []string }`
  - `func (r Runner) Run(ctx context.Context, dir string, args ...string) ([]byte, error)` — stdout; non-zero exit returns `*CmdError`.
  - `func (r Runner) Stream(ctx context.Context, dir string, onLine func(string), args ...string) error` — calls `onLine` for each stderr line split on `\r` or `\n` (git progress uses `\r`); ctx cancel kills the process.
  - `type CmdError struct { Args []string; ExitCode int; Stderr string }` with `Error()` returning trimmed stderr.
  - `type Queue struct{…}`; `func NewQueue() *Queue`; `func (q *Queue) Do(fn func() error) error` — runs fns one at a time in call order.
  - `package git`: `func FindGit() (path string, version string, err error)`; `var ErrGitNotFound, ErrGitTooOld error`; `func parseGitVersion(s string) (major, minor int, ok bool)`.

- [ ] **Step 1: Write failing tests**

```go
func TestRunReturnsStdout(t *testing.T)        // Runner{Bin:"git"}.Run(ctx, t.TempDir(), "--version") → output starts with "git version"
func TestRunNonZeroIsCmdError(t *testing.T)    // Run(ctx, dir, "rev-parse","HEAD") in non-repo → errors.As(err,&ce); ce.ExitCode != 0; ce.Stderr contains "not a git repository"
func TestStreamSplitsCarriageReturn(t *testing.T) // use helper process (os.Args[0] -test.run=TestHelper) writing "a\rb\nc\n" to stderr → lines == ["a","b","c"]
func TestStreamCancelKills(t *testing.T)       // helper sleeps 10s; cancel after 100ms → returns within 2s with ctx error
func TestQueueSerializes(t *testing.T)         // 20 goroutines Do(fn) where fn increments an in-flight counter; max in-flight == 1
func TestParseGitVersion(t *testing.T)         // "git version 2.45.1.windows.1\n"→(2,45,true); "git version 2.29.0"→(2,29,true); "garbage"→ok=false
func TestFindGitTooOld(t *testing.T)           // via an injectable `versionOf func(path string) (string, error)` returning "git version 2.29.2" → ErrGitTooOld
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/...`
Expected: FAIL (undefined: Runner, NewQueue, parseGitVersion…)

- [ ] **Step 3: Implement**

`Run`/`Stream` use `exec.CommandContext`; `applyProcAttr(cmd)` in `proc_windows.go` sets `SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}`; no-op in `proc_other.go`. Env = `os.Environ()` + `r.Env`. Queue = buffered channel worker or a `sync.Mutex` (call-order fairness not required beyond FIFO of a mutex in practice; use a single goroutine + chan for strict FIFO). `FindGit` uses `exec.LookPath("git")`, requires ≥ 2.30.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/...` — Expected: PASS

- [ ] **Step 5: Commit** — `feat(execx): process runner, write queue, git discovery`

---

### Task 3: VCS types, repo detection, git status/stage/unstage/discard

**Files:**
- Create: `internal/vcs/types.go`, `internal/detect/detect.go`, `internal/vcs/git/repo.go`, `internal/vcs/git/status.go`, `internal/vcs/git/testutil_test.go`
- Test: `internal/detect/detect_test.go`, `internal/vcs/git/status_test.go`

**Interfaces:**
- Produces (`package vcs`):
  ```go
  type Kind string // "git" | "svn"
  type ChangeKind string // "modified","added","deleted","renamed","copied","typechange","untracked","conflicted"
  type FileChange struct { Path, OldPath string; Kind ChangeKind; Staged bool }
  type Status struct { Branch, Upstream, HeadShort string; Detached, NoCommits bool; Ahead, Behind int; Staged, Unstaged []FileChange }
  type Capabilities struct { Staging, Stash, Rebase bool }
  type Commit struct { Hash, ShortHash string; Parents []string; Author, Email string; Time int64; Subject, Body string; Refs []string }
  type Branch struct { Name, Upstream, Hash string; Remote, Current bool }
  type DiffRequest struct { Path, OldPath string; Staged bool; Commit string } // Commit=="" → working tree
  type FileDiff struct { Path, Old, New string; Binary, TooLarge bool }
  type LogQuery struct { Skip, Limit int }
  type PullOptions struct { Rebase bool }
  type PushOptions struct { ForceWithLease bool }
  type Repository interface {
      Kind() Kind; Root() string; Capabilities() Capabilities
      Status(ctx) (Status, error)
      Stage(ctx, paths []string) error; Unstage(ctx, paths []string) error; Discard(ctx, changes []FileChange) error
      Commit(ctx, message string, amend bool) error; HeadMessage(ctx) (string, error)
      Log(ctx, q LogQuery) ([]Commit, error); CommitFiles(ctx, hash string) ([]FileChange, error)
      FileDiff(ctx, req DiffRequest) (FileDiff, error); Branches(ctx) ([]Branch, error)
      Fetch(ctx, progress func(string)) error; Pull(ctx, o PullOptions, progress func(string)) error; Push(ctx, o PushOptions, progress func(string)) error
  }
  ```
  (`ctx` = `context.Context`.) In this task only `Status/Stage/Unstage/Discard` are implemented; other methods are added by Tasks 4–5 (stub returning `errors.New("chưa hỗ trợ")` until then so the type satisfies the interface).
- `package detect`: `func Detect(path string) (Result, error)`; `type Result struct { Root string; Kind vcs.Kind; Ambiguous bool; Alt string }` (when `.git` and `.svn` sit in the same dir: `Ambiguous=true`, `Root` = that dir, `Kind="git"`); `var ErrNotRepo`.
- `package git`: `func Open(r execx.Runner, root string) *Repo`; `func parseStatusV2(out []byte) (vcs.Status, error)`.
- Test helper (`testutil_test.go`): `newTestRepo(t) (dir string, run func(args ...string) string)` — `git init -b main`, sets `user.name`/`user.email`, `core.autocrlf=false`.

- [ ] **Step 1: Write failing tests**

```go
// detect_test.go
func TestDetectGitDir(t *testing.T)        // tmp/.git (dir), Detect(tmp/a/b) → Root=tmp, Kind=git
func TestDetectGitFile(t *testing.T)       // tmp/.git is a file "gitdir: ..." → Kind=git
func TestDetectNearestWins(t *testing.T)   // tmp/.svn and tmp/sub/.git; Detect(tmp/sub/x) → Root=tmp/sub, Kind=git
func TestDetectSameLevelAmbiguous(t *testing.T) // tmp/.git + tmp/.svn → Ambiguous=true
func TestDetectNone(t *testing.T)          // → errors.Is(err, ErrNotRepo)

// status_test.go
func TestParseStatusV2Fixture(t *testing.T) // fixture bytes covering: "# branch.oid", "# branch.head main", "# branch.upstream origin/main", "# branch.ab +2 -1", "1 .M ...", "1 A. ...", "2 R. ... R100 new\x00old", "u UU ...", "? path"; assert Ahead=2 Behind=1, rename has OldPath, conflicted in Unstaged with Kind conflicted, a "MM" entry appears in both lists
func TestStatusUnicodePaths(t *testing.T)   // real repo: create "thư mục/tệp mới.txt" → Unstaged[0].Path == "thư mục/tệp mới.txt", Kind untracked; Stage it → Staged[0].Kind added
func TestStatusNoCommits(t *testing.T)      // fresh init → NoCommits=true, Branch="main", no error
func TestUnstageNoCommits(t *testing.T)     // stage a file in fresh repo, Unstage → file back in Unstaged as untracked
func TestDiscard(t *testing.T)              // modified tracked file restored to HEAD content; untracked file deleted; staged part of an "MM" file kept
```

- [ ] **Step 2: Run to verify fail** — `go test ./internal/...` → FAIL (undefined)

- [ ] **Step 3: Implement**

Status: `git status --porcelain=v2 --branch -z --untracked-files=all`. `branch.oid (initial)` → `NoCommits`; `branch.head (detached)` → `Detached`, `HeadShort` = first 7 of oid. XY: X≠'.' → staged entry, Y≠'.' → unstaged entry. Stage: `add -A -- <paths>`. Unstage: `restore --staged -- <paths>`, or `rm --cached -r -q -- <paths>` when `NoCommits`. Discard: untracked → `os.RemoveAll(filepath.Join(root, p))` after checking the path stays inside root; others → `restore --worktree -- <paths>`. Writes go through the repo's `execx.Queue`. Paths > 100 per call are chunked (Windows command-line limit).

- [ ] **Step 4: Run to verify pass** — `go test ./internal/...` → PASS

- [ ] **Step 5: Commit** — `feat(git): repo detection and status/stage/unstage/discard`

---

### Task 4: Git commit, log, commit files, branches, file diff

**Files:**
- Create: `internal/vcs/git/commit.go`, `internal/vcs/git/log.go`, `internal/vcs/git/diff.go`, `internal/vcs/git/branches.go`
- Test: `internal/vcs/git/log_test.go`, `internal/vcs/git/diff_test.go`, `internal/vcs/git/commit_test.go`

**Interfaces:**
- Consumes: Task 3 types, `newTestRepo`.
- Produces: implementations of `Commit, HeadMessage, Log, CommitFiles, FileDiff, Branches` on `*git.Repo`; `func parseLog(out []byte) ([]vcs.Commit, error)`; `const maxDiffBytes = 2 << 20`.

- [ ] **Step 1: Write failing tests**

```go
func TestCommitAndAmend(t *testing.T)   // stage+Commit("first\n\nbody") → Log[0].Subject=="first", Body=="body"; Commit("fixed", amend=true) → len(Log)==1, Subject=="fixed"
func TestCommitEmptyMessageRejected(t *testing.T) // Commit("   ", false) → error, no git call
func TestLogPaging(t *testing.T)        // 7 commits; Log({Skip:0,Limit:5}) len 5 newest first; Log({Skip:5,Limit:5}) len 2
func TestLogNoCommits(t *testing.T)     // fresh repo → empty slice, nil error
func TestLogRefs(t *testing.T)          // tag v1 on HEAD → Refs contains "HEAD -> main" and "tag: v1"
func TestParseLogFieldsWithNewlines(t *testing.T) // fixture with body containing blank lines and "|" chars parses intact
func TestCommitFilesRootAndRename(t *testing.T) // root commit lists added files; a later `git mv a b` commit → Kind renamed, OldPath "a"
func TestFileDiffWorkingStagedCommit(t *testing.T) // working: Old=index content, New=disk content; Staged: Old=HEAD, New=index; Commit: Old=parent, New=commit
func TestFileDiffBinary(t *testing.T)   // file with \x00 → Binary=true, Old/New empty
func TestFileDiffTooLarge(t *testing.T) // 3 MB text file → TooLarge=true
func TestFileDiffUntrackedAndDeleted(t *testing.T) // untracked → Old="" New=content; deleted → New=""
func TestBranches(t *testing.T)         // main + feature; Current marks main; Remote=false
```

- [ ] **Step 2: Run to verify fail** — `go test ./internal/vcs/git/` → FAIL

- [ ] **Step 3: Implement**

Commit: message via `commit -F -` (stdin) — add `RunInput(ctx, dir, stdin []byte, args...)` to `execx.Runner`. Log: `log -z --format=%H%x1f%h%x1f%P%x1f%an%x1f%ae%x1f%at%x1f%D%x1f%s%x1f%b --skip=N -n M` (records split on `\x00`, fields on `\x1f`); on `NoCommits` return empty. CommitFiles: `diff-tree -r -z --name-status -M --root --no-commit-id <hash>` (first parent only). FileDiff contents: `git show <rev>:<path>` (`:path` for index, missing → ""), working tree from disk; binary = NUL in first 8000 bytes of either side; size check before reading full blob (`cat-file -s`). Branches: `for-each-ref --format=%(refname)%1f%(objectname:short)%1f%(upstream:short)%1f%(HEAD) refs/heads refs/remotes` (skip `*/HEAD`).

- [ ] **Step 4: Run to verify pass** — PASS

- [ ] **Step 5: Commit** — `feat(git): commit, paged log, commit files, branches, file diff`

---

### Task 5: Fetch / pull / push with progress, cancel and upstream handling

**Files:**
- Create: `internal/vcs/git/remote.go`
- Test: `internal/vcs/git/remote_test.go`

**Interfaces:**
- Consumes: `Runner.Stream`, Queue, Status.
- Produces: `Fetch/Pull/Push` on `*git.Repo`; `var ErrNoUpstream, ErrNoRemote, ErrDetached error` with Vietnamese messages: `"Nhánh hiện tại chưa theo dõi nhánh remote nào"`, `"Repo chưa có remote"`, `"Đang ở trạng thái detached HEAD"`.

- [ ] **Step 1: Write failing tests** (use a bare repo in `t.TempDir()` as `origin`)

```go
func TestPushSetsUpstream(t *testing.T)   // new branch, no upstream → Push → Status().Upstream=="origin/main"
func TestPushPicksOnlyRemote(t *testing.T) // single remote named "up" → pushes there
func TestPushNoRemote(t *testing.T)       // → errors.Is(err, ErrNoRemote)
func TestPullNoUpstream(t *testing.T)     // → errors.Is(err, ErrNoUpstream)
func TestPullDetached(t *testing.T)       // checkout --detach → ErrDetached
func TestFetchThenPull(t *testing.T)      // clone B pushes commit; A.Fetch → Behind==1; A.Pull(Rebase:false) → Behind==0
func TestPushForceWithLease(t *testing.T) // amend after push, Push(ForceWithLease) succeeds; plain Push fails with CmdError
func TestProgressLinesReported(t *testing.T) // progress callback receives ≥1 line during Fetch with --progress
```

- [ ] **Step 2: Run to verify fail** — FAIL

- [ ] **Step 3: Implement**

All three run through the queue with `Stream` and `--progress`. Fetch: `fetch --all --prune --progress`. Pull: check Detached/Upstream first, then `pull --progress [--rebase|--no-rebase]`. Push: if no upstream → remote = `origin` if present else the only remote (`git remote`), else `ErrNoRemote`; run `push --progress -u <remote> HEAD:refs/heads/<branch>`; with upstream → `push --progress [--force-with-lease]`.

- [ ] **Step 4: Run to verify pass** — PASS

- [ ] **Step 5: Commit** — `feat(git): fetch/pull/push with progress and upstream handling`

---

### Task 6: Settings store and file watcher

**Files:**
- Create: `internal/settings/settings.go`, `internal/watch/watch.go`
- Test: `internal/settings/settings_test.go`, `internal/watch/watch_test.go`

**Interfaces:**
- Produces:
  - `type RecentRepo struct { Path, Name string; Kind vcs.Kind; OpenedAt int64 }`
  - `type Settings struct { Recent []RecentRepo; OpenTabs []string; KindChoice map[string]vcs.Kind; Theme string /* "system"|"dark"|"light" */ }`
  - `func Load(path string) (*Settings, error)` (missing file → defaults), `func (s *Settings) Save(path string) error` (write temp file + rename), `func (s *Settings) Touch(r RecentRepo)` (move to front, dedupe by path case-insensitively, cap 20), `func DefaultPath() string`.
  - `func Watch(ctx context.Context, root string, ignore func(dir string) bool, debounce time.Duration, onChange func()) error`

- [ ] **Step 1: Write failing tests**

```go
func TestLoadMissingGivesDefaults(t *testing.T) // Theme=="system", Recent empty
func TestSaveLoadRoundTrip(t *testing.T)
func TestTouchDedupesAndCaps(t *testing.T)      // touching "D:\\a" and "d:\\A" keeps one; 25 entries → 20
func TestCorruptFileGivesDefaultsAndBackup(t *testing.T) // invalid JSON → defaults, original renamed to settings.json.bak
func TestWatchDebounces(t *testing.T)           // write 10 files within 100ms, debounce 300ms → onChange called once (allow ≤2)
func TestWatchIgnoresGitObjects(t *testing.T)   // writes under .git/objects → no call; write .git/HEAD → call
func TestWatchNewSubdir(t *testing.T)           // mkdir sub, then write sub/f → call (new dirs get added)
```

- [ ] **Step 2: Run to verify fail** — FAIL

- [ ] **Step 3: Implement** — fsnotify; walk `root` adding each dir except `ignore(dir)` and `.git` internals; inside `.git` watch only the `.git` dir itself and `refs/` (covers HEAD, index, refs). Ignore events on `index.lock`. Timer-reset debounce.

- [ ] **Step 4: Run to verify pass** — PASS

- [ ] **Step 5: Commit** — `feat: settings store and debounced file watcher`

---

### Task 7: Wails-bound App service

**Files:**
- Create: `internal/app/app.go`, `internal/app/ops.go`; Modify: `main.go`; Delete: root `app.go`
- Test: `internal/app/app_test.go`

**Interfaces:**
- Consumes: everything above.
- Produces (methods on `*app.App`, bound in `main.go`; Wails generates `frontend/wailsjs/go/app/App.{js,d.ts}`):
  ```go
  type RepoInfo struct { ID, Name, Root string; Kind vcs.Kind; Capabilities vcs.Capabilities }
  type GitInfo struct { OK bool; Version, Error string }
  func (a *App) GitInfo() GitInfo
  func (a *App) PickFolder() (string, error)
  func (a *App) OpenRepo(path string) (RepoInfo, error)            // error "ambiguous:<root>" when Detect.Ambiguous and no KindChoice; SVN → error "SVN sẽ được hỗ trợ ở phiên bản sau"
  func (a *App) OpenRepoAs(path string, kind vcs.Kind) (RepoInfo, error) // stores KindChoice
  func (a *App) CloseRepo(id string)
  func (a *App) RestoreTabs() []RepoInfo                            // reopens Settings.OpenTabs, skips missing
  func (a *App) RecentRepos() []settings.RecentRepo
  func (a *App) GetSettings() settings.Settings; func (a *App) SetTheme(theme string) error
  func (a *App) Status(id string) (vcs.Status, error)
  func (a *App) Stage(id string, paths []string) error; Unstage(...); Discard(id string, changes []vcs.FileChange) error
  func (a *App) Commit(id, message string, amend bool) error; HeadMessage(id string) (string, error)
  func (a *App) Log(id string, q vcs.LogQuery) ([]vcs.Commit, error); CommitFiles(id, hash string) ([]vcs.FileChange, error)
  func (a *App) FileDiff(id string, req vcs.DiffRequest) (vcs.FileDiff, error); Branches(id string) ([]vcs.Branch, error)
  func (a *App) StartFetch(id string) string; StartPull(id string, rebase bool) string; StartPush(id string, forceWithLease bool) string // return opID
  func (a *App) CancelOp(opID string)
  ```
  Events (payload JSON): `"op:progress" {opId, repoId, line}`, `"op:done" {opId, repoId, error}` (error "" on success, "canceled" on cancel), `"repo:changed" {repoId}` (from watcher and after every successful mutation).
  Event emission goes through an injected `emit func(name string, data any)` so tests don't need a Wails runtime.

- [ ] **Step 1: Write failing tests**

```go
func TestOpenRepoTwiceSameID(t *testing.T)      // opening same root twice returns same ID, one tab
func TestOpenNonRepo(t *testing.T)              // error message contains "không phải repo"
func TestOpenAmbiguousThenChoose(t *testing.T)  // error starts "ambiguous:"; OpenRepoAs(git) works; next OpenRepo succeeds without asking
func TestOpenRecordsRecentAndTabs(t *testing.T) // settings file in t.TempDir() updated
func TestOpEmitsDoneAndChanged(t *testing.T)    // StartFetch on repo with bare origin → fake emit receives op:done error "" then repo:changed
func TestCancelOpEmitsCanceled(t *testing.T)    // op blocked on a fake Repository; CancelOp → op:done error "canceled"
func TestUnknownRepoID(t *testing.T)            // Status("nope") → error
```

- [ ] **Step 2: Run to verify fail** — FAIL

- [ ] **Step 3: Implement** — `NewApp(settingsPath string, emit func(string, any))`; `Startup(ctx)` sets the Wails ctx and real emit (`runtime.EventsEmit`); each open repo holds `vcs.Repository`, watcher cancel func; repo ID = lowercase cleaned root. `main.go`: window 1280×800, min 960×600, `BackgroundColour` `#1e1f22`, `Frameless: false`, bind `app`.

- [ ] **Step 4: Run to verify pass** — `go test ./...` PASS; `wails generate module` produces bindings.

- [ ] **Step 5: Commit** — `feat(app): Wails service for repos, operations and events`

---

### Task 8: Frontend shell — tabs, app bar, sidebar, welcome, theme

**Files:**
- Create: `frontend/src/lib/api.ts`, `frontend/src/lib/state.svelte.ts`, `frontend/src/lib/format.ts`, `frontend/src/lib/components/{TabBar,AppBar,Sidebar,Welcome,SplitPane,ConfirmDialog,Toast}.svelte`; Modify: `frontend/src/App.svelte`
- Test: `frontend/src/lib/format.test.ts`

**Interfaces:**
- Consumes: bindings from Task 7.
- Produces:
  - `api.ts`: re-exports typed wrappers of all App methods; `onEvent<T>(name: string, cb: (p: T) => void): () => void`.
  - `state.svelte.ts`: `tabs: RepoInfo[]`, `activeId: string | null`, `view: Record<string, 'changes' | 'history'>`, `status: Record<string, Status>`, functions `openPath(path)`, `closeTab(id)`, `refresh(id)`; subscribes to `repo:changed` → `refresh`.
  - `format.ts`: `relativeTime(unixSec: number, now: number): string` (Vietnamese: "vừa xong", "5 phút trước", "3 giờ trước", "hôm qua", else `dd/MM/yyyy`), `changeLetter(k: ChangeKind): 'M'|'A'|'D'|'R'|'C'|'T'|'?'|'!'`.
  - `SplitPane.svelte` props: `{ name: string; direction: 'h'|'v'; initial: number; min: number }` with two snippets `a`, `b`.
  - `ConfirmDialog.svelte`: `confirm(opts: { title: string; message: string; danger?: boolean; okLabel: string }): Promise<boolean>` exported from module script.

- [ ] **Step 1: Write failing tests** — `format.test.ts`: `relativeTime(now-30, now)=="vừa xong"`, `now-300 → "5 phút trước"`, `now-3*3600 → "3 giờ trước"`, yesterday → `"hôm qua"`, 10 days → `"05/12/2026"` form; `changeLetter("untracked")=="?"`.

- [ ] **Step 2: Run to verify fail** — `cd frontend && npm test` → FAIL

- [ ] **Step 3: Implement** following **UI Style**. App bar buttons: Fetch, Pull, Push (wired in Task 10), view segmented control "Thay đổi cục bộ | Lịch sử", branch chip. Sidebar sections: `THAY ĐỔI CỤC BỘ (n)`, `LỊCH SỬ`, `▾ NHÁNH`, `▾ REMOTE`, `▾ TAG` from `Branches`. Welcome (no tabs): "Mở thư mục…" button + recent list; if `GitInfo().OK` is false, a banner with the error and the install link. Ambiguous open → dialog "Thư mục này có cả Git và SVN — dùng loại nào?". Theme: `data-theme` on `<html>` from settings (`system` follows `matchMedia`). Keyboard: `Ctrl+O` open, `Ctrl+W` close tab, `Ctrl+Tab` next tab. Tabs restored on launch via `RestoreTabs()`.

- [ ] **Step 4: Verify** — `npm test` PASS; `npm run check` (svelte-check) 0 errors; `wails dev`, open this repo, screenshot at `http://localhost:34115` via Playwright: tab with `git` badge and `main`, sidebar headers uppercase, both themes legible.

- [ ] **Step 5: Commit** — `feat(ui): app shell with tabs, app bar, sidebar, theme`

---

### Task 9: Local Changes view, commit box, diff viewer

**Files:**
- Create: `frontend/src/lib/virtual.ts`, `frontend/src/lib/components/VirtualList.svelte`, `frontend/src/lib/views/{LocalChanges,FileList,CommitBox,DiffView}.svelte`
- Test: `frontend/src/lib/virtual.test.ts`

**Interfaces:**
- Produces:
  - `virtual.ts`: `visibleRange(scrollTop: number, viewport: number, rowH: number, count: number, overscan = 8): { start: number; end: number }`.
  - `VirtualList.svelte` props: `{ count: number; rowHeight: number; row: Snippet<[number]>; onEndReached?: () => void }` (fires when last 50 rows visible).
  - `DiffView.svelte` props: `{ diff: FileDiff | null; mode: 'split' | 'unified' }` — mode persisted in `localStorage` `sh.diffMode`; language from `@codemirror/language-data` by filename; read-only; theme follows `data-theme`.
  - `FileList.svelte` props: `{ files: FileChange[]; selected: string | null; onSelect(f); onPrimary(f[]) ; primaryLabel: string }` — multi-select with Ctrl/Shift, double-click or `Space` triggers `onPrimary`.

- [ ] **Step 1: Write failing tests** — `visibleRange(0, 280, 28, 1000)` → `{start:0, end:18}`; `visibleRange(2800, 280, 28, 1000)` → `{start:92, end:118}`; near end clamps `end` to `count`; `count=0` → `{0,0}`.

- [ ] **Step 2: Run to verify fail** — FAIL

- [ ] **Step 3: Implement** — LocalChanges layout: left column split vertically: "CHƯA STAGE (n)" list with "Stage tất cả", "STAGED (n)" list with "Bỏ stage tất cả", then CommitBox; right: DiffView of the selected file (working or staged). Context menu on unstaged: "Hủy thay đổi…" → ConfirmDialog (danger, okLabel "Hủy thay đổi") → `Discard`. Status letters colored by `--added/--modified/...`; renamed shows `old → new`. CommitBox: subject+body textarea, char counter on first line (warn > 72), checkbox "Amend" (prefills `HeadMessage`), button "Commit" disabled when nothing staged (unless amend) or empty message; `Ctrl+Enter` commits. Binary/TooLarge diffs show a centered note ("Tệp nhị phân", "Tệp quá lớn (> 2 MB)").

- [ ] **Step 4: Verify** — `npm test` PASS, `npm run check` clean; in `wails dev` with a scratch repo containing a Unicode filename: stage, unstage, discard (confirm shown), commit, amend; diff toggles split/unified. Screenshot both themes.

- [ ] **Step 5: Commit** — `feat(ui): local changes, commit box, diff viewer`

---

### Task 10: History view, operations bar, release build

**Files:**
- Create: `frontend/src/lib/views/{History,CommitDetail}.svelte`, `frontend/src/lib/components/OpProgress.svelte`; Modify: `AppBar.svelte`, `README.md` (create)
- Test: `frontend/src/lib/ops.test.ts`, `frontend/src/lib/ops.ts`

**Interfaces:**
- Consumes: `Log`, `CommitFiles`, `FileDiff{Commit}`, `StartFetch/Pull/Push`, `CancelOp`, events.
- Produces: `ops.ts`: `lastProgress(line: string): { phase: string; percent: number | null }` — parses git lines like `"Receiving objects:  45% (450/1000)"` → `{phase:"Receiving objects", percent:45}`; `"remote: Counting objects: 100% (5/5), done."` → `{phase:"remote: Counting objects", percent:100}`; other → `{phase: line, percent: null}`.

- [ ] **Step 1: Write failing tests** for `lastProgress` with the three cases above.

- [ ] **Step 2: Run to verify fail** — FAIL

- [ ] **Step 3: Implement**
  - History: VirtualList rows (28px): subject + ref chips (UI Style chips; HEAD accent, tags amber, remotes violet), author, `relativeTime`, short hash in mono; loads 500 per page via `onEndReached`. Selecting a commit shows CommitDetail below (SplitPane v): header (full hash copyable, author, date, full message), file list → DiffView with `Commit` set.
  - App bar: Fetch / Pull (dropdown: "Merge" | "Rebase", remembered) / Push (dropdown item "Push (force-with-lease)…" → danger confirm). While an op runs: OpProgress strip under the app bar with phase, progress bar, "Hủy" button; buttons disabled for that repo. Ahead/behind badges on Pull/Push buttons from Status. Errors from `op:done` shown in a Toast with the full git stderr expandable.
  - README.md: requirements (Windows 11, git ≥ 2.30, WebView2), dev (`wails dev`), test (`go test ./...`, `cd frontend && npm test`), build command.

- [ ] **Step 4: Verify end to end**

Run: `go test ./...` and `cd frontend && npm test && npm run check` → all PASS.
Run: `wails build -clean -trimpath -ldflags "-s -w"` → `build/bin/SourceHub.exe` ≤ 20 MB.
Manual (in the exe) against a repo with a bare local `origin`: commit → Push (upstream set) → second clone pushes → Fetch shows behind 1 → Pull → history shows the commit; cancel a fetch to a slow/unreachable remote shows "Đã hủy". Log scroll on a repo with ≥ 10k commits (e.g. clone of `git/git` shallow `--depth 20000`) stays smooth and pages in.

- [ ] **Step 5: Commit** — `feat(ui): history view, fetch/pull/push with progress; release build`
