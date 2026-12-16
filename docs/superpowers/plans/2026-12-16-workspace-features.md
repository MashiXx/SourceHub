# Workspace Features Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a live console, a SmartSVN-style project explorer, a project manager (tabs ↔ grouped list), and a free drag-and-drop panel layout (dockview) with presets, saved layouts and a View ▸ Panels show/hide menu.

**Architecture:** Same patterns as the roadmap: optional `vcs` interfaces + `Capabilities` flags, App bindings in per-feature files under `internal/app/`, apperr codes with vi+en text, Svelte 5 stores, dev-mock for e2e. The console taps a process observer in `internal/execx`. The dock is one `dockview-core` instance hosting Svelte panels via `mount()`; panels read the active repo from state.

**Tech Stack:** Go 1.26 + Wails v2.17.2, Svelte 5 + TS + Tailwind v4, dockview-core (MIT, new), Vitest, Playwright.

**Spec:** `docs/superpowers/specs/2026-12-16-workspace-features-design.md` (sections 5.1–5.4 and 8 are binding).

## Global Constraints

- Exe ≤ 20 MB (`wails build -clean -trimpath -ldflags "-s -w"`); only new dependency: `dockview-core`.
- Every new user-visible string in vi + en (`frontend/src/lib/i18n/*messages*.ts`); every new error is an apperr code with vi+en text (`TestEveryCodeHasMessages`).
- SVN paths as `./rel@` / `--targets`; URLs with `@peg`; mutations via the repo write queue; never print stdin payloads.
- Console text and command lines MUST pass `redact` before leaving the backend (passwords, tokens, `user:pass@` URLs, `--password` values, `http.extraheader`/`Authorization` values).
- Shortcuts in `commands.ts` only; `Ctrl` = `⌘` on macOS. New: `Ctrl+Shift+Y` toggle console, `Ctrl+Shift+O` switch project, `F6`/`Shift+F6` cycle panels. `Ctrl+\`` stays "open terminal", `Ctrl+P` stays "go to branch".
- Global shortcuts stay blocked while any `openDialogs` entry is open (add every new dialog to that list).
- Gates per task: `go build ./... && go vet ./... && go test ./...`, `GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go vet ./...`, `cd frontend && npm run check && npm test`, Playwright `npx playwright test -c e2e/playwright.config.ts --grep-invert perf` on a task-specific `E2E_PORT` (never two runs on one port). Regenerate Wails bindings with `wails generate module` (needs `frontend/dist/.keep`).
- Explorer must stay smooth at 10 000 files; panels for an unsupported repo kind show an explanatory empty state (spec §8.1).
- Bump `dev-mock.ts` / `dev-mock-data.ts` and the caps mirrors (`vcs-ui.ts` GIT_CAPS/SVN_CAPS, dev-mock) for every new capability.

## Review Focus

1. **Secrets in console output** — a remote URL `https://u:p@host/r.git`, `svn --password x`, and `-c http.extraheader=AUTHORIZATION: bearer T` must never appear unredacted, including in the command line itself and in stderr (Task 1 test `TestConsoleRedactsSecrets`).
2. **Flooding** — `svn update` of 20 000 files must not freeze the UI: backend batches emits (≤ 1 event / 50 ms), frontend list is virtual, ring capped at 5000 (Task 1 `TestConsoleBatchesAndCaps`, Task 2 e2e `console streams 20k lines`).
3. **Unicode / odd names** — explorer and console with `tệp mới.txt`, names containing `@`, spaces, leading `-` (Task 3 `TestExplorerOddNames` git+svn).
4. **Corrupt or stale layout JSON** — unknown panel ids, malformed JSON, older `layoutVersion` → fall back to Classic + notice, never a blank window (Task 6 vitest `restoreLayout falls back`).
5. **Project whose folder vanished / duplicate paths differing only by case** — greyed "missing" row; same `PathKey` never listed twice (Task 5 `TestProjectsDedupAndMissing`).

---

### Task 1: Console backend — process observer, redaction, ring buffer, events

**Files:**
- Create: `internal/redact/redact.go` (+`redact_test.go`) — move `redactURL`/`redactText` logic from `internal/vcs/git/clone.go` here (clone.go then calls `redact.URL`/`redact.Text`).
- Create: `internal/execx/observe.go` (+test), `internal/app/console.go` (+`console_test.go`).
- Modify: `internal/execx/runner.go` (emit events from `Run`, `RunInput`, `Stream*`), `internal/app/ops.go` (`startOp` tags ctx as user-origin), `internal/app/app.go` (install observer at startup, uninstall at shutdown).

**Interfaces (Produces):**
- `redact.URL(u string) string`, `redact.Text(s string) string`, `redact.Args(args []string) []string` (masks value following `--password`, `--username` kept; masks `user:pass@` in any arg; masks value of `-c http.extraheader=…` / `-c http.*.extraheader=…` and any `Authorization:` text → `***`).
- `execx`: `type ProcEvent struct{ Proc uint64; Kind string /* "start"|"out"|"err"|"exit" */; Bin string; Args []string; Dir string; Line string; Code int; Millis int64; User bool }`; `func SetObserver(fn func(ProcEvent))` (nil = off; one global observer, atomic); `func WithUser(ctx context.Context) context.Context`; `func IsUser(ctx) bool`. Out/err lines are the same lines `Stream` already splits (CR-split progress lines are delivered as "out"). Stdin is never reported.
- `app`: `type ConsoleLine struct{ Seq uint64 \`json:"seq"\`; Proc uint64 \`json:"proc"\`; RepoID string \`json:"repoId"\`; Kind string \`json:"kind"\` /* cmd|out|err|exit */; Text string \`json:"text"\`; Class string \`json:"class"\` /* write|network|read */; User bool \`json:"user"\`; Code int \`json:"code"\`; Millis int64 \`json:"millis"\`; Time int64 \`json:"time"\` }`. Event `console:lines` with payload `[]ConsoleLine`. Bindings `ConsoleHistory() []ConsoleLine`, `ConsoleClear()`.
- `classifyCommand(bin string, args []string) string` in `internal/app/console.go`: skip leading global options (`-c k=v`, `-C dir`, `--no-pager`, `--git-dir=…`, `--non-interactive`…); git `fetch|pull|push|clone|ls-remote|submodule update|lfs pull` → network; `commit|merge|rebase|cherry-pick|revert|reset|checkout|switch|branch -d/-m|tag|stash (not list/show)|add|rm|mv|update-index|apply|restore|worktree add/remove|remote add/remove/rename/set-url|config (write)` → write; else read. svn `update|switch|merge|commit|checkout|export|copy|move|delete|add|revert|resolve|lock|unlock|propset|propdel|changelist|cleanup|import|mkdir` → write (`update/switch/checkout` also network but class write); `status -u|info URL|log URL|list|cat URL` → network only when an arg is a URL; else read.

**Decisions fixed here:** RepoID = id of the open repo whose root is a prefix (by `fsx.PathKey`) of `Dir`, else `""`. Read-class processes record only their `cmd` and `exit` lines (output dropped) unless `User` — keeps background `status` from evicting update output. Ring = 5000 lines app-wide; `cmd` line text = `bin-base args…` with `redact.Args`, absolute paths under the repo root shown relative. Emits batched: flush every 50 ms or 500 lines.

- [ ] **Step 1: Failing tests** — `internal/redact/redact_test.go`: `TestURL` (`https://u:p@h/r` → `https://h/r`, password containing `@`), `TestArgs` (`[]string{"--password","s3cret","-c","http.extraheader=AUTHORIZATION: bearer T","https://u:p@h/x"}` → none of `s3cret`, `bearer T`, `u:p@` present). `internal/execx/observe_test.go`: `TestObserverSeesStartOutExit` (helper process prints 2 lines + exits 3 → events start,out,out,exit with Code 3, Millis ≥ 0, same Proc), `TestObserverNeverSeesStdin` (RunInput with "secret" stdin → no event contains it). `internal/app/console_test.go`: `TestConsoleRedactsSecrets` (fake observer feed with secrets in args and stderr → `ConsoleHistory()` has none), `TestConsoleBatchesAndCaps` (feed 20 000 out lines of a write-class proc → history length 5000, last line present, emits ≤ 50 per second of fake clock or ≥ 40 lines per event), `TestClassifyCommand` (table above incl. `git -c x=y fetch` → network, `git status` → read, `svn update` → write, `svn info https://…` → network), `TestConsoleReadClassKeepsOnlyCmdAndExit`, `TestConsoleRepoIDByRoot`.
- [ ] **Step 2: Run** `go test ./internal/redact ./internal/execx ./internal/app -run 'Redact|Observer|Console|Classify|TestURL|TestArgs'` → FAIL (undefined).
- [ ] **Step 3: Implement** the files above; `git/clone.go` uses `redact` (existing `TestRedactURL`, `TestInvalidCloneURLIsRedacted` must still pass).
- [ ] **Step 4: Run** full Go gates → PASS.
- [ ] **Step 5: Commit** `feat(console): process observer, redaction package, console ring buffer + events`.

### Task 2: Console panel (frontend)

**Files:**
- Create: `frontend/src/lib/console.svelte.ts` (+`console.test.ts`), `frontend/src/lib/components/ConsolePanel.svelte`, `frontend/e2e/console.spec.ts`.
- Modify: `frontend/src/lib/api.ts` (+ConsoleHistory/ConsoleClear/event), `frontend/src/lib/commands.ts` (`view.console` Ctrl+Shift+Y, checked), `frontend/src/lib/components/RepoView.svelte` (temporary host: bottom `SplitPane name="console" direction="v"` around the workspace, shown when `ui.consoleOpen`; Task 6 replaces this host), i18n, `dev-mock.ts` (emits `console:lines` for mock ops — mock `StartUpdate` on the SVN repo streams ≥ 40 `U/A/D/C` lines over ~1 s; a `?consoleflood` flag streams 20 000), `frontend/src/lib/state.svelte.ts` (`ui.consoleOpen` persisted in localStorage like zoom).

**Interfaces (Produces):**
- `consoleStore`: `{ lines: ConsoleLine[]; showBackground: boolean; follow: boolean; scope: 'repo'|'all'; query: string }`, `pushLines(ls)`, `clear()`, `visibleLines(store, activeRepoId): ConsoleLine[]` (pure, exported for tests).
- `parseFileLine(text: string): { code: 'A'|'M'|'D'|'C'|'G'|'R'|'U'; path: string } | null` — svn update/merge/switch rows (`^[UGADCER ][UGADCER ][ B][ C] {1,}(\S.*)$`, first non-space status char wins, `C` in any col → C), git `create mode … path` → A, `delete mode … path` → D, ` path | n ++--` → M, `rename a => b` → R. Paths shown as given.
- `consoleEvents.onFileClick: (repoId: string, path: string) => void` (no-op until Task 4 wires explorer select).

**UI (spec §5.1):** toolbar: search, Clear, Follow toggle, "Background commands" toggle, scope Repo/All; blocks per `proc` with time, repo name, command, output lines coloured by `parseFileLine` code (added/modified/deleted/conflict tokens), footer ✓/✗ + duration; virtual list (reuse the project's existing virtual-list helper used by FileList/History); file rows are buttons calling `onFileClick`. Empty state text. `role="log"` + `aria-live="polite"` only for exit lines.

- [ ] **Step 1: Failing tests** `console.test.ts`: `parseFileLine` table (svn `U    trunk/a.c`, `C    x`, ` U   y` (prop), `A  + z`?—`A    sub/thư mục/tệp.txt`, git `create mode 100644 src/a.ts`, ` src/b.ts | 4 ++--`), `visibleLines hides read-class unless showBackground`, `scope repo filters by repoId`, `pushLines caps at 5000 keeping newest`.
- [ ] **Step 2: Run** `npm test -- console` → FAIL.
- [ ] **Step 3: Implement**.
- [ ] **Step 4: e2e** `console.spec.ts`: `Ctrl+Shift+Y opens console`, `svn update streams file lines and ends with ✓`, `clicking clear empties`, `background toggle reveals status commands`, `console streams 20k lines` (`?consoleflood`, assert last line visible with Follow on and UI responsive: a click on a toolbar button resolves < 1 s), `shortcut blocked while a dialog is open`.
- [ ] **Step 5: Gates + commit** `feat(console): live console panel`.

### Task 3: Explorer backend (Git + SVN)

**Files:** Create `internal/vcs/git/explorer.go`, `internal/vcs/svn/explorer.go` (+tests), `internal/app/explorer.go` (+test). Modify `internal/vcs/ext.go`, `internal/vcs/types.go` (caps), `internal/vcs/git/repo.go` / `svn/repo.go` (caps + compile-time assertions), frontend caps mirrors, `dev-mock.ts`.

**Interfaces (Produces):**
- `vcs.ExplorerEntry{ Path string \`json:"path"\` /* rel, '/' */; Dir bool \`json:"dir"\`; Local string \`json:"local"\`; LastRev string \`json:"lastRev"\`; Author string \`json:"author"\`; LockOwner string \`json:"lockOwner"\`; Size int64 \`json:"size"\` }`; `Local` ∈ `unchanged|modified|added|deleted|missing|renamed|untracked|ignored|conflicted|replaced`.
- `vcs.ExplorerSnapshot{ Entries []ExplorerEntry \`json:"entries"\`; Truncated bool \`json:"truncated"\` }` — cap 200 000 entries.
- `vcs.ExplorerRemote{ Path string \`json:"path"\`; State string \`json:"state"\` /* modified|added|deleted */; Rev string \`json:"rev"\` }`.
- `vcs.Explorer` interface: `ExplorerTree(ctx) (ExplorerSnapshot, error)`, `ExplorerRemote(ctx) ([]ExplorerRemote, error)`; optional `vcs.ExplorerHistorian`: `ExplorerLastCommits(ctx, paths []string) (map[string]Commit, error)` (Git only; ≤ 500 paths per call, else apperr `invalid_request`).
- Caps: `Explorer bool \`json:"explorer"\``, `ExplorerLastCommits bool \`json:"explorerLastCommits"\``.
- App: `ExplorerTree(id string) (vcs.ExplorerSnapshot, error)`, `ExplorerRemote(id string) ([]vcs.ExplorerRemote, error)` (runs as user-origin ctx, cancellable via existing cancel-token pattern `ExplorerRemoteCancelable(id, token)` + `CancelToken(token)` if such a helper exists, else plain), `ExplorerLastCommits(id string, paths []string) (map[string]vcs.Commit, error)`.

**Decisions:** SVN tree = `svn status -v --no-ignore --xml` from root (gives `wc-status item`, `commit revision`, `author`, `lock owner`); `svn:externals` content excluded. SVN remote = `svn status -u --xml` (`repos-status item` ≠ none). Git tree = `ls-files -z --cached` ∪ `ls-files -z --others --exclude-standard` (untracked) ∪ `ls-files -z --others --ignored --exclude-standard --directory` (ignored dirs as one Dir entry, not expanded), states overlaid from `status --porcelain=v2 -z`; Dir entries synthesised for every parent folder; submodule gitlinks are `Dir` entries with their status. Git remote = `diff --name-status -z HEAD...@{upstream}` (no upstream → empty, not an error). Sizes from `os.Lstat`, 0 for dirs/missing.

- [ ] **Step 1: Failing tests** (real git/svn fixtures, existing helpers): `TestGitExplorerStates` (unchanged, modified, added, deleted→missing vs staged delete→deleted, renamed, untracked, ignored dir as single entry, conflicted), `TestGitExplorerRemote` (clone, upstream commit modifies a.txt + adds b.txt, fetch → states modified/added), `TestGitExplorerLastCommits` (two files, two commits → correct hash per path; 501 paths → invalid_request), `TestSVNExplorerStates` (incl. lock owner after lock, ignored via svn:ignore, missing), `TestSVNExplorerRemote` (second WC commits → first WC sees modified with rev), `TestExplorerOddNames` (git + svn: `tệp mới.txt`, `a@b.txt`, `-dash.txt`, `with space/x.txt`), `TestExplorerTruncates` (set cap var to 3 in test).
- [ ] **Step 2: Run** → FAIL. **Step 3: Implement.** **Step 4: Gates** (+bindings regen). **Step 5: Commit** `feat(explorer): Git/SVN explorer snapshot, remote state, last commits`.

### Task 4: Explorer panels (frontend)

**Files:** Create `frontend/src/lib/filetypes.ts` (+test), `frontend/src/lib/explorer.svelte.ts`, `frontend/src/lib/explorer-filter.ts` (+test), `frontend/src/lib/components/ExplorerDirs.svelte`, `ExplorerFiles.svelte`, `frontend/e2e/explorer.spec.ts`. Modify `RepoView.svelte` (temporary host: new view `'explorer'` in the main area with an internal `SplitPane name="explorer"` dirs | files; Sidebar nav item "Explorer" + command `view.explorer` Ctrl+3), `console.svelte.ts` (wire `onFileClick` → open explorer view, select the file), settings (explorer prefs), i18n, dev-mock (10 000-file mock tree behind `?bigtree`, normal mock ≈ 60 files covering every state).

**Interfaces (Produces):**
- `type FileGroup = 'code'|'web'|'data'|'doc'|'image'|'binary'|'other'`; `fileGroup(path: string): FileGroup`; `fileIcon(path, dir): { icon: Component; colorVar: string }` (lucide icons only).
- `type ExplorerFilter = { states: Record<LocalState|'remote', boolean>; groups: FileGroup[] | null /* null = all */; exts: string[] | null; query: string }`, defaults: all states on except `ignored`.
- `dirTree(entries): DirNode` with `{ name, path, count /* files below, recursive */, changed: boolean, children }`; `filesUnder(entries, dir: string, filter, remote: Map<string, ExplorerRemote>): Row[]` (recursive, `Row = entry + remote + relDir`); `stateCounts(...)` for button badges; `sortRows(rows, col, dir)`.
- Settings: Go `ExplorerPrefs` stored as `map[string]json.RawMessage` keyed by repo id under `settings.ExplorerPrefs` (`json:"explorerPrefs"`); bindings `ExplorerPrefs(id) string`, `SetExplorerPrefs(id, json string) error` (≤ 8 KB, else `invalid_request`).
- `explorerSelect(repoId: string, path: string): void` (used by console).

**UI (spec §5.2):** Dirs: tree (reuse repo-browser tree keyboard helpers), counts `(n)`, changed dot, context menu (Reveal, SVN Update folder → existing update op with path if supported else hidden, Ignore). Files: virtual table with columns Name (icon), Local State, Remote State, Last Rev, Relative Directory, + Author / Lock for SVN; sortable headers, resizable columns (widths in prefs); toolbar: name filter, state toggle buttons with counts (`Không đổi`, `Đã sửa`, `Mới`, `Chưa theo dõi`, `Bị bỏ qua`, `Thiếu/Xóa`, `Xung đột`, `Đổi trên server`), "Loại tệp ▾" menu (groups + extensions present), "Remote" refresh button (shows spinner; SVN contacts server). Multi-select; double-click → diff (changed) or open with default app (unchanged); context menu reuses existing commands (diff, history, blame, open, reveal, add, remove, rename, ignore, discard, lock/unlock, properties) — enablement from existing caps. Git Last Rev: request `ExplorerLastCommits` for visible rows (debounced 150 ms, cache keyed by HEAD hash). Snapshot loads only while the explorer view/panel is visible (spec §8.5), LRU 3 repos; refresh on `repo:changed`. After an `op:done` of kind fetch / pull / update / switch for the active repo, re-run `ExplorerRemote` automatically if the explorer is visible (spec §5.2: remote state refreshes on manual Refresh or right after Fetch/Update); never on a timer.

- [ ] **Step 1: Failing vitest**: `fileGroup` table (`.java`→code, `.ts`→code, `.svelte`→web, `.html`→web, `.json/.xml/.yml`→data, `.md/.pdf/.docx`→doc, `.png/.svg`→image, `.zip/.exe/.dll/.jar`→binary, `Makefile`→code, `noext`→other, case-insensitive), `dirTree counts recursive and marks changed`, `filesUnder is recursive with relDir`, `filter hides ignored by default`, `state toggle + group + query combine (AND)`, `sortRows stable by name tie-break`.
- [ ] **Step 2–3:** run → FAIL; implement.
- [ ] **Step 4: e2e** `explorer.spec.ts`: `tree shows counts and selecting a folder lists files recursively`, `state toggles and type menu filter rows; counts update`, `sorting by Local State`, `remote refresh marks server-changed files`, `double-click opens diff`, `console file click selects file in explorer`, `10k files: open + filter under 1.5 s` (perf-tagged `@perf` so default runs skip it, plus a non-perf smoke with `?bigtree` asserting the row count text).
- [ ] **Step 5: Gates + commit** `feat(explorer): directories tree and files table with filters`.

### Task 5: Project manager

**Files:** Create `internal/app/projects.go` (+test), `frontend/src/lib/projects.svelte.ts` (+test), `frontend/src/lib/components/ProjectsPanel.svelte`, `frontend/e2e/projects.spec.ts`. Modify `internal/settings/types.go` (+normalize), `internal/app/app.go` (OpenRepo auto-adds), `frontend/src/App.svelte` / `TabBar.svelte` (hide tab bar in list mode; temporary host: ProjectsPanel as a left `SplitPane name="projects"` outside RepoView when `nav==='list'`; Task 6 moves it into the dock), `commands.ts` (`view.nav.tabs`/`view.nav.list` radio items in a View ▸ "Điều hướng dự án" submenu; `project.switch` Ctrl+Shift+O → `host.showPalette('projects')`), `CommandPalette.svelte` (mode `'projects'` fuzzy over projects), i18n, dev-mock.

**Interfaces (Produces):**
- Go settings: `ProjectNav string \`json:"projectNav"\`` (`"tabs"` default | `"list"`), `Projects []Project \`json:"projects"\``, `Groups []ProjectGroup \`json:"groups"\``; `Project{ Path, Name string; Kind vcs.Kind; Group string /* "" = unsorted */; Order int }`; `ProjectGroup{ ID, Name string; Order int; Collapsed bool }`. `normalize()` drops duplicate paths by `fsx.PathKey` (keep first), groups with empty ID, and remaps projects pointing at unknown groups to `""`. Seed on first read when `Projects == nil`: from `Recent` (+ `OpenTabs`) into unsorted.
- App: `type ProjectsState struct{ Nav string; Projects []ProjectView; Groups []settings.ProjectGroup }`, `ProjectView = Project + Missing bool \`json:"missing"\``; bindings `Projects() ProjectsState`, `SetProjectNav(nav string) error` (`invalid_request` otherwise), `SaveProjects(projects []settings.Project, groups []settings.ProjectGroup) error` (validates, normalises, saves), `RelocateProject(oldPath, newPath string) (ProjectsState, error)` (new path must be a repo of the same kind, else `not_a_repository`/`repo_kind_mismatch` — add codes). `OpenRepo` success adds the path to unsorted if absent. Event `projects:changed`.
- Frontend: `projects` store `{ nav, projects, groups }`, `groupTree(state, query)`, `moveProject(state, path, groupId, index)`, `createGroup/renameGroup/deleteGroup` (delete moves members to unsorted) — pure helpers + `persist()` debounced 300 ms.

**Behaviour (spec §5.3, §8.3–8.4):** rows: name, GIT/SVN badge, branch (from open repo status when open, else blank), dirty dot (open repos only), "open" marker; click → open/switch (reuses `openRepoPath`/tab activation); drag rows between groups / reorder (pointer drag + keyboard: `Alt+↑/↓` reorder, context "Move to group ▸"); context menu: Rename display name, Move to group, Remove from list, Reveal, Close (stop running in background), for missing rows: Locate folder…, Remove; group context: Rename, Delete, New group; "+ Add project" menu (Open folder, Clone, Checkout SVN). In list mode keep at most 10 open repos: opening an 11th closes the least-recently-used open repo with no running op (MRU from existing `mruTouch`). `Ctrl+Tab`/`Ctrl+W` unchanged semantics. Switching nav mode never closes repos.

- [ ] **Step 1: Failing tests** Go: `TestProjectsSeedFromRecent`, `TestProjectsDedupAndMissing` (two paths differing by case on Windows → one; deleted folder → Missing true), `TestOpenRepoAddsProject`, `TestSaveProjectsRejectsBadGroup` (normalises to unsorted), `TestSetProjectNavValidates`, `TestRelocateProject`. vitest: `groupTree filters by query across groups`, `moveProject reorders and changes group`, `deleteGroup moves members to unsorted`.
- [ ] **Step 2–3:** run → FAIL; implement.
- [ ] **Step 4: e2e** `projects.spec.ts`: `switch to list mode hides tabs and shows panel`, `click switches repo; state kept (selected file preserved)`, `drag project into group persists after reload`, `create/rename/delete group`, `missing project row offers Locate/Remove`, `Ctrl+Shift+O palette switches project`, `11th open repo closes LRU`, `back to tabs mode shows the same open repos as tabs`.
- [ ] **Step 5: Gates + commit** `feat(projects): project manager list with groups; tabs/list navigation`.

### Task 6: Dock infrastructure (dockview) + Classic preset

**Files:** `npm i dockview-core` (exact version pinned). Create `frontend/src/lib/dock/registry.ts` (panel ids, titles, components), `frontend/src/lib/dock/dock.svelte.ts` (controller: create, restore, save, toggle), `frontend/src/lib/dock/layouts.ts` (+test: presets, validation, migration), `frontend/src/lib/dock/DockHost.svelte`, `frontend/src/lib/dock/dock-theme.css`, panel wrapper components under `frontend/src/lib/panels/` (`ChangesPanel`, `DiffPanel`, `HistoryPanel`, `CommitDetailPanel`, `SidebarPanel`, plus existing `ProjectsPanel`, `ExplorerDirs`, `ExplorerFiles`, `ConsolePanel`). Create `internal/settings/layouts.go` (+test) and `internal/app/layouts.go` (+test). Modify `RepoView.svelte`/`App.svelte` (DockHost replaces the SplitPane hosts from Tasks 2/4/5 and the current sidebar/main split), `LocalChanges.svelte`, `History.svelte`, `CommitDetail.svelte` (split list vs diff/detail into separately mountable parts sharing existing stores), e2e tests that assumed the old DOM.

**Interfaces (Produces):**
- `PanelId = 'projects'|'sidebar'|'changes'|'diff'|'history'|'commit-detail'|'dirs'|'files'|'console'`; `PANELS: Record<PanelId, { titleKey: string; component: Component; landmark: string }>`.
- `layouts.ts`: `LAYOUT_VERSION = 1`; `type SavedLayout = { version: number; dock: SerializedDockview; hidden: Record<PanelId, HiddenSpot> }` where `HiddenSpot = { group?: string; position?: 'left'|'right'|'above'|'below'|'within'; refPanel?: PanelId; size?: number }`; `PRESETS: { classic, smartsvn, focusDiff }` (functions returning `SavedLayout`); `validateLayout(x: unknown): SavedLayout | null` (unknown panel ids → null; wrong version → `migrateLayout` or null).
- dock controller: `dock.restore(saved: SavedLayout | null)` (null/invalid → classic + `notify('layout_reset')`), `dock.current(): SavedLayout`, `dock.applyPreset(name)`, `dock.isVisible(id)`, `dock.toggle(id)`, `dock.showAll()`, `dock.reset()`, `dock.focusNext(dir: 1|-1)`, `dock.movePanel(id, position, ref)`.
- Go: `layouts.json` next to settings: `{ "current": json, "saved": { name: json } }`, atomic write (temp + rename) through the settings save queue; bindings `LayoutsLoad() (Layouts, error)` where `Layouts{ Current string; Saved map[string]string }` (raw JSON strings), `LayoutSaveCurrent(json string) error` (debounced by the frontend 500 ms; ≤ 256 KB), `LayoutSaveAs(name, json string) error` (name 1–60 chars, trimmed), `LayoutDelete(name string) error`, `LayoutRename(old, new string) error`. Codes: `layout_name_invalid`, `layout_too_large`, `layout_exists` (SaveAs over an existing name is allowed only via `overwrite bool` param → signature `LayoutSaveAs(name, json string, overwrite bool)`).

**Decisions:** the dock hosts panels for the active repo; panels read `activeRepo()` and render their empty state when no repo / capability missing (spec §8.1). View modes keep living inside panels (spec §8.2): `diff` shows MergeEditor when `view==='merge'`; `history` hosts History / FileHistory / Blame / RepoBrowser / RevGraph / Stash per the existing `ui.view` switch. Title bar, menu, toolbar (`AppBar`, `OpProgress`, `OperationBanner`) stay above the dock. Welcome screen shows inside the dock area when no repo is open (projects panel still visible in list mode). Classic preset = today's look: `sidebar` left 240px | `changes`+`diff` (changes 380px | diff) with `history` and `commit-detail` as tabs in the same groups (`view.changes`/`view.history` commands activate the right panels), `console` hidden, explorer panels hidden, `projects` left of sidebar only in list mode. dockview theme rewritten with app tokens; tab height 32px; drop-target overlay uses `--accent` at 20% alpha.

- [ ] **Step 1: Failing vitest** `layouts.test.ts`: `presets validate`, `validateLayout rejects unknown panel`, `restoreLayout falls back to classic on malformed JSON` (controller with a fake dockview), `hidden spot round-trips`; Go `TestLayoutsAtomicAndLimits`, `TestLayoutSaveAsOverwrite`, `TestLayoutsCorruptFileIgnoredWithBackup`.
- [ ] **Step 2–3:** run → FAIL; implement; migrate every existing e2e spec that depended on the old DOM so the full suite passes with the Classic preset (behaviour unchanged).
- [ ] **Step 4: e2e** `dock.spec.ts`: `drag panel tab to right edge splits`, `drop in centre stacks as tab`, `layout persists after reload`, `malformed saved layout falls back to classic with notice`, `F6 cycles focus through panels`.
- [ ] **Step 5: Measure** release exe size (must be ≤ 20 MB; record number) and `GOOS=darwin` vet; **commit** `feat(layout): dockview host, panels, persistence, classic preset`.

### Task 7: Layout presets, saved layouts, View ▸ Panels, keyboard moves

**Files:** Modify `frontend/src/lib/commands.ts` (View ▸ Bố cục submenu: presets radio, saved layouts radio, "Lưu bố cục hiện tại thành…", "Quản lý bố cục…", "Khôi phục mặc định"; View ▸ Khung submenu: one checkable item per panel (`view.panel.<id>`), separator, "Hiện tất cả khung", "Khôi phục bố cục mặc định"; palette commands "Ẩn/hiện khung …", "Di chuyển khung tới…"; `F6`/`Shift+F6`), create `frontend/src/lib/components/LayoutDialog.svelte` (save-as + manage: rename/delete, overwrite confirm) and add it to `openDialogs`, `frontend/e2e/layouts.spec.ts`, visual baselines for 3 presets × 2 themes.

**Behaviour (spec §5.4 incl. user addition):** hiding stores the panel's `HiddenSpot`; showing restores to that spot, else docks at the right edge; tab ✕ = uncheck; preset SmartSVN = `dirs` left 260px | `files` right, `diff` below `files` (40%), `console` bottom 180px across, `sidebar`/`changes`/`history` as tabs with `dirs`; Focus diff = `changes` 260px | `diff` large, `history` tab beside `changes`, `console` bottom 120px. Current layout auto-saved 500 ms after any change. "Di chuyển khung tới…" = palette with targets (left/right/above/below of each visible panel, or "tab with …").

- [ ] **Step 1: Failing vitest** for menu model: `panels submenu lists 9 panels with checked state`, `toggle hides then restores to same group`.
- [ ] **Step 2–3:** implement.
- [ ] **Step 4: e2e** `layouts.spec.ts`: `View > Panels unchecks console and re-check restores it at the same place`, `apply SmartSVN preset shows dirs/files/console`, `save as "Review" then switch presets and back restores it`, `rename/delete saved layout`, `Show all panels`, `reset to default`, `move panel via palette`, `layout dialog blocks global shortcuts`; visual `layout-classic|smartsvn|focusdiff-dark|light`.
- [ ] **Step 5: Gates + commit** `feat(layout): presets, saved layouts, View > Panels show/hide`.

### Task 8: Final verification and write-up

- [ ] Full gates; release build (record size); `docs/nhat-ky-thay-doi.md` new section "Không gian làm việc" (every decision with reason, unverified items); README features + shortcuts (`Ctrl+Shift+Y`, `Ctrl+Shift+O`, `F6`, `Ctrl+3`); `docs/verification.md` manual checklist additions; commit `docs: workspace features write-up`.
