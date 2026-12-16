# Performance measurements

Measured 2026-12-15 for review item 12 of `docs/reviews/codex-review-2.md`. Every number below
comes from an actual run of the harnesses in this repo. Rerun them after changes that touch
status, staging, log, diff, list rendering or the diff view.

## Machine

| | |
|---|---|
| CPU | Intel Core i5-10400 @ 2.90 GHz, 6 cores / 12 threads |
| RAM | 32 GB |
| Disk | NVMe SSD (SK hynix HFM001TD3JX013N, 1 TB), NTFS |
| OS | Windows 11 Pro 10.0.26300 |
| Tools | Go 1.27.4 · git 2.45.1.windows.1 (`core.fscache=true`, no fsmonitor/untracked cache) · svn 1.14.2 · Node 22.14 |
| Browser (frontend) | Headless Chromium (Playwright 1.66 driving the cached Chromium build 1255), 1280×800, DPR 1 |

## Backend (Go, real git/svn on generated repos)

Harness: `internal/bench`. It is opt-in, so a normal `go test ./...` skips it in about 0.03 s:

```powershell
$env:SOURCEHUB_BENCH=1
go test ./internal/bench -run 'TestPerfReport|TestSVNSelectionScaling' -v -timeout 40m
# optional: $env:SOURCEHUB_BENCH_DIR=<dir> keeps/reuses the fixtures, $env:SOURCEHUB_BENCH_RUNS=<n>
go test ./internal/bench -run XXX -bench . -benchtime 5x   # same operations as Go benchmarks
```

Fixtures are generated once per run in a temp dir. On this machine they take 27 s for the git
status repo, 3.5 s for git history and 4 min 44 s for SVN (svnadmin load of 5,000 revisions plus
checkout).

| Fixture | Contents |
|---|---|
| `git-status` | 3,000 committed files in 40 dirs, all modified in the working tree, plus 2,000 untracked files in 20 dirs. That gives **5,000 changes**. |
| `git-history` | Built with `git fast-import`: **20,000 commits**. Commit 2 touches **2,001 files** (2,000 small files + `big.txt`). `big.txt` is **1.16 MB** (20,000 lines) and is also modified in the working tree. |
| `svn` | Built with `svnadmin load` of a generated dump: **5,000 revisions**. Checkout of trunk with **2,000 modified files**, 500 unversioned files in versioned dirs and 500 inside an unversioned directory tree, which the backend expands. That gives 3,000 changes. |

Results: 5 timed runs after 1 warm-up, in ms. These are from the second full run, after the SVN
selection fix described below:

| Operation | min | median | max | result |
|---|---:|---:|---:|---|
| git Status (3,000 modified + 2,000 untracked) | 424 | **455** | 487 | 5,000 changes |
| git Status, same tree, index fresh from the commit (first run) | 108 | **114** | 695 | 5,000 changes |
| git Stage all 5,000 paths | 5,579 | **5,746** | 6,621 | see below |
| git Status (5,000 staged) | 87 | 90 | 103 | |
| git Unstage all 5,000 paths | 503 | 514 | 530 | |
| git Log first page (500 of 20,000) | 114 | **118** | 152 | |
| git Log page at skip 10,000 | 169 | **176** | 178 | |
| git Log last page (skip 19,500) | 221 | 224 | 258 | |
| git CommitFiles (2,001-file commit) | 91 | **96** | 107 | 2,001 files |
| git FileDiff 1 MB file, working tree vs index | 86 | **91** | 97 | 1.16 MB + 1.16 MB |
| git FileDiff 1 MB file, inside a commit | 175 | **177** | 186 | 1.16 MB + 1.16 MB |
| svn Status (2,000 modified + 1,000 unversioned) | 1,388 | **1,567** | 1,727 | 3,000 changes |
| svn Stage (mark all 3,000) + Status | 1,468 | **1,706** | 1,770 | |
| svn Stage (mark all 3,000), call only | 0 | 1 | 1 | in memory |
| svn Status with all 3,000 marked | 1,517 | 1,679 | 1,775 | |
| svn Unstage (unmark all 3,000), call only | 1 | **1** | 1 | in memory |
| svn Log first page (500 of 5,000 revisions) | 267 | **353** | 372 | |
| svn Log page at skip 2,500, no cached boundary | 1,064 | 1,110 | 1,322 | quiet log to find the boundary |
| svn FileDiff working file vs BASE (small file) | 176 | 193 | 371 | |

How to read these:

- **git Status of 5,000 changes takes 0.1–0.5 s**, well under the 2 s budget. The 455 ms row is
  the realistic case after a stage/unstage cycle. `restore --staged` leaves index entries whose
  stat data no longer matches, so git re-hashes the 3,000 modified files on every status. A
  status right after the commit (114 ms) only compares sizes.
- **git Stage-all of 5,000 fresh changes takes about 5.7 s, and that cost is git's own.** Plain
  `git add -A -- .` in the same tree takes 5.7 s, and `git update-index --add --remove --stdin`
  takes 5.9 s. `GIT_TRACE_PERFORMANCE` shows `diff-files` at 3.0 s and hashing/adding the files
  at about 2 s, which is roughly 1 ms per file. Turning fsync off (`core.fsync=none`) or using
  `--literal-pathspecs` changes nothing measurable. Timing shows linear scaling: 1,000 paths take
  1.2 s, 2,000 take 2.2 s and 3,000 take 3.3 s. The pathspec list is not quadratic. A raw Go loop
  over the same files gives a lower bound for Windows file access here: 0.9 s to read them all,
  0.5 s to stat them all. **Recommendation:** the UI should treat Stage-all on thousands of files
  as a long operation, with a busy indicator and the list disabled until it finishes. No
  backend change is needed.
- **SVN Status is about 1.5 s for 3,000 changes, and about 95 % of that is the svn CLI.** Plain
  `svn status --xml --depth infinity` on the same WC takes 1.6–2.6 s. Watcher-triggered refreshes
  should therefore stay debounced and coalesced, which the Refresher already does.
- **svn Log at a far skip** (1.1 s) pays for one `svn log -q` of skip+1 entries to find the page
  boundary. Pages reached by scrolling reuse the cached boundary and cost the same as the first
  page.

### Fixed during this round: SVN virtual staging was O(n²)

The first run found that `Unstage`, and the selection split that runs inside every `Status`, both
scanned the whole selection for every path, with a string allocation on each comparison. Both
held `r.mu`, so a large unmark also blocked concurrent Status calls. Measured with
`TestSVNSelectionScaling`, which is in memory with no svn process:

| marked paths | Unstage before | Unstage after |
|---:|---:|---:|
| 1,000 | 42 ms | 1 ms |
| 3,000 | 277 ms | 1 ms |
| 10,000 | 3,016 ms | 4 ms |
| 20,000 | 16,524 ms | 10 ms |

On the real WC, Status with all 3,000 changes marked went from 2,180 ms median to 1,679 ms. That
is the same as with nothing marked, so the split cost of about 0.5 s is gone. The svn-backend
change walks each path's ancestors and avoids the full-map scans. It lives in
`internal/vcs/svn/status.go`, with a regression test in `internal/vcs/svn/safety_test.go`.

## Frontend (dev mock, headless Chromium)

Harness: `frontend/e2e/perf.spec.ts`, run with `npm run e2e:perf`. It writes `perf.json` to
`%TEMP%\sourcehub-e2e\`, or to `$env:E2E_RESULTS` when set. It uses the dev mock with `?bigrepo` (`src/dev-mock.ts`): the
SourceHub tab gets 5,000 unstaged files, a 10,000-commit history served in pages of 500, and
5,000-line diffs with a change every 25 lines. The mock answers in about 30 ms, so these numbers
measure the UI, not git. All of it runs on the **vite dev server**, with unbundled ES modules and
no minification. A production build in WebView2 should start faster.

Three runs were made. Runs 2 and 3 used the final tree, after the coordinator stopped vite from
reloading pages when e2e outputs are written; their numbers agree within a few ms. Run 1 came
earlier, while other agents were still editing files under vite, and it is shown where it
differs.

| Measurement | Result (runs 2 / 3) |
|---|---|
| Startup: first contentful paint | 124–128 ms |
| Startup: first file list rendered (median of 3 after a warm-up) | welcome 202 ms · repo 258 ms · bigrepo (5,000 files) 277–283 ms |
| Changes list, 5,000 files: scroll 140 px per frame for 3 s | 56.7–56.9 fps, frame p50 17.6 ms, p95 18.3 ms, max 18.8 ms, **0 long tasks**, 25 rows in the DOM |
| History: page in all 20 × 500 commits by scrolling | 3.2–3.4 s total, including the harness's 100 ms waits between scrolls. 2 long tasks while paging: about 115 ms total, max 62 ms |
| History, 10,000 rows loaded: scroll 140 px per frame for 3 s | 57.0–57.2 fps, frame p50 17.6 ms, p95 18.2 ms, max 18.9 ms, **0 long tasks**, 30 rows in the DOM. Run 1: 49.7 fps with 21/150 frames > 33 ms, seen while vite was reloading on other agents' edits, and not reproduced since |
| Diff, 5,000-line file: click → both editors show the file with a change marked | first open after page load **111–115 ms** median · next file **57–60 ms** median (range 54–67) |
| Long tasks during diff opens (3 opens) | 6 tasks, about 330 ms total, max 59–64 ms |
| JS heap | 26 MB after loading bigrepo; 31 MB after visiting all 4 tabs × both views (DOM 545 → 703 elements); 84–85 MB with 10,000 history rows loaded |

How to read these:

- Virtualization works. Both lists keep 25–30 rows in the DOM whatever the length, and both
  scroll at the display rate with no long tasks.
- Paging in more history costs one 60 ms long task about every 10 pages. Each page appends to the
  array and re-derives the rows. Holding 10,000 commits costs about 55 MB of heap.
- Diff opens stay around 110 ms for 5,000 lines, or about 60 ms when switching files. About
  55–60 ms of each open is a main-thread task (the CodeMirror merge view build). The line diff
  itself runs in the worker. Near-limit (2 MB) files were measured in round 3: see "Diff work on the
  UI thread" below.
- Hidden tabs and views stay mounted, but visiting every tab/view adds only 5 MB and 160 DOM
  elements with this mock data.

## Diff work on the UI thread (round 3)

Since round 3, the UI thread diffs only trivial inputs: at most 200 lines **and** 20,000 characters across both sides, with a 50 ms budget (`isTrivialDiff` / `boundedSyncDiff` in `line-diff.ts`). Everything else goes to the worker. The worker's result changes nothing in `computeDiff`: it still uses a 1.5 s budget and falls back to one coarse block. If CodeMirror asks `cachedOverride` to diff other text, it gets the same bounded diff. That replaces the old synchronous `fastDiff`, which had a 300 ms budget. The coarse fallback now runs in place and in linear time. Its result is disclosed in the diff header as *Simplified diff — file too large or too different for a precise comparison*. Files over 1 MB in total (old + new) are shown without syntax highlighting. On those files, CodeMirror's parser adds about 20 ms per editor when it starts and then runs in idle slices of up to 100 ms.

**Near-limit inputs, unit benchmark** (`src/lib/components/line-diff-bounds.test.ts`, Node/V8 in vitest, best of 3). Each input is about 2 MB in total. "Repetitive" means identical lines with every 97th line edited. "Wholly different" means no line is shared.

| Main-thread entry point | 2 MB repetitive | 2 MB wholly different |
|---|---|---|
| `diffAsync()` synchronous part (hand-off to the worker) | 0.01–0.02 ms | 0.01 ms |
| `cachedOverride` fallback (`boundedSyncDiff` → coarse) | 1.2–1.8 ms | 1.2–1.8 ms |
| Worker `computeDiff`, for reference (off the UI thread) | 64 ms, precise (+415 / −554 lines) | 120 ms, coarse (edit distance > 2000) |

The test asserts that the hand-off takes under 50 ms and that the fallback stays inside the 50 ms UI budget.

**Browser, longest main-thread task** (`e2e/diff-perf.spec.ts`, run with `npm run e2e:perf`; dev mock, headless Chromium, vite dev server). The spec reads a Chromium trace and takes every top-level task (`RunTask`) on the renderer main thread from the click until the diff is shown. These are the same tasks the Long Tasks API reports, but with their real durations even when they are under 50 ms. CodeMirror's idle-time parser slices are reported separately. They stop as soon as input is pending (`isInputPending`), so they do not delay clicks or keys.

| Measurement | Result (2 runs) |
|---|---|
| 5,000-line diff (`?bigrepo`), warm, split view: longest task per open (5 opens) | median **26–31 ms**, max 33 ms (asserted < 50 ms). Before round 3 the max was 59–64 ms. |
| Same opens: longest idle-time syntax parse slice (not input-blocking) | 93 ms |
| 2 MB repetitive (≈ 40,000 lines per side), first diff in the page | longest task 67–70 ms, 3 tasks > 50 ms. These are CodeMirror building and measuring two 40,000-line editors plus the merge-view spacer alignment. The diff itself runs in the worker. |
| 2 MB wholly different → coarse, notice shown | longest task 43–44 ms, none > 50 ms |

The near-limit case is bounded (asserted < 150 ms) but not under 50 ms. The rest of that cost is CodeMirror's own editor construction and first measurement, which this harness cannot split. Packaged WebView2 has not been measured (see below).

## Not measured here

These require the packaged Wails app or are outside these harnesses (see `docs/verification.md`):

- WebView2 startup of the packaged exe.
- Real-repo watcher storms.
- Memory with several *real* repositories open.
- `-race` runs. They need cgo, and this machine has no C toolchain (`CGO_ENABLED=0`).
