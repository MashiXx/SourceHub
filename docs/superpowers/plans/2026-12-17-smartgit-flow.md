# SmartGit / SmartSVN Daily-Flow Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make SourceHub's everyday loop (see changes → diff → tick → commit → sync, branches, conflicts) work like SmartGit / SmartSVN: a stable layout, no dead-end errors, sync and conflict actions where the user already is.

**Architecture:** Frontend-first (Svelte 5 stores in `frontend/src/lib`, dock in `frontend/src/lib/dock`), backend changes only where a new error code or query is needed (`internal/vcs/git`, `internal/app`). Every behaviour is driven through the dev mock (`frontend/src/dev-mock.ts`) and pinned by Playwright e2e (`frontend/e2e`) plus vitest for pure logic.

**Tech Stack:** Go 1.26+, Wails v2, Svelte 5, Tailwind v4, dockview-core, Playwright, vitest.

**Spec:** `docs/superpowers/specs/2026-12-17-smartgit-flow-design.md`

## Global Constraints

- Tick = stage stays (docs/superpowers/specs/2026-12-17-changes-checkbox-list-design.md).
- Auto-stash always asks first, names the operation in the stash message, and keeps the stash with a notice when restoring conflicts — the pattern of `autoStashCheckout` in `frontend/src/lib/ref-actions.svelte.ts`.
- Every user-facing string goes in both languages in `frontend/src/lib/i18n/messages.ts` (vi block first, en block second); the i18n parity test must stay green.
- Long operations run under the repo's single mutation reservation (`runMutation` / `startOp` in `frontend/src/lib/state.svelte.ts`).
- Verification after each task: `cd frontend && npm run check && npm test` and the task's e2e spec; Go tasks also `go vet ./... && go test ./internal/...`.
- Known pre-existing e2e failures to ignore: flows "history pages in more commits while scrolling", layouts "rename/delete saved layout" and "a maximized group…", projects "missing project row offers Locate/Remove", console "a clone's output stays…" (flaky).

## Review Focus

- A repo with a stopped merge/rebase: every new action (sync, auto-stash pull, conflict quick actions) must respect `refuseDuringOperation` and never start a second operation.
- SVN tabs: Git-only features (sync, stash, Working Tree node colours, unpushed marks) must not appear; check with the `legacy-svn` mock tab in each task's e2e.
- A failure half-way (pull fails after the auto-stash; push fails after the pull in Sync): the user is told which step failed and nothing is lost (stash kept / pulled commits kept).
- Detached HEAD and a branch without upstream: Sync, unpushed marks and the Working Tree node must degrade quietly (no errors, no marks).
- A maximized dock group or a hidden panel when a view is picked: Task 1's rule must not re-show panels the user hid on purpose unless the view is picked explicitly.

---

### Task 1: Stable dock — views never push each other's panels away

**Files:**
- Modify: `frontend/src/lib/dock/layouts.ts` (`classic()`: give History its own group under Diff instead of sharing `g-diff`)
- Modify: `frontend/src/lib/dock/DockHost.svelte` (`applyView`: show a view's panels with `dock.showQuietly`, only bring forward panels that are not visible; never hide)
- Modify: `frontend/src/lib/dock/layouts.ts` `LAYOUT_VERSION` +1 so saved Classic layouts are migrated
- Test: `frontend/e2e/dock.spec.ts`, `frontend/e2e/layouts.spec.ts`

**Interfaces:**
- Consumes: `dock.showQuietly(id, opts)` (exists, `frontend/src/lib/dock/dock.svelte.ts`).
- Produces: Classic preset groups `g-sidebar | g-changes | (g-diff over g-history)`.

- [ ] **Step 1: Write the failing test** in `dock.spec.ts`: `test('Classic: picking History keeps the Diff on screen')` — open, select `app.go` in the Changes list, `sidebarNav(page,'History').click()`, expect `.cm-editor` visible AND `getByRole('listbox',{name:'Commit history'})` visible.
- [ ] **Step 2: Run** `npx playwright test -c e2e/playwright.config.ts dock.spec.ts -g "keeps the Diff"` → FAIL (Diff hidden behind History).
- [ ] **Step 3: Implement** the preset change and `applyView` rule; bump `LAYOUT_VERSION`.
- [ ] **Step 4: Run** dock + layouts specs → PASS (except the known pre-existing failures); update `layouts.spec.ts` expectations that name the old Classic group contents.
- [ ] **Step 5: Regenerate visual baselines** `npm run e2e:update` and inspect `e2e/baselines/layout-classic-*.png`.
- [ ] **Step 6: Commit** `feat(dock): Classic keeps Diff and History side by side; views never displace panels`.

### Task 2: Auto-stash for a pull blocked by local changes

**Files:**
- Modify: `internal/vcs/git/remote.go` (`Pull`: map "would be overwritten" / "Please commit your changes or stash them" to apperr code `pull_would_overwrite`, like `refs.go:50`)
- Test: `internal/vcs/git/remote_test.go` (real git: dirty file that the incoming commit touches → `apperr` code `pull_would_overwrite`)
- Create: `frontend/src/lib/auto-stash.ts` — extract from `ref-actions.svelte.ts`: `withAutoStash(repo: RepoInfo, opLabel: string, run: () => Promise<void>): Promise<boolean>`
- Modify: `frontend/src/lib/ref-actions.svelte.ts` (checkout uses `withAutoStash`), `frontend/src/lib/state.svelte.ts` (`startOp('pull')`: on `pull_would_overwrite` ask via `confirm` then `withAutoStash`)
- Modify: `frontend/src/dev-mock.ts` (`?dirtypull`: Pull rejects `pull_would_overwrite` until `mock.dirtyStashed`)
- Test: `frontend/e2e/refs.spec.ts` (checkout tests stay green), new `frontend/e2e/sync.spec.ts`

**Interfaces:**
- Produces: `withAutoStash(repo, opLabel, run)` — stash (untracked included, message `SourceHub: auto-stash before <opLabel>`), `run()`, pop; on `run` failure pops back and rethrows; pop conflict → returns true and toasts `refs.autoStash.kept`.

- [ ] **Step 1: Write the failing Go test** `TestPullDirtyTreeCode` → expects `apperr.Code(err) == "pull_would_overwrite"`. Run `go test ./internal/vcs/git -run TestPullDirtyTreeCode` → FAIL.
- [ ] **Step 2: Implement** the mapping; run → PASS.
- [ ] **Step 3: Write the failing e2e** `sync.spec.ts › pull blocked by local changes offers stash, pull and restore` (mirror of the refs.spec checkout test with `?dirtypull`, button "Stash and pull", calls StashSave / Pull ×2 / StashApply pop=true).
- [ ] **Step 4: Implement** `auto-stash.ts`, switch checkout to it, wire pull; add i18n `pull.autoStash.ok` ("Stash and pull" / "Stash và pull") and reuse the `refs.autoStash.*` texts with an op name parameter.
- [ ] **Step 5: Run** refs + sync specs, `npm test`, `npm run check` → PASS.
- [ ] **Step 6: Commit** `feat(sync): pull blocked by local changes offers stash, pull, restore`.

### Task 3: First pull asks Merge or Rebase; Synchronize (pull + push)

**Files:**
- Modify: `frontend/src/lib/pull-mode.svelte.ts` (`isPullModeChosen(): boolean` — localStorage key present)
- Modify: `frontend/src/lib/components/OpsButtons.svelte` (first Pull without a chosen mode → `choose` dialog "Merge" / "Rebase" with "Remember"; Push dropdown gets "Synchronize")
- Modify: `frontend/src/lib/commands.ts` (`repo.sync`, shortcut none, enabled: Git, upstream set, no operation)
- Create: `frontend/src/lib/sync.ts` — `synchronize(repo: RepoInfo): Promise<void>`: if behind → `startOp('pull')`, stop on failure; then if ahead → `startOp('push')`
- Test: `frontend/e2e/sync.spec.ts`

- [ ] **Step 1: Failing e2e** `first Pull asks merge or rebase once` (clear `sh.pullMode`, click Pull, choose Rebase, expect Pull called with `{rebase:true}`; second Pull asks nothing) and `Synchronize pulls then pushes` (mock tab is ahead 2 / behind 1: expect Pull then Push in that order; with `?opfail` on pull, Push is not called and the error toast names Pull).
- [ ] **Step 2: Run** → FAIL.
- [ ] **Step 3: Implement** `isPullModeChosen`, the dialog, `synchronize`, the command and the dropdown item (i18n `ops.sync` "Synchronize" / "Đồng bộ", `ops.pullModeTitle`).
- [ ] **Step 4: Run** sync + flows specs → PASS.
- [ ] **Step 5: Commit** `feat(sync): pull mode asked once; Synchronize pulls then pushes`.

### Task 4: Working Tree node and unpushed / incoming marks in History

**Files:**
- Modify: `frontend/src/lib/views/history-logic.ts` (`historyRows(commits, opts: { dirty: number; ahead: number; behind: number })` returns a leading `{ kind: 'worktree', count }` row when `dirty > 0`, and marks the first `ahead` commits `unpushed: true`)
- Modify: `frontend/src/lib/views/History.svelte` (render the worktree row: "Uncommitted changes (n)" with the dirty colour, click → `ui.view[repo.id] = 'changes'`; unpushed commits get an orange left mark, Git only)
- Test: `frontend/src/lib/views/history-logic.test.ts`, `frontend/e2e/flows.spec.ts`

- [ ] **Step 1: Failing vitest** `historyRows adds a worktree row only when dirty` and `marks the first ahead commits unpushed`.
- [ ] **Step 2: Implement** `historyRows`; run vitest → PASS.
- [ ] **Step 3: Failing e2e** `History shows uncommitted changes on top and unpushed commits` (SourceHub mock: 5 changes, ahead 2 → row text "Uncommitted changes (5)", 2 options with `data-unpushed`; clicking the row shows the Changes list; SVN tab: no `data-unpushed`).
- [ ] **Step 4: Implement** the rendering; run e2e → PASS.
- [ ] **Step 5: Commit** `feat(history): working tree node and unpushed marks`.

### Task 5: Conflict quick actions on the conflicted file's diff

**Files:**
- Modify: `frontend/src/lib/views/ChangesDiff.svelte` (when the selected row's kind is `conflicted`: a bar with "Open merge editor", "Take ours", "Take theirs", "Mark resolved")
- Modify: `frontend/src/lib/merge-editor.svelte.ts` (export `takeSide(repo: RepoInfo, path: string, side: 'ours'|'theirs'): Promise<void>` using the existing merge-editor backend calls; reuse `api.resolve` for Mark resolved)
- Test: `frontend/e2e/merge-editor.spec.ts`

- [ ] **Step 1: Failing e2e** `conflicted file: quick actions on the diff` (`?mergeconflict`: select the conflicted row → bar visible; "Take theirs" calls the backend with side theirs and the row leaves the conflicted state; SVN conflicted row shows the bar with SVN wording).
- [ ] **Step 2: Implement** `takeSide` and the bar (i18n `conflict.takeOurs` / `takeTheirs` / `markResolved` / `openEditor`).
- [ ] **Step 3: Run** merge-editor + history-edit specs → PASS.
- [ ] **Step 4: Commit** `feat(conflicts): quick actions on the conflicted file's diff`.

### Task 6: Warn when a filter hides committable files (Explorer Files)

**Files:**
- Modify: `frontend/src/lib/explorer-filter.ts` (`hiddenChanged(entries, filter): number` — changed rows excluded by the state/name filter)
- Modify: `frontend/src/lib/components/ExplorerFiles.svelte` (footer note "n changed files hidden by the filter — Show" in `--modified`; grid gets a `filtered-changes` class with a 6 % `--deleted` tint)
- Test: `frontend/src/lib/explorer-filter.test.ts`, `frontend/e2e/explorer.spec.ts`

- [ ] **Step 1: Failing vitest** `hiddenChanged counts modified/added/untracked rows the filter hides` (filter with Modified off → counts the 7 modified mock rows).
- [ ] **Step 2: Implement**; run → PASS.
- [ ] **Step 3: Failing e2e** `turning Modified off warns that changed files are hidden; Show turns it back on`.
- [ ] **Step 4: Implement** the note and tint; run explorer spec → PASS.
- [ ] **Step 5: Commit** `feat(explorer): say when the filter hides changed files`.

### Task 7: Toolbar follows the daily loop

**Files:**
- Modify: `frontend/src/lib/components/AppBar.svelte` (after Stash: "Merge…" → `openMerge` from `history-edit.svelte.ts`, Git only; move `<ThemeToggle/>` out of the toolbar)
- Modify: `frontend/src/lib/components/TitleBar.svelte` (ThemeToggle as a small icon button before the window buttons / at the right on macOS)
- Test: `frontend/e2e/flows.spec.ts`, `frontend/e2e/a11y.spec.ts` (Tab order list: replace `button:Theme` stop)

- [ ] **Step 1: Failing e2e** `toolbar Merge… opens the merge dialog; Theme lives in the title bar`.
- [ ] **Step 2: Implement**; update the a11y Tab-order expectation.
- [ ] **Step 3: Run** flows + a11y + contrast specs → PASS; `npm run e2e:update` for the visual baselines and inspect.
- [ ] **Step 4: Commit** `feat(toolbar): Merge on the toolbar; theme toggle moves to the title bar`.

### Task 8: Background detection of incoming changes

**Files:**
- Modify: `internal/app/app.go` (`RemoteHeads(id string) (map[string]string, error)` via `git ls-remote --heads <upstream remote>`; Git only)
- Test: `internal/app/app_test.go` (`TestRemoteHeadsReportsNewCommit` with a bare remote)
- Create: `frontend/src/lib/remote-watch.svelte.ts` — every 5 min for open Git tabs (and on window focus, at most once a minute): compare the upstream head with the tracking ref; set `incoming[repoId] = true`
- Modify: `frontend/src/lib/components/TabBar.svelte` (green ↓ dot on tabs with `incoming`), `OpsButtons.svelte` (Pull badge shows "new" until fetched)
- Test: `frontend/e2e/sync.spec.ts` (mock `RemoteHeads` returns a new hash → tab shows the dot; Fetch clears it)

- [ ] **Step 1: Failing Go test**, implement `RemoteHeads`, run → PASS; regenerate Wails bindings (`wails generate module`).
- [ ] **Step 2: Failing e2e**, implement the store, the dot and the clear-on-fetch; run → PASS.
- [ ] **Step 3: Commit** `feat(sync): background detection of incoming changes`.

---

**Done in this round (not in the tasks):** Commit and Stash toolbar buttons; auto-stash for a blocked checkout (`frontend/src/lib/ref-actions.svelte.ts`).
