# Codex review — round 2

**Overall: 6.7/10**

| Area | Score | Assessment |
|---|---:|---|
| Visual design & theme quality | **5.8/10** | **Dark: 6.3; light: 5.3.** The tree is calmer and the interface is more consistent than round 1. Light mode still feels pale and fragmented: broad white working areas, gray header strips, thin borders and small metadata compete without establishing a strong hierarchy. Neither theme yet has the finish of the benchmark apps. |
| UX & interaction | **6.5/10** | The core flow is recognizable, pull choices are explicit, and SVN terminology adapts to the repository. Important gaps remain in operation menus, history error recovery, and communicating what SVN selection and update counts mean. |
| Backend correctness & robustness | **6.4/10** | Git’s queued validation, explicit push refspecs, cancellation and path handling are thoughtful. SVN adds substantial scope but has consequential selection, deletion and diff risks; passing tests do not establish safety for the cases identified below. |
| Frontend code quality & maintainability | **6.9/10** | Shared commands, structured errors, state helpers and theme tokens improve coherence. Multiple menu implementations, asynchronous lifecycle edges and some misleading component states still make behavior harder to maintain. |
| Performance | **6.8/10** | Virtual lists, incremental history refresh and worker-based diffing are meaningful improvements. Startup, retained hidden views, large SVN selections and fallback diff work remain unmeasured on representative Windows repositories. |
| Tests & verification | **7.2/10** | Input A reports all Go packages passing and **142 frontend tests across 15 files**. Input C shows valuable integration and edge-case coverage, but no supplied evidence of desktop end-to-end, Windows race, screen-reader, visual-regression or large-repository measurements. |
| i18n & accessibility | **6.8/10** | Input B reports **zero failures among the measured combinations**, with stronger focus and keyboard foundations. Those measurements do not cover every composited component; virtualized active descendants, menus and tabs still need real assistive-technology testing. |

The screenshots use the development mock. They support judgments about appearance and layout, not live Git/SVN behavior. Scores reflect the supplied code and results; no commands or files were accessed for this review.

## Changes required to reach ≥ 8.0/10

### P0 — SVN commit scope and data safety

1. **Prevent a selected SVN directory from silently committing unrelated contents — `internal/vcs/svn/status.go:67`, `internal/vcs/svn/commit.go:59`.** When expansion hits its budget or encounters a nested repository, `expandUnversioned` leaves a directory as one entry. `Commit` then runs `svn add --depth infinity` on it. A single row in `svn-changes-light.png` can therefore represent a recursively added tree, including content the user did not inspect; a nested Git repository can be included. Reject directories containing nested `.git`/`.svn` or redirecting links, and do not recursively add a budget-collapsed directory as if it were a single file. Expand with a safe, explicit selection model or show a preview of every included path and require confirmation. Test nested repositories, junctions, empty directories and more than 5,000 files.

2. **Make SVN selection changes consistent with an in-flight commit — `internal/vcs/svn/status.go:270`, `internal/vcs/svn/commit.go:41`.** `Stage` and `Unstage` change the selection outside the write queue while `Commit` snapshots it and later deletes all keys in `sel`. A user can change the selection while a network commit is running; those later choices may be removed or fail to match what was committed. Serialize selection mutations with commit, or version the selection and remove only the exact unchanged entries committed. Disable selection controls during the operation and test mark/unmark while commit is blocked.

3. **Harden SVN discard on Windows — `internal/vcs/svn/discard.go:104`, `:156`; `internal/vcs/git/link_windows.go:18`.** SVN checks `ModeSymlink|ModeIrregular`, then uses `os.RemoveAll` after potentially lengthy revert commands. This is weaker than the explicit Windows reparse-tag handling used by Git, and the code does not recheck immediately before deletion. Share the Windows name-surrogate checks and a link-aware removal implementation, revalidate immediately before each deletion, and add Windows junction, nested-link and concurrent swap tests. The remaining outside-process check/delete race must be documented; do not describe the operation as atomic.

### P1 — Theme and visual hierarchy

4. **Redesign the working surfaces as a system — `frontend/src/app.css:22`, `:77`; `frontend/src/lib/components/Sidebar.svelte:157`; `DiffView.svelte:231`.** In `changes-light.png` and `history-light.png`, large white panes dominate while the pale blue selection, gray panel strips and compact labels have nearly equal visual weight. The welcome card is cleaner, but its gray recent section feels like a separate slab (`welcome-light.png`). Dark mode is calmer, though panel boundaries and inactive states are still subdued.

   Input B’s **0 failures** is real progress, but passing text contrast alone does not establish hierarchy or comfort. Current light `surface-0/surface-1` is **1.08:1**, border/surface-1 **1.33:1**, and selection/surface-1 **1.22:1**; these are descriptive surface ratios, not automatic WCAG failures. Use a quieter blue-gray frame, white content, a slightly warmer neutral inset and one restrained blue state color. Give navigation, panel headers and content distinct roles; reserve strong blue for the active item, focus and the main action.

   The following is a **complete proposed replacement** for every theme variable currently declared in `app.css`, including existing syntax, danger, badge and scrollbar tokens. It intentionally retains many measured text and syntax colors from Input B to limit contrast regressions while changing the surface hierarchy. It is a design starting point, **not a measured or visually validated result**.

```css
:root, [data-theme="dark"] {
  color-scheme: dark;
  --chrome: #11151b;
  --surface-0: #181d25;
  --surface-1: #1c2027;
  --surface-2: #252b35;
  --surface-3: #303846;
  --border: #343d49;
  --border-strong: #687486;
  --text: #e4e8ee;
  --text-muted: #9ba5b4;
  --accent: #7ba6f7;
  --accent-soft: #263a59;
  --added: #6cc987;
  --deleted: #f2837f;
  --modified: #dcb25b;
  --renamed: #b99cf5;
  --untracked: #9ba5b4;
  --conflict: #f2837f;
  --shadow-pop: 0 0 0 1px rgb(0 0 0 / 0.35), 0 12px 30px rgb(0 0 0 / 0.42);

  --hover: #29313d;
  --selection: #263a59;
  --selection-text: #eef2f8;
  --row-alt: #202630;
  --focus-ring: #7ba6f7;
  --button-primary: #3366d6;
  --button-primary-hover: #3d70e0;
  --button-danger: #c2383f;
  --button-danger-hover: #cf434a;
  --button-primary-text: #ffffff;
  --badge-bg: #3366d6;
  --badge-text: #ffffff;
  --chip-bg: #232831;
  --chip-border: #414b59;
  --scrollbar: #465263;

  --diff-gutter: #191e26;
  --diff-add-line: #19291f;
  --diff-del-line: #2e1d23;
  --diff-add-text: #274a31;
  --diff-del-text: #502a33;

  --syn-keyword: #c8a6ff;
  --syn-string: #a5d99e;
  --syn-number: #f0a97c;
  --syn-comment: #a7b1c0;
  --syn-function: #8cb8ff;
  --syn-type: #e6c47a;
  --syn-tag: #ff9b95;
  --syn-property: #7fd0e3;
  --syn-variable: #e4e8ee;
  --syn-punct: #a9b2bf;
}

[data-theme="light"] {
  color-scheme: light;
  --chrome: #e4e9f0;
  --surface-0: #f0f3f7;
  --surface-1: #ffffff;
  --surface-2: #f5f7fa;
  --surface-3: #e4e9f1;
  --border: #cdd5e0;
  --border-strong: #7d899a;
  --text: #1a2230;
  --text-muted: #566275;
  --accent: #2b5bd0;
  --accent-soft: #e0e9fb;
  --added: #17703a;
  --deleted: #c0303b;
  --modified: #8a5d00;
  --renamed: #7442c8;
  --untracked: #566275;
  --conflict: #b4262f;
  --shadow-pop: 0 0 0 1px rgb(26 34 48 / 0.06), 0 12px 30px rgb(26 34 48 / 0.16);

  --hover: #e9eef6;
  --selection: #e0e9fb;
  --selection-text: #1a2230;
  --row-alt: #f8f9fb;
  --focus-ring: #3a6be0;
  --button-primary: #2b5bd0;
  --button-primary-hover: #244fbb;
  --button-danger: #b92d38;
  --button-danger-hover: #a3242f;
  --button-primary-text: #ffffff;
  --badge-bg: #2b5bd0;
  --badge-text: #ffffff;
  --chip-bg: #f1f4f7;
  --chip-border: #cdd5e0;
  --scrollbar: #b9c3d1;

  --diff-gutter: #f5f7fa;
  --diff-add-line: #e6f4ea;
  --diff-del-line: #fdeced;
  --diff-add-text: #bfe5c9;
  --diff-del-text: #f7cfd1;

  --syn-keyword: #8030b8;
  --syn-string: #0f6a35;
  --syn-number: #9c4500;
  --syn-comment: #535e6f;
  --syn-function: #1f55b8;
  --syn-type: #864500;
  --syn-tag: #ae2330;
  --syn-property: #0b5f7c;
  --syn-variable: #1a2230;
  --syn-punct: #4a5566;
}
```

   **Contrast expectations:** aim for **≥4.5:1** for normal text and **≥3:1** for necessary control boundaries and focus indicators. The unchanged white-on-primary pairs are measured in Input B at **5.23:1 dark** and **5.98:1 light**, including **4.57:1** and **7.21:1** on their respective hover fills. The unchanged syntax/diff pairs meet the supplied measurements, but several have little margin: dark comment on added changed-text is **4.59:1**, and light number on deleted changed-text is **4.53:1**. Recalculate all actual pairs after applying the proposal, including opacity, badges, focus rings, selection and state overlays. The proposed changed surface combinations have **not** been measured.

   Apply the palette to components as follows:

   - **Sidebar — `Sidebar.svelte:200`:** keep the already-fixed uniform tree surface. Use `.nav:hover { background: var(--hover) }`, `.nav.on { background: var(--selection); color: var(--selection-text) }`, and indentation alone for tree depth. Give the active navigation row a 2px accent inset; keep branch indicators small.
   - **Panel headers — `LocalChanges.svelte:159`; `History.svelte:168`:** use `surface-2` for header strips and `surface-1` for content, with a single `border` separator. Increase routinely read captions to 12px; preserve 28px rows. Avoid using uppercase labels as the dominant hierarchy.
   - **Segmented control — `DiffView.svelte:236`, `:269`:** retain the existing track/active construction, but make the track `surface-2`, active segment `surface-1` with `border`, and inactive text `text-muted`. Keep the focus ring visible; increase the hit area if the row can accommodate it.
   - **Chips and status badges — `History.svelte:210`; `TabBar.svelte:109`; `FileList.svelte:253`:** keep neutral `chip-bg`/`chip-border`; reduce the number of colored outlines and use 12px labels where space allows. Replace dynamically mixed badge fills with tested semantic badge tokens or neutral fills, and keep the status letter visible.
   - **Diff — `DiffView.svelte:34`:** retain the global diff tokens and 3px change markers. Keep the gutter neutral, line fills subtle and changed-text fills stronger; test both split and unified views with real syntax, not only the mock’s numbered lines. Add textual change context or accessible labels alongside color.
   - **Welcome and dialogs — `Welcome.svelte:41`, `:68`; `CheckoutDialog.svelte:221`:** use one card surface with a quiet separator rather than a large contrasting recent-list slab. Use `border-strong` where an input boundary is needed to identify the control; keep ordinary panel dividers at `border`. Reduce the heavy dialog shadow and test both themes at 100% and 125% Windows scaling.

### P1 — Correctness and trust

5. **Show SVN update counts accurately — `internal/vcs/svn/remote.go:16`; `frontend/src/lib/i18n/messages.ts:202`.** The backend counts **out-of-date items**, while the UI says “new revisions.” Two changed files can be from one revision, and one file can span several revisions. Rename both languages to “items with updates” and update the badge tooltip, or compute an actual revision difference with clearly defined mixed-revision semantics. Test the label with one revision changing multiple files.

6. **Do not turn SVN errors into empty diff sides — `internal/vcs/svn/diff.go:153`, `:177`, `:207`.** Several errors from `svn info`, `svn list` and `svn cat` become `none` or empty content. A permission, working-copy or network failure can therefore look like an addition/deletion. Classify only known path-not-found/no-BASE cases as absent; propagate other errors and show an inline retryable diff error. Test inaccessible BASE, deleted historical paths, authentication, server failure and a genuine newly added file.

7. **Protect SVN history cache under concurrent reads — `internal/vcs/svn/log.go:50`, `:91`, `:123`.** Copying `r.log` copies map references; subsequent mutations of `lc.start` and `lc.prev` occur outside the mutex. Overlapping log requests can race or panic. Deep-copy maps while locked and publish immutable snapshots, or protect all access with a dedicated lock and define how stale page results are discarded. Add overlapping first-page/page requests to the race suite.

8. **Make watcher failure observable from the start — `internal/app/app.go:369`; `frontend/src/lib/state.svelte.ts:187`, `:193`.** A watcher can fail before `OpenRepo` returns and before `addTab` registers the repository; the frontend drops the event because `isOpen` is false. Store watcher health in backend repo state and return it on open/status, or buffer events by repo generation until registration. Test immediate startup failure and close/reopen. Also distinguish a failed linked Git directory watcher rather than silently treating all linked-watch failures as harmless (`internal/watch/watch.go:64`).

9. **Make history failure recoverable and pagination truthful — `History.svelte:54`, `:76`; `history-logic.ts:15`.** A first-page error clears the loaded history; a later-page error sets `done` but is not displayed while commits remain. Preserve existing rows with a visible stale/error banner and retry for the failed page. The first-page merge assumes that finding the same boundary commit proves the remainder of traversal is unchanged; retain the tail only when a stable history snapshot or stronger continuity check supports it, otherwise reset paging. Test rewritten and merged histories plus transient failures.

10. **Correct the auth and checkout lifecycle — `frontend/src/lib/auth.svelte.ts:15`; `CheckoutDialog.svelte:45`; `internal/vcs/svn/repo.go:70`.** A prompt for a second repository cancels the first prompt, and credentials are retained in the Go repo and passed on every network command, despite the spec’s one-time credential wording. Queue prompts across repositories, associate each with its repo instance, clear credentials on close and define whether they are one-shot or session-scoped. Explicitly disclose that CLI arguments may be visible to other local processes; use a safer supported credential mechanism where feasible. Test simultaneous prompts, close/reopen and retry failure.

### P1 — Keyboard, feedback and verification

11. **Finish keyboard behavior in every menu and virtual list — `OpsButtons.svelte:86`, `:138`; `ThemeToggle.svelte:47`; `VirtualList.svelte:29`; `TabBar.svelte:25`.** The title-bar menu has roving focus, but operation and theme menus declare `role="menu"` without equivalent arrow navigation, initial focus or focus restoration. Virtual scrolling can unmount the element referenced by `aria-activedescendant` after manual scrolling. Tabs all have `tabindex="0"` and lack arrow-key tab navigation. Reuse one menu primitive, keep the active virtual option mounted or update active focus on scroll, and implement roving tabs with associated tab panels. Verify with keyboard, Narrator and NVDA.

12. **Measure real workflows and failure cases — `frontend/src/App.svelte:46`; `line-diff-async.ts:54`; `internal/vcs/svn/status.go:212`.** Hidden tabs and visited views remain mounted; SVN selection splitting can scan selections for each changed file; small diffs and CodeMirror override fallbacks can still run on the UI thread. Measure startup, memory, scrolling, status refresh and diff latency on Windows with several open repositories, thousands of changed files, tens of thousands of commits and adversarial near-limit diffs. Add Wails desktop tests for Git and SVN commit/discard, update/auth/cancel, watcher failure and close/reopen; run race tests and visual baselines in both themes. Input A establishes passing tests, not these measurements.

### P2 — Product polish

13. **Explain virtual staging and correct Git-only copy — `frontend/src/lib/i18n/messages.ts:21`, `:205`; `menu-messages.ts:94`.** “Will commit” is a useful label, but neither `svn-changes-light.png` nor the copy explains that the selection is in memory and disappears when the repo closes. Add a short localized hint near the SVN list or commit action. Update the welcome tagline and About description to say Git **and SVN**. If packaged SVN is required for this milestone, implement and test the PATH-first bundled fallback: `internal/vcs/svn/find.go:27` currently only searches PATH.

## Top 5 things that would raise the score most

1. **Redesign and validate light mode** across real working screens, then refine dark mode using the same component rules.
2. **Make SVN commit scope and discard safe and explicit**, particularly collapsed directories, junctions and concurrent selection changes.
3. **Make displayed SVN status and diffs trustworthy**, including update counts and error handling.
4. **Complete keyboard and screen-reader behavior** for operation menus, tabs and virtualized lists.
5. **Run representative Windows desktop, race and performance verification**, including real repositories and both themes.

## Previous review disposition

The classifications refer to the nine numbered items in round 1. “Fixed” means the specific supplied-code issue is addressed; it does not imply a complete production audit.

| Round 1 item | Status | Evidence and remaining work |
|---|---|---|
| 1. Remote-operation lifecycle | **Partly** | `OpsTracker` reserves synchronously, buffers early events and tracks generations; backend enforces one operation per repo. Buffer expiry and full desktop lifecycle remain unverified. |
| 2. Status and diff freshness | **Fixed** | `Refresher` reruns dirty loads, stale/error state is visible, discard is gated, and local diff generations advance on selection changes. |
| 3. Discard safety | **Partly** | Cancel-first focus, path lists, untracked warning and Git junction checks are present. External-process races remain, and the new SVN path needs the hardening above. |
| 4. Theme system | **Partly** | Token coverage and measured contrast improved; tree stripes are removed. The visual hierarchy and light-theme polish remain below the stated product goal. |
| 5. Focus and keyboard | **Partly** | Modal traps, file-list active descendants, menu-bar focus and keyboard splitters exist. Operation/theme menus, tabs and virtualized focus still need completion and assistive-technology verification. |
| 6. Pull controls and feedback | **Fixed** | Pull menu labels say “now,” mode has one reactive source, and force confirmation includes branch/upstream with safe initial focus. |
| 7. History and large diffs | **Partly** | Ref-specific refresh, first-page reload, worker diffing and bounded fallback are implemented. History continuity and representative performance remain unproven. |
| 8. Backend operation boundaries | **Partly** | Git unstage/pull/push decisions run in queued jobs; queue closure and watcher error reporting have tests. Early watcher failures and SVN concurrency remain. |
| 9. Verification and localization | **Partly** | Structured error codes, live regions, sticky detailed errors and settings read-only recovery are present. Desktop, visual, accessibility and representative performance verification are not supplied. |

**Score delta: 6.1 → 6.7 (+0.6).** The increase credits substantial reliability, contrast and interaction work. The visual result remains the main constraint, and SVN is now in scope with new correctness and safety obligations.