# Verification

What is checked automatically, how to run each check, and what still needs a person at a real
Windows desktop. Performance numbers are in [perf.md](perf.md).

## Automated

| Suite | Command | Covers | Last result (2026-12-15) |
|---|---|---|---|
| Go format / vet | `gofmt -l internal` · `go vet ./...` | | clean |
| Go unit + integration | `go test ./... -count=1` | **Real git and svn binaries** on temp repos. Git: status/stage/unstage incl. renames, discard incl. junction/symlink/nested-repo guards (`discard_link_windows_test.go`), commit/amend, log paging, diff sides (binary, too-large, missing objects), push/pull/fetch against local remotes, write-queue ordering. SVN (`internal/vcs/svn`, skipped when `svn`/`svnadmin` are missing): checkout, status/expansion of unversioned dirs, virtual staging incl. concurrent mark/commit, commit scope, discard safety incl. Windows junctions (`safety_windows_test.go`), log/diff/update/auth error classification, XML parsing. App layer (`internal/app`): repo open/close, tabs, op lifecycle/cancel, watcher-failure reporting, SVN integration. `internal/watch`, `internal/execx` (process trees, queue), `internal/settings`, `internal/apperr` (every error code has vi + en text). | all packages ok |
| Backend performance | `$env:SOURCEHUB_BENCH=1; go test ./internal/bench -v -run 'TestPerfReport\|TestSVNSelectionScaling' -timeout 40m` | Generated 5,000-change git tree, 20,000-commit history, 3,000-change SVN WC, plus SVN selection scaling. Opt-in, so `go test ./...` skips it. | see perf.md |
| Frontend types | `npm run check` (svelte-check) | all `.svelte`/`.ts` under `src/` | 0 errors, 0 warnings |
| Frontend unit | `npm test` (vitest) | state helpers, refresher, op tracker, auth retry queue, commands/menus, virtual list maths, history merge/paging, line diff, i18n key parity and no Vietnamese literals in components | 20 files, 189 tests passed |
| Build | `npm run build` | production bundle compiles | ok |
| End-to-end | `npm run e2e` (Playwright, headless Chromium, vite + dev mock on port 5231) | see below | 36 passed |

### End-to-end suite (`frontend/e2e/`)

The suite runs against the dev mock (`src/dev-mock.ts`), not real git/svn and not WebView2. It
verifies UI behaviour and wiring. Where the mock doesn't model a state change (Stage/Unstage
don't move files), the test asserts the exact backend call the UI made.

- `flows.spec.ts` (17 tests):
  - Workspace: Welcome → open a recent repo as a tab; select a file → its diff shows; stage
    with Space and unstage with Enter on the file listboxes; Ctrl+A + Space stages all; commit
    with a message (button enablement, call, box cleared); history paging by scrolling (Log
    called with skip 500, then 1000).
  - Menus: lone Alt focuses the menu bar, arrows move, Esc closes the menu and then returns
    focus to where it was; Alt+H access key; F10.
  - Theme menu: Enter opens it with focus on an item, arrows move, Esc returns focus to the
    button.
  - Dialog focus trap: About dialog, 8× Tab and 4× Shift+Tab stay inside, Esc closes, focus
    returns.
  - Repo tabs: arrow keys switch tabs.
  - Settings: theme toggle light ⇄ dark (attribute and real background change); language
    vi ⇄ en from the View menu.
  - SVN: Update → sign-in dialog → credentials → automatic retry succeeds; Checkout dialog
    Cancel returns focus; no pull-mode or push chooser on SVN tabs.
- `visual.spec.ts`: full-page baselines of 6 scenes × 2 themes (welcome, changes + diff,
  history, View→Theme menu, About dialog, SVN changes) in `e2e/baselines/`. Comparison uses
  Playwright `toHaveScreenshot`: at most 1 % of pixels may differ, with a per-pixel colour
  threshold of 0.2. The clock is fixed, so relative dates are stable, and animations and the
  caret are disabled. **The baselines were generated at the end of round 2, while other agents
  were still changing visuals, so they record that snapshot and are not approved designs.** After
  an intended visual change, run `npm run e2e:update` and review the PNG diffs in the commit.
  They are Chromium/Windows renders, so a different OS or font stack will need its own
  baselines.
- `contrast.spec.ts`: WCAG contrast of the theme tokens as the browser resolves them, for both
  themes. This is 147 pairs per theme: text on all surfaces, chips, badges, buttons, diff and
  syntax colours ≥ 4.5:1; focus ring and control borders ≥ 3:1. It currently reports 0
  failures. It checks token pairs, not every composited state (opacity overlays and mixed
  colours are not covered).
- `perf.spec.ts`: startup, list scrolling (5,000 files / 10,000 commits), 5,000-line diff
  latency, heap. Results are in perf.md.

Env knobs: `E2E_PORT` (default 5231, and an already running vite is reused), `E2E_CHROMIUM`
(browser path), `E2E_RESULTS` (artifacts and perf.json, default `%TEMP%\sourcehub-e2e`). The
config uses the locally cached Chromium build 1255 when present. Otherwise install a browser
with `npx playwright install chromium`.

### Not automated, and why

- **Race detector:** `go test -race` needs cgo and a C toolchain, and this machine has
  `CGO_ENABLED=0` and no gcc. Concurrency is covered by explicit ordering and blocking tests
  (queue order, mark-during-commit, overlapping log pages), not by `-race`. On a machine with
  MinGW-w64, run `$env:CGO_ENABLED=1; go test -race ./internal/...`.
- **Wails desktop tests:** there is no driver for the packaged WebView2 window here. The e2e
  suite exercises the same Svelte app in Chromium against the mock. The Go integration tests
  exercise the real backend. The bridge between them (Wails bindings, events, window chrome) is
  covered only by the manual checklist below.
- **Screen readers:** see the checklist.

## Manual checklist (real desktop, packaged build)

Run `wails build` and test the resulting exe on Windows 11, once in each theme. Record the date,
the build and who ran it.

### Git

- [ ] Open a real repo with more than 1,000 changes. Status appears in about 1 s. Stage-all
      shows a busy state and does not freeze the window (git needs several seconds for 5,000
      new files, see perf.md).
- [ ] Commit, amend, discard a modified file, and discard an untracked folder with a confirm.
      Then check that a junction inside a folder being discarded is refused.
- [ ] Fetch / pull (both modes) / push against a real remote. Cancel a slow pull. Check push
      rejection and the force-with-lease confirmation.
- [ ] Edit a file in an external editor and check that the list refreshes by itself (watcher).
      Rename the repo folder while it is open and check that the watcher error is shown.
- [ ] Close and reopen a tab, and restart the app. Tabs, theme and language are restored.

### SVN

- [ ] Checkout over https with a wrong password: the sign-in dialog appears and the retry works.
      Cancel a checkout mid-way.
- [ ] Update with conflicts → Resolve. Run Cleanup after killing svn mid-update.
- [ ] Mark a subset and commit: only those paths are committed. Mark during a running commit:
      the controls are disabled or the request waits.
- [ ] Check the "items with updates" count against `svn status -u`.

### Workspace (console, explorer, projects, layouts)

Added with the `feat/workspace` branch. Decisions and known gaps are in
[nhat-ky-thay-doi.md](nhat-ky-thay-doi.md), section "Không gian làm việc".

- [ ] **Console during `svn update`:** open the console (Ctrl+Shift+Y) and update a real SVN
      working copy with many incoming files. Lines stream while the command runs (not all at the
      end), file rows are coloured by type, and the block ends with ✓ and a duration (✗ and the
      exit code on failure). The window stays responsive. A URL with `user:pass@` and any
      password never appear; `git credential` / `svn auth` commands show only their command and
      exit lines. With "Background commands" off, the automatic `svn status -u` after the update
      shows no output.
- [ ] **Console → explorer:** click a file row in the console. The explorer opens with that file
      selected and scrolled into view, also when the Files tab was hidden and when another group
      (e.g. the console) is maximized. A path that matches two files shows a toast instead of
      guessing.
- [ ] **Explorer filters:** Ctrl+3 on a Git and on an SVN repo. Check the state buttons and their
      counts, the name filter, the "File type" menu, sorting and column resizing. Close and reopen
      the app: the filters, selected folder and expanded folders of each project come back.
- [ ] **Explorer remote refresh:** on SVN, nothing contacts the server until you press Refresh
      remote (or after fetch / update / switch); then incoming files show a remote state, and
      "Changed on server" alone lists exactly them. On Git, the remote state follows the last
      fetch without network access.
- [ ] **Explorer with ~10,000 files:** open a real repo of about 10k files. The tree and table
      appear quickly, typing in the filter does not stutter, and scrolling is smooth.
- [ ] **Open from the explorer is safe:** double-click (or "Open with default app") a `.exe`, a
      `.sh`, a `.bat`/`.cmd`, a `.js`, and a file with no extension in a cloned repo. Nothing runs:
      each one is revealed in its folder with a toast explaining why. A `.png`, `.pdf` or `.txt`
      opens in its default app. A legacy `.doc` / `.xls` / `.ppt` is revealed, not opened.
- [ ] **Project navigation:** switch View ▸ Project Navigation between Tabs and List and back; no
      open project is lost. In List mode: create, rename and delete a group; drag projects between
      groups; search without diacritics; Ctrl+Shift+O switches projects as fast as tabs did.
- [ ] **10-project limit:** in List mode open 11 projects. The least recently used one closes
      (its open dot goes away, it stays in the list). Start a long pull on the oldest project
      first and check that it is not closed while it runs. A project whose folder was deleted
      shows greyed out with "Locate folder…" and "Remove from list".
- [ ] **Drag panels:** drag a panel tab to another panel's edge (split) and centre (stack as tab).
      Resize with the splitters. Restart the app: the layout is the same.
- [ ] **Presets:** View ▸ Layout ▸ Classic, SmartSVN Style and Focus on Diff each load without a
      blank area, in both themes. In Classic, History is a tab beside Diff; double-click its tab
      to maximize it.
- [ ] **Saved layouts:** Save Current Layout As… with a new name, then again with the same name
      (asks to replace). Manage Layouts…: apply, rename and delete. The radio mark follows the
      loaded layout, also after a restart.
- [ ] **View ▸ Panels:** untick a panel, rearrange the others a little, tick it again: it returns
      to its old spot (or the right edge if that spot is gone). The ✕ on a tab and Delete on a
      focused tab hide it too. Show All Panels and Reset to Default Layout work.
- [ ] **Maximize:** double-click a panel tab, then double-click again; maximize again and press
      Esc on the dock (restores) and inside a text field (does not restore). View ▸ Panels ▸
      Maximize Panel does the same. Ctrl+Shift+Y while another group is maximized shows the
      console.
- [ ] **F6 / Shift+F6** cycle focus through the panels in reading order; they do nothing while a
      dialog or the palette is open.
- [ ] **Corrupt layouts.json:** quit the app, write invalid JSON into `layouts.json` (next to
      `settings.json`), start the app. It opens in the Classic layout, shows a toast about the
      backup, and the old file is kept as `layouts.json.corrupt-<time>.bak`.

### Window and display

- [ ] At **125 %** and **150 %** Windows scaling: no clipped text in the title bar, tabs, dialogs
      or diff gutter, and the 28 px rows stay readable.
- [ ] Drag the window by the custom title bar. Double-click it to maximize and restore. Use Aero
      Snap (Win+Arrows) and drag to screen edges. Resize from all edges and corners. Check the
      minimum size.
- [ ] Move the window between monitors with different DPI; there should be no blurry text.
- [ ] Windows high-contrast theme: text stays legible, and focus rings show.

### Keyboard (in the real window)

- [ ] Alt, F10, Alt+letter, arrows and Esc in the menu bar. With WebView2, check that a lone Alt
      doesn't also trigger the system menu.
- [ ] Tab order through toolbar → sidebar → lists → commit box → diff. Every focus ring is
      visible.
- [ ] Shift+F10 / the Menu key on a file opens its context menu. Esc returns focus to the row.

### Screen readers (Narrator and NVDA)

- [ ] Repo **tab strip**: the tab is announced as "tab, n of m, selected"; arrows move between
      tabs; the tab panel is announced.
- [ ] **File lists** (virtualized `aria-activedescendant`): arrowing down announces each file
      name and status. Scroll with the mouse, then press an arrow: the active row is still
      announced (it must stay mounted). Space/Enter announce the stage result through the live
      region.
- [ ] **History list**: rows are announced with subject, author and date; paging in more rows
      doesn't reset the position.
- [ ] **Menus** (menu bar, operation buttons, theme menu, file context menu): "menu bar",
      "menu, n items" and the checked state of radio items are announced. Esc returns to the
      element that opened the menu.
- [ ] **Dialogs** (sign-in, checkout, discard confirm, About): the title and description are read
      on open, and the password field is announced as protected.
- [ ] **Toasts / errors**: operation failures are read once (alert); progress isn't re-read
      on every line.
- [ ] **Diff view**: the split/unified toggle state is announced, and changed lines have
      text/aria context, not just colour.
