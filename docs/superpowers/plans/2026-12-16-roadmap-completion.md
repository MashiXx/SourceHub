# SourceHub — Roadmap completion (Git phase 1 remainder, SVN phase 2, phase 3) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Finish every feature in spec §6 that Milestone 1 + the SVN-basic work did not ship, so SourceHub covers Fork-level Git and SmartSVN-level SVN work.

**Architecture:** Same as Milestone 1: Go backend shells out to `git`/`svn` CLI, Wails-bound `App` methods in `internal/app`, Svelte 5 frontend. New VCS features are **optional interfaces** in `internal/vcs/ext.go` (same pattern as the existing `Resolver`/`Cleaner`), advertised to the UI through new `vcs.Capabilities` booleans; the UI hides what a backend does not implement. Mutations go through the per-repo write queue; long network operations (clone, svn update/switch/merge) use the existing `startOp` progress/cancel mechanism (`internal/app/ops.go`).

**Tech Stack:** Go 1.27, Wails v2, Svelte 5 + TS, Tailwind v4, CodeMirror 6, Lucide, Vitest, Playwright (dev-mock e2e).

**Spec:** `docs/superpowers/specs/2026-12-15-source-control-client-design.md` (§6 phases 1–3, §7 UI). Earlier plan: `docs/superpowers/plans/2026-12-15-milestone-1-git-daily.md` (its Global Constraints still apply).

**Decision log:** every task appends its decisions (Vietnamese, with reasons) to `docs/nhat-ky-thay-doi.md` under its task heading.

## Global Constraints

- Everything in Milestone-1 plan "Global Constraints" (CLI only, no cgo, queue for writes, confirm destructive actions, Lucide only, no Fork/SmartSVN assets, settings in `%APPDATA%\SourceHub`).
- Exported `App` method signatures already in `internal/app/app.go` must not change; only add new ones. After adding bindings, regenerate with `wails generate module` (updates `frontend/wailsjs/go/...`) and add wrappers in `frontend/src/lib/api.ts`.
- Errors crossing to the UI are `apperr` JSON with a code; every new code gets vi + en text in `frontend/src/lib/i18n/error-messages.ts`.
- All UI copy goes through i18n (`messages.ts`, `menu-messages.ts`) in **both vi and en**; the dictionary parity test must stay green.
- New user actions are registered in `frontend/src/lib/commands.ts` (so menus, shortcuts and the command palette pick them up) and gated by capabilities + `idle()`/`noMutation()`.
- Destructive actions (reset --hard, branch delete with unmerged commits, stash drop, discard lines, force push, svn revert, worktree remove --force, svn unlock --force) require a confirm dialog naming the target.
- `dev-mock.ts` / `dev-mock-data.ts` must answer every new binding so browser e2e and visual tests keep working.
- Gates before each commit: `go build ./... && go vet ./... && go test ./...`, `cd frontend && npm run check && npm test`, `npx playwright test -c e2e/playwright.config.ts --grep-invert perf` (update visual baselines only when the change is intended, and say so in the decision log).
- Commit on branch `feat/complete-roadmap`, one commit per task, message ending with `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.

## Review Focus

1. **Stale state between view and mutation** (file changed externally after the user picked lines/hunks or a conflict resolution) — mutation must detect the mismatch and refuse with a "changed, review again" error rather than overwrite (Task 3, Task 6 tests).
2. **Repo in the middle of an operation** (merge/rebase/cherry-pick/revert stopped on conflicts) — the UI must show it and offer Continue/Abort; other mutating commands must not silently proceed (Task 5 test `TestStatusReportsOperation`).
3. **CRLF / autocrlf repos and non-UTF-8 files** — line staging must not turn LF into CRLF in the index (Task 3 test `TestSetIndexContentRespectsAutocrlf`).
4. **Detached HEAD / no commits / unborn branch** for branch, stash, graph, rebase features — no crash, clear disabled state (Tasks 1, 2, 4, 13 tests).
5. **Names with spaces, unicode, leading dash** for branches, tags, stash messages, file paths, svn URLs — always pass `--` / `--end-of-options` and validate ref names with `git check-ref-format` (Task 1 test `TestCreateBranchRejectsBadName`).

---

### Task 1: Branch & tag management (Git)

**Files:** Create `internal/vcs/ext.go`, `internal/vcs/git/refs.go` (+`refs_test.go`), `frontend/src/lib/components/ContextMenu.svelte` (if none exists), `frontend/src/lib/components/BranchDialog.svelte`. Modify `internal/vcs/vcs.go` (Capabilities), `internal/app/app.go` (new file `internal/app/refs.go` preferred), `Sidebar.svelte`, `commands.ts`, i18n, dev-mock.

**Interfaces (Produces):**
- `vcs.Capabilities` gains `Tags, Stashes, Merge, Rebase(existing), CherryPick, Reset, Blame, FileHistory, LineStaging, Conflicts3, FileOps, Clone, Locks, Changelists, Properties, RepoBrowser, Switch, Submodules, Worktrees, LFS, Remotes, InteractiveRebase bool` (add each in the task that implements it; JSON camelCase).
- `vcs.RefManager` interface: `CreateBranch(ctx, name, startPoint string, checkout bool) error`, `CheckoutBranch(ctx, name string) error` (remote branch name → create tracking local), `RenameBranch(ctx, old, new string) error`, `DeleteBranch(ctx, name string, force bool) error` (returns apperr `branch_not_merged` when `-d` refuses), `SetUpstream(ctx, branch, upstream string) error`, `CreateTag(ctx, name, target, message string) error` (annotated if message != ""), `DeleteTag(ctx, name string) error`, `PushTag(ctx, remote, name string, del bool) error`.
- App: `CreateBranch(id, name, start string, checkout bool) error`, `CheckoutBranch(id, name string) error`, `RenameBranch(id, old, new string) error`, `DeleteBranch(id, name string, force bool) error`, `SetUpstream(id, branch, upstream string) error`, `CreateTag(id, name, target, message string) error`, `DeleteTag(id, name string) error`, `PushTag(id, remote, name string, del bool) error`. Each emits `repo:changed{refs:true}`.
- Frontend: generic `ContextMenu` component (keyboard accessible, uses `a11y/menu.ts` helpers) reused by later tasks.

- [ ] Tests (git integration, temp repo): `TestCreateAndCheckoutBranch`, `TestCheckoutRemoteBranchCreatesTracking`, `TestRenameBranch`, `TestDeleteUnmergedBranchNeedsForce` (expects code `branch_not_merged`), `TestCreateBranchRejectsBadName` (`"bad..name"`, `"-x"` → `invalid_ref_name`), `TestCreateAnnotatedTagAndDelete`, `TestCheckoutWithDirtyTreeConflictReportsError` (code `checkout_would_overwrite`). Run, see fail; implement; pass.
- [ ] UI: sidebar right-click menus on branches (checkout, new branch from here, rename, delete, set upstream, merge/rebase entries added later in Task 5), tags (delete, push, delete remote), toolbar "Branch" button opening `BranchDialog` (name + start point + "checkout after create"). Double-click branch = checkout. Vitest for name validation helper; e2e: create branch via dialog appears in sidebar (dev-mock).
- [ ] Gates, decision log, commit `feat(git): branch and tag management`.

### Task 2: Commit graph + commit search

**Files:** Create `frontend/src/lib/views/graph-layout.ts` (+test), `frontend/src/lib/components/GraphCell.svelte`. Modify `History.svelte`, `history-store.svelte.ts`, `internal/vcs/git/log.go`, `vcs.go`.

**Interfaces:**
- `vcs.LogQuery` gains `Search string` and `SearchKind string` (`"message"|"author"|"hash"|"all"`), `All bool` (all refs, default true for Git graph). Git: `--grep`/`--author` with `-i --regexp-ignore-case --fixed-strings`; hash → `git rev-parse --verify <prefix>^{commit}` then log from it limited 1. SVN: client-side filter over loaded pages using `svn log --search` (svn ≥1.8).
- `graph-layout.ts`: `layoutGraph(commits: {hash: string; parents: string[]}[], prev?: GraphState): {rows: GraphRow[]; state: GraphState}` — incremental across pages. `GraphRow = {lane: number; color: number; lines: {from: number; to: number; color: number; kind: 'pass'|'merge'|'fork'}[]}`.
- Decision: lane layout computed in the frontend (data is already in `Commit.parents`, layout is incremental per page and needs no backend state); spec §10 left this to the builder.

- [ ] Vitest: linear history → all lane 0; simple merge → 2 lanes join; octopus merge (3 parents); branch tips appear in new lanes; incremental layout over two pages equals one-shot layout; 10 000-commit layout < 50 ms.
- [ ] Go: `TestLogSearchByMessage`, `TestLogSearchByAuthor`, `TestLogSearchByHashPrefix`, `TestLogAllRefsIncludesOtherBranches`.
- [ ] UI: SVG graph column (row-height aligned, virtual-list friendly, colors from 8 theme tokens `--graph-0..7` in both themes, contrast ≥ 3:1 vs surface), search box in history header (Ctrl+F) with kind dropdown. Perf e2e: history with graph scrolls ≥ 50 fps on 10k mock commits.
- [ ] Gates, decision log, commit `feat(history): commit graph and search`.

### Task 3: Hunk and line staging / discard lines (Git)

**Files:** Create `internal/vcs/git/index.go` (+test), `frontend/src/lib/components/line-select.ts` (+test). Modify `DiffView.svelte`, `LocalChanges.svelte`.

**Interfaces:**
- `vcs.LineStager`: `SetIndexContent(ctx, path, expectedIndex, content string) error` and `SetWorkingContent(ctx, path, expectedWorking, content string) error`.
- Decision: the frontend already holds both full sides of the diff, so it builds the **new full file content** (old side + selected changes applied, or new side with selected changes reverted) and the backend writes it — index via `git hash-object -w --path=<path> --stdin` (applies clean filters/autocrlf) + `git update-index --cacheinfo <mode>,<sha>,<path>`; working file via temp file + rename. Before writing, backend compares current index (`git show :path`) / working file with `expected*` and returns `content_changed` if different. Avoids fragile patch-context math; refuses on stale views (Review Focus 1).
- `line-select.ts`: `applySelection(oldText, newText, selected: Set<number> /* indices into diff change lines */, direction: 'stage'|'unstage'|'discard'): string`; `hunks(oldText,newText)` reuses `line-diff.ts`.
- App: `StageLines(id, path, expectedIndex, content string) error`, `DiscardLines(id, path, expectedWorking, content string) error`.

- [ ] Go tests: `TestSetIndexContentStagesPartial`, `TestSetIndexContentRejectsStale` (`content_changed`), `TestSetIndexContentRespectsAutocrlf` (core.autocrlf=true, CRLF working file → index blob has LF), `TestSetIndexContentNewFile` (untracked file partially staged → intent-to-add), `TestSetWorkingContentRejectsStale`, `TestSetIndexContentKeepsExecutableMode`.
- [ ] Vitest: stage one hunk of two; stage single added line; stage single deleted line; unstage reverses; discard reverts; no trailing-newline cases; CRLF text preserved.
- [ ] UI: in the diff (both modes) hover shows "Stage hunk/Unstage hunk/Discard hunk" on each hunk header; click/shift-click/drag on gutter selects lines → "Stage lines"/"Discard lines" (discard asks to confirm). Keyboard: `S` stage selection, `U` unstage, `Delete` discard (with confirm).
- [ ] Gates, decision log, commit `feat(git): hunk and line staging`.

### Task 4: Stash (Git)

**Interfaces:** `vcs.Stasher`: `StashList(ctx) ([]vcs.Stash, error)`, `StashSave(ctx, message string, includeUntracked, keepIndex bool) error`, `StashApply(ctx, ref string, pop bool) error` (conflicts → code `stash_conflict`, stash kept), `StashDrop(ctx, ref string) error`, `StashFiles(ctx, ref string) ([]vcs.FileChange, error)`; `vcs.Stash{Ref, Index int, Message, Branch string, Time int64}`. Diff of a stash file = `DiffRequest{Commit: "stash@{n}"}` (first parent vs stash; untracked part from `^3`). App wrappers with same names prefixed by id. Sidebar "Stashes" section; selecting a stash shows files + diff in the History pane layout.

- [ ] Go: `TestStashSaveListApplyDrop`, `TestStashIncludeUntracked`, `TestStashPopConflictKeepsStash`, `TestStashOnNoCommitsReportsError` (`stash_no_commits`), `TestStashFilesIncludesUntracked`.
- [ ] UI + e2e (mock): stash with message, appears in sidebar, pop removes it, drop asks to confirm.
- [ ] Gates, decision log, commit `feat(git): stash`.

### Task 5: Merge, rebase, cherry-pick, revert, reset + operation state

**Interfaces:**
- `vcs.Status` gains `Operation string` (`""|"merge"|"rebase"|"cherry-pick"|"revert"`) and `OperationStep string` (e.g. `"3/7"` for rebase). Git detects `MERGE_HEAD`, `rebase-merge/`, `rebase-apply/`, `CHERRY_PICK_HEAD`, `REVERT_HEAD` via `git rev-parse --git-path`.
- `vcs.HistoryEditor`: `Merge(ctx, ref string, o vcs.MergeOptions{NoFF, Squash bool}) error`, `Rebase(ctx, onto string) error`, `CherryPick(ctx, hashes []string) error`, `Revert(ctx, hashes []string) error`, `Reset(ctx, target, mode string /* soft|mixed|hard */) error`, `ContinueOp(ctx) error`, `AbortOp(ctx) error`, `SkipOp(ctx) error`. Stopping on conflicts is **not** an error: return `nil` and let Status report `Operation` + conflicted files; other failures → apperr codes (`merge_would_overwrite`, `nothing_to_continue`, …). Continue uses `GIT_EDITOR=true` (keep default message).
- App wrappers (same names, `id` first). Frontend: banner component `OperationBanner.svelte` above Local Changes: "Đang merge… / Rebase 3/7" with Continue/Skip/Abort; context menu entries on branches (Merge into current, Rebase current onto) and on commits (Cherry-pick, Revert, Reset current branch to here → dialog with soft/mixed/hard, hard confirm, Create branch/tag here, Copy hash).

- [ ] Go: `TestMergeFastForward`, `TestMergeConflictSetsOperation` + `TestStatusReportsOperation`, `TestAbortMerge`, `TestRebaseConflictContinue`, `TestCherryPickAndRevert`, `TestResetModes`, `TestContinueWithoutOperation` (`nothing_to_continue`), `TestRebaseOnDetachedHead`.
- [ ] UI: while `Operation != ""`, commit box shows the operation commit/continue flow; pull/merge commands disabled. Vitest for banner state logic; e2e mock merge-conflict scenario.
- [ ] Gates, decision log, commit `feat(git): merge, rebase, cherry-pick, revert, reset`.

### Task 6: Three-way conflict editor (Git + SVN)

**Files:** Create `internal/vcs/git/conflict.go`, `internal/vcs/svn/conflict.go` (+tests), `frontend/src/lib/views/MergeEditor.svelte`, `frontend/src/lib/views/merge3.ts` (+test).

**Interfaces:**
- `vcs.ConflictResolver`: `ConflictSides(ctx, path string) (vcs.ConflictSides, error)`; `ResolveContent(ctx, path, expectedWorking, content string) error` (write file, then `git add -- path` / `svn resolve --accept working`). `vcs.ConflictSides{Path, Base, Ours, Theirs, Working string; Binary bool; OursLabel, TheirsLabel string}`. Git: `git show :1:/:2:/:3:path`; SVN: the `.mine`, `.rOLD`, `.rNEW` files from `svn info --xml` conflict entries (text conflicts only; tree conflicts → code `tree_conflict` with "resolve in terminal" guidance + Accept mine/theirs buttons using `svn resolve --accept mine-full|theirs-full`).
- `merge3.ts`: `merge3(base, ours, theirs): Chunk[]` with `Chunk = {kind:'same'|'ours'|'theirs'|'both-same'|'conflict', base, ours, theirs}`, `render(chunks, choices): string`.
- UI: Merge editor (ours | result | theirs; result editable CodeMirror), per-conflict buttons "Take ours / Take theirs / Both (ours first) / Both (theirs first)", next/prev conflict (F7/Shift+F7), Save & mark resolved, also "Use ours file / Use theirs file" for whole file and binary.

- [ ] Vitest merge3: non-overlapping edits auto-merge; same edit both sides; true conflict; insertion at EOF; empty base (add/add).
- [ ] Go: `TestGitConflictSides`, `TestGitResolveContentStages`, `TestResolveContentRejectsStale`, `TestSVNConflictSides` (update conflict in fixture), `TestSVNResolveContent`.
- [ ] Gates, decision log, commit `feat: three-way merge conflict editor`.

### Task 7: File history and blame (Git + SVN)

**Interfaces:** `vcs.Blamer`: `Blame(ctx, path, rev string) ([]vcs.BlameLine, error)` with `vcs.BlameLine{Line int; Hash, Author string; Time int64; Summary string}` (git `blame --porcelain`, svn `blame --xml`). `vcs.FileHistorian`: `FileLog(ctx, path string, q vcs.LogQuery) ([]vcs.Commit, error)` (git `log --follow`, svn `log --xml <path>`); each commit carries the path at that revision in a new `Commit.Path` field for renames. UI: "File history" view (commit list left, diff of that file at the commit right) and "Blame" view (gutter with author/date/short hash, grouped consecutive lines, click → jump to commit in History). Entry points: context menu on any file row, commands `file.history`, `file.blame`.

- [ ] Go: `TestGitBlame`, `TestGitFileLogFollowsRename`, `TestSVNBlame`, `TestSVNFileLog`, `TestBlameUncommittedLines` (git zero hash → "Not committed yet").
- [ ] UI + vitest for blame grouping; e2e mock opens blame.
- [ ] Gates, decision log, commit `feat: file history and blame`.

### Task 8: Clone and init (Git), welcome actions

**Interfaces:** App: `StartClone(url, dir string) string` (op id; progress via existing `op:progress`/`op:done` events with `repoId:""`; on success the done payload carries the opened `RepoInfo` — add `Repo *RepoInfo` to `OpDone`), `CancelClone()` (or reuse `CancelOp`), `InitRepo(dir string) (RepoInfo, error)`. Clone dialog (URL, parent folder, name auto from URL, recursive submodules checkbox). Welcome screen: Open / Clone / Init / Checkout SVN.

- [ ] Go: `TestCloneLocalRepo` (file:// source), `TestCloneIntoNonEmptyDirRejected` (`dir_not_empty`), `TestCloneCancelRemovesPartialDir`, `TestInitRepo`.
- [ ] Gates, decision log, commit `feat(git): clone and init`.

### Task 8B: GitHub account connection + clone from my GitHub repositories (user request 2026-12-16)

**Why:** the user asked for cloning from GitHub with the account's project list. Spec §2 excludes code-review platform integration (PRs); listing repos to clone is not that.

**Interfaces:**
- New package `internal/github`: `Client{token string; http *http.Client; base string /* https://api.github.com, overridable in tests */}`; `User(ctx) (Account{Login, Name, AvatarURL string}, error)`; `Repos(ctx) ([]Repo, error)` — `GET /user/repos?per_page=100&sort=updated&affiliation=owner,collaborator,organization_member`, following `Link: rel="next"` pagination, `Repo{FullName, Name, Owner, Description, Private, Fork, Archived bool-ish, Language string, Stars int, UpdatedAt int64, CloneURL, SSHURL, DefaultBranch string}`. Errors: 401 → `github_auth`, 403 with `X-RateLimit-Remaining: 0` → `github_rate_limited`, network → `github_offline`.
- Credentials (decision): **no token stored by the app**. Obtain it with `git credential fill` (input `protocol=https\nhost=github.com\n\n`), which uses Git Credential Manager — it returns a cached token silently or shows GitHub's own browser sign-in. Run it with the normal git runner but WITHOUT `GIT_TERMINAL_PROMPT=0` blocking GCM's GUI (GCM GUI is allowed; terminal prompts are not: keep `GCM_INTERACTIVE` default, set `GIT_TERMINAL_PROMPT=0`). After a successful `/user` call, `git credential approve`. Fallback when no helper returns a token: a PAT dialog; the PAT is handed to `git credential approve` (stored by the helper, e.g. Windows Credential Manager) — never written to settings. Token kept in memory only for the session. Settings stores only `github.login` (to show "connected as …" and auto-reconnect silently at startup with GCM; if silent fill fails, show "Reconnect").
- App bindings (new file `internal/app/github.go`): `GitHubConnect() (github.Account, error)` (interactive allowed), `GitHubStatus() (github.Account, bool)`, `GitHubDisconnect()` (forget in-app + clear setting; does NOT `credential reject`, so git push keeps working — say so in the UI), `GitHubRepos(refresh bool) ([]github.Repo, error)` (cached for the session, refresh re-fetches), `GitHubPATConnect(token string) (github.Account, error)`.
- UI: Clone dialog (Task 8) gets a tab "GitHub": not connected → "Connect GitHub" button (+ "Use a personal access token" link); connected → avatar/login, search box (filters name/owner/description, case-insensitive), virtual list rows (full name, private lock badge, fork/archived chips, language, ★, updated relative time), HTTPS/SSH toggle (default HTTPS), selecting a row fills URL + folder name; Clone runs Task 8 `StartClone`. Welcome screen: "Clone from GitHub…" entry. Settings/account menu item "GitHub account…" (connect/disconnect).
- [ ] Go tests with `httptest.Server`: `TestReposPaginates` (Link header, 3 pages), `TestUserUnauthorizedMapsGithubAuth`, `TestRateLimitedMapsCode`, `TestCredentialFillParsesToken` (fake runner returning `username=..\npassword=..`), `TestDisconnectDoesNotReject` (no `credential reject` call recorded), `TestPATNeverWrittenToSettings`.
- [ ] Vitest: repo filter; e2e (dev-mock): connect → list → search → select fills URL → clone op starts; disconnected state; 401 shows reconnect.
- [ ] Gates, decision log (record the GCM decision and its reason, and the spec §2 reading), commit `feat(github): connect account and clone from repository list`.

### Task 9: Command palette, image diff, pre-commit review

- Command palette (Ctrl+Shift+P): fuzzy search over `commands.ts` registry (enabled ones), recent first; plus "Go to branch…" (`Ctrl+P`-style list of branches → checkout). `frontend/src/lib/components/CommandPalette.svelte`, `fuzzy.ts` (+test).
- Image diff: `vcs.FileDiff` gains `OldImage, NewImage string` (base64 data URL) when the file extension is png/jpg/jpeg/gif/bmp/webp/svg/ico and size ≤ 10 MB; DiffView shows side-by-side images with dimensions + "swipe/onion" toggle. Go tests `TestImageDiffReturnsDataURLs` for git and svn.
- Pre-commit review: "Review" button in commit box opens a dialog listing exactly the files to be committed with their combined diff (uses existing staged list/SVN selection) and the message; Commit from there.
- [ ] Vitest fuzzy ranking; e2e palette opens and runs "Fetch".
- [ ] Gates, decision log, commit `feat: command palette, image diff, commit review`.

### Task 10: SVN phase 2 remainder — update to revision, file operations

**Interfaces:**
- `vcs.Updater` (SVN): `Update(ctx, rev string /* "" = HEAD */, progress func(string)) error` via `startOp` App `StartUpdate(id, rev string) string`. Conflicts after update → status shows conflicted, conflict editor from Task 6.
- `vcs.FileOps` (Git + SVN): `Add(ctx, paths)`, `Remove(ctx, paths []string, keepLocal bool)`, `Move(ctx, from, to string)`; git `add/rm/mv`, svn `add --parents/delete [--keep-local]/move --parents`. App: `AddFiles`, `RemoveFiles`, `MoveFile`.
- svn+ssh: verify it works through system SSH (`SVN_SSH` env passthrough); document.
- [ ] Go: `TestSVNUpdateToRevision`, `TestSVNUpdateConflictShowsInStatus`, `TestSVNAddDeleteMove`, `TestGitMoveRename`, `TestRemoveKeepLocal`.
- [ ] UI: "Update to revision…" dialog (HEAD or number, also from history context menu "Update to this revision"), file row context menu: Add, Delete, Rename/Move (inline rename dialog), Ignore (Git: append to .gitignore; SVN: svn:ignore — Task 11 property API).
- [ ] Gates, decision log, commit `feat(svn): update to revision and file operations`.

### Task 11: SVN phase 3 — branch/tag, switch, merge, lock, changelist, properties

**Interfaces (SVN):**
- `SVNBranchTag(ctx, srcURL, dstURL, message string) error` (`svn copy`), `Switch(ctx, url, rev string, progress)` (op), `MergeRange(ctx, srcURL, revs string /* "100:120" or "-c 105,107" */, dryRun bool, progress)` and `MergeAuto(ctx, srcURL string, dryRun bool, progress)` (svn ≥1.8 automatic merge also covers the old "reintegrate"); `Lock(ctx, paths, message string, steal bool)`, `Unlock(ctx, paths []string, force bool)`; `ChangelistAdd(ctx, name string, paths)`, `ChangelistRemove(ctx, paths)`; `vcs.FileChange` gains `Changelist string` and `LockOwner string`; `Properties(ctx, path) (map[string]string, error)`, `SetProperty(ctx, path, name, value string) error`, `DeleteProperty(ctx, path, name string) error`. Commit by changelist: selecting a changelist group selects its files.
- Standard layout helper: derive `^/trunk`, `^/branches/*`, `^/tags/*` from repo root URL; Branches sidebar for SVN lists them via `svn list`.
- UI: Branch/Tag dialog (source = working copy URL @rev, target name under branches/ or tags/), Switch dialog, Merge dialog (range or automatic, dry-run preview list), lock icon + owner in file list, changelist grouping in Local Changes, Properties dialog with presets for `svn:ignore`, `svn:externals`, `svn:eol-style`, `svn:mime-type`, `svn:needs-lock`.
- [ ] Go fixture tests for each: `TestSVNCopyBranch`, `TestSVNSwitch`, `TestSVNMergeRangeAndAuto`, `TestSVNMergeDryRunNoChanges`, `TestSVNLockUnlock`, `TestSVNChangelistStatus`, `TestSVNPropertiesRoundTrip`, `TestSVNIgnoreHidesUnversioned`.
- [ ] Gates, decision log, commit `feat(svn): branches, switch, merge, locks, changelists, properties`.

### Task 12: SVN repo browser and revision graph

**Interfaces:** `vcs.RepoBrowser`: `List(ctx, url, rev string) ([]vcs.RemoteEntry, error)` (`svn list --xml`; `RemoteEntry{Name, Kind /*file|dir*/, Size int64, Rev, Author string, Time int64, Lock string}`), `Cat(ctx, url, rev string) (vcs.FileDiff-like content)`, `Export`? (no — YAGNI). Revision graph: `RevisionGraph(ctx, limit int) ([]vcs.GraphNode, error)` built from `svn log -v --xml` on repo root: a node per branch/tag creation (copyfrom), merges (from `svn:mergeinfo` changes on the commit's paths, best effort), and the last revision per branch. UI: "Repository browser" view (tree + file preview with syntax highlight + context: copy URL, show log, branch/tag from here, checkout here), "Revision graph" view (SVG lanes per branch over revisions, click → log).
- [ ] Go: `TestSVNList`, `TestSVNCat`, `TestSVNRevisionGraphBranchesAndTags`.
- [ ] Gates, decision log, commit `feat(svn): repository browser and revision graph`.

### Task 13: Git interactive rebase

**Interfaces:** `vcs.InteractiveRebaser`: `RebaseTodo(ctx, base string) ([]vcs.RebaseItem, error)` (commits base..HEAD oldest first), `RunInteractiveRebase(ctx, base string, items []vcs.RebaseItem) error`; `RebaseItem{Hash, Subject string; Action string /* pick|reword|squash|fixup|drop|edit */; Message string /* for reword */}`. Implementation: write todo to a temp file; run `git -c sequence.editor="cp '<todo>'" rebase -i <base>` (Git for Windows runs editors through sh, so `cp` exists), with `GIT_EDITOR=true`; reword implemented as `pick` + `exec git commit --amend --allow-empty -F '<msgfile>'`. Conflicts → Task 5 operation flow. Refuse if HEAD is detached or range contains merge commits (`rebase_has_merges`).
- UI: "Interactive rebase from here…" on a commit: drag-and-drop list (keyboard reorder Alt+↑/↓), action dropdown per row, inline message editor for reword/squash, Start.
- [ ] Go: `TestInteractiveRebaseReorder`, `TestInteractiveRebaseSquashFixup`, `TestInteractiveRebaseReword`, `TestInteractiveRebaseDrop`, `TestInteractiveRebaseConflictStops`, `TestInteractiveRebaseRejectsMerges`.
- [ ] Gates, decision log, commit `feat(git): interactive rebase`.

### Task 14: Git submodules, worktrees, LFS, remotes

**Interfaces:**
- Submodules: `Submodules(ctx) ([]vcs.Submodule, error)` (`git submodule status --recursive`: path, hash, state `ok|uninitialized|modified|conflict`), `SubmoduleUpdate(ctx, paths []string, init bool, progress)` (op). Sidebar section; "Open" opens the submodule as a new tab.
- Worktrees: `Worktrees(ctx) ([]vcs.Worktree, error)` (`git worktree list --porcelain`), `WorktreeAdd(ctx, path, branch string, newBranch bool) error`, `WorktreeRemove(ctx, path string, force bool) error`. Sidebar section; "Open" opens tab.
- LFS: `LFSInfo(ctx) (vcs.LFSInfo{Installed bool; Tracked []string; Files int}, error)`, `LFSTrack(ctx, pattern string, untrack bool) error`, `LFSPull(ctx, progress)` (op). Hidden when `git lfs version` fails.
- Remotes: `Remotes(ctx) ([]vcs.Remote{Name, FetchURL, PushURL string}, error)`, `RemoteAdd/RemoteRemove/RemoteRename/RemoteSetURL`. Remotes section context menu + Remote dialog.
- [ ] Go: `TestSubmoduleStatusAndUpdate`, `TestWorktreeAddListRemove`, `TestLFSInfoWhenMissing` (skip-aware), `TestRemoteCRUD`.
- [ ] Gates, decision log, commit `feat(git): submodules, worktrees, LFS, remotes`.

### Task 16: macOS build readiness (user request 2026-12-16)

**Why:** the user wants a macOS build too. Wails supports macOS (WKWebView) but cannot cross-compile from Windows; nobody can run the Mac app in this environment, so the deliverable is "compiles for darwin + CI produces an unsigned .app/.dmg + platform-correct behaviour", verified on a real Mac by the user.

- Compile gate: `GOOS=darwin GOARCH=arm64 go vet ./...` and `GOOS=darwin go test -run XXX ./...` (compile-only) must pass on Windows; fix every Windows-only assumption (`proc_*`, `launch_*`, junction/`fsx` code, path case-folding in `repoID`, `svn.exe` lookup → `/opt/homebrew/bin/svn`, `/usr/local/bin/svn`, PATH).
- Window chrome: on macOS use Wails `mac.Options{TitleBar: mac.TitleBarHiddenInset()}`; the custom TitleBar hides its min/max/close buttons and reserves ~78px on the left for the traffic lights; the in-window MenuBar is replaced by a native application menu built from the same `commands.ts` registry (or kept in-window if native menu wiring is impractical — decide, record).
- Shortcuts: `commands.ts` shortcut strings use `Mod` semantics — `Ctrl` maps to `⌘` on macOS (display "⌘S", match `metaKey`); keep `Ctrl+Tab` style exceptions explicit. Vitest for the mapping.
- "Open in Explorer/Terminal" → Finder (`open <dir>`) / Terminal (`open -a Terminal <dir>`); menu labels switch per platform (vi + en).
- Icon: generate `build/darwin/iconfile.icns` from `build/icon/sourcehub.svg` renders (iconutil not available on Windows → generate in CI step, or Pillow ICNS writer).
- CI: `.github/workflows/macos.yml` on `macos-14`: setup Go 1.27 + Node 22, `wails build -platform darwin/universal -clean -trimpath`, create `.dmg` with `hdiutil`, upload artifact. Unsigned; document right-click → Open and how to add signing/notarization secrets later.
- GitHub connect on macOS: `git credential fill` uses osxkeychain (no browser sign-in) → the PAT fallback path must be first-class there.
- [ ] Gates (Windows unchanged) + darwin compile gate, decision log, commit `feat(macos): build readiness and CI`.

### Task 15: Final verification and write-up

- [ ] Full gates; release build `wails build -clean -trimpath -ldflags "-s -w"` (record exe size vs ≤ 20 MB target); refresh visual baselines; update `README.md` feature list.
- [ ] Codex review rounds 4–5 per `codex-review-loop-limit` memory, fixing findings between rounds.
- [ ] Finish `docs/nhat-ky-thay-doi.md`: summary table of tasks, every decision with reason, what is unverified (e.g. packaged WebView2 run, real screen readers, svn+ssh against a real server).
