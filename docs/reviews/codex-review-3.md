# Codex review — round 3

**Overall: 7.0/10**

| Area | Score | Assessment |
|---|---:|---|
| Visual design & theme quality | **5.9** | **Dark: 6.4; light: 5.4.** The tree is calmer and the welcome screen is clean. The working screens still feel flat and assembled from similarly weighted strips: light mode’s large white fields, blue-gray frame and small metadata are tiring over a long session. Dark mode is more comfortable but lacks depth and distinction between panels. Neither has the visual refinement of the benchmark apps. |
| UX & interaction | **6.8** | The principal Git and SVN flows are recognizable, and SVN’s temporary selection is now explained. Keyboard support and error recovery have improved. Busy states, diff failure presentation and selection semantics still need work before the app feels dependable during daily use. |
| Backend correctness & robustness | **7.1** | Queueing, explicit push refspecs, bounded SVN selection and Windows junction handling are substantial improvements, backed by real CLI integration tests. Some failure classification, lifecycle and external-process boundaries remain unsafe or unproven. |
| Frontend code quality & maintainability | **7.0** | Shared tokens, structured errors, typed helpers and testable state machines are good foundations. Several independent busy states and menu implementations make consistency harder, and some asynchronous operations outlive their originating repo instance. |
| Performance | **7.8** | The supplied Windows benchmarks demonstrate useful scalability: 5,000-file and 10,000-commit lists scroll near 57 fps, and the SVN selection regression was fixed. Stage-all takes 5.7 seconds, near-limit diffs and packaged WebView2 are unmeasured, and synchronous diff fallbacks can still block the UI. |
| Tests & verification | **7.8** | Go integration tests use real Git and SVN; 189 frontend tests and 36 mock-browser E2E checks pass. Visual baselines, contrast checks and representative benchmarks are valuable additions. Packaged desktop flows, race detector, real screen readers and several failure cases remain unchecked. |
| i18n & accessibility | **7.1** | Dictionary parity, Vietnamese-layout shortcut tests, dialog trapping and roving tabs are meaningful progress. Input B reports **zero failures in 147 token pairs per theme**, but composited states are excluded; file status is hidden from assistive technology and desktop screen-reader verification is still pending. |

The screenshots and browser E2E use the dev mock. The backend tests use real CLI binaries, but neither establishes that the packaged Wails bridge, window chrome and real-repository flows work together. Scores use only the supplied inputs; they do not assume missing verification passed. The excluded roadmap features were not penalized.

## Changes required to reach ≥ 8.0/10

### P0 — Protect trust and user data

1. **P0 · SVN selection during status refresh — `internal/vcs/svn/status.go:249`, `:282`; `internal/vcs/svn/commit.go:43`.** `Status` calls `splitSelection`, which deletes selection keys based on a status snapshot, without taking `selLock`. A status request can overlap a commit’s `svn add`/`delete` and observe a transient state, or an older status can arrive after a selection change. It can then remove a valid mark despite the commit/Stage lock. **Fix:** do not mutate `r.selected` from an unversioned status snapshot. Associate snapshots and selection changes with a generation, and prune only if both the repo state and selection generation are still current, or serialize the relevant status/prune operation with mutation. Add a blocked status → mark and blocked commit → status integration test, including a post-commit selection check.

2. **P0 · Discard changes after confirmation — `frontend/src/lib/views/LocalChanges.svelte:148`; `internal/vcs/git/status.go:177`; `internal/vcs/svn/discard.go:86`.** The frontend checks `unsure` **before** awaiting confirmation, then discards the captured paths without checking again. The backend revalidates untracked paths, but a tracked file can change externally while the confirmation is open; `git restore` or `svn revert` then discards newer edits too. **Fix:** capture a fresh status and file identity/content fingerprint for the confirmation, recheck after confirmation and immediately before mutation, and abort with a clear “changed since confirmation; review again” error when it differs. Revalidate all selected tracked and untracked paths in the backend queue. Document that path-based checks still cannot make deletion atomic against external processes; test a file modified while the dialog is open.

3. **P0 · SVN commit scope for selected directories — `internal/vcs/svn/commit.go:148`.** The earlier unversioned-directory fix is real, but `commitTargets` also adds **every versioned changed descendant** of a selected directory (`strings.HasPrefix(p, c.Path+"/")`). A directory property change or scheduled directory operation can therefore include descendant changes that appear as separate, unselected rows. **Fix:** construct targets from the exact current selected rows plus strictly required structural parents and rename partners; if SVN requires a larger scope for a particular directory operation, show the complete effective target list and require explicit confirmation, or reject it. Add an integration test selecting a changed directory while leaving a modified child unselected, and verify the actual committed revision.

### P1 — Redesign the theme as a product system

4. **P1 · Visual hierarchy and light-mode comfort — `frontend/src/app.css:26`, `:88`; `frontend/src/lib/components/Sidebar.svelte:158`; `frontend/src/lib/views/History.svelte:132`.** In `changes-light.png` and `history-light.png`, the broad white editor and lists, gray header bands and blue selection all have similar visual importance. The frame is noticeably blue-gray while content is stark white; the result is cold and fragmented rather than calm. The screenshot’s controls and metadata also look small relative to the large unused panes. `welcome-light.png` is cleaner, but its card and icon tiles feel detached from the working interface. In dark mode, `changes-dark.png` has the opposite problem: chrome, sidebar and content are so close that pane roles are indistinct.

   Input B’s current **zero failures** is valuable, but it measures text tokens rather than design quality or all actual composited states. Current light selection/content is **1.25:1**, and dark selection/content is **1.37:1**: these are descriptive surface relationships, not WCAG failures.

   **Exact starting palette:** use a neutral graphite dark theme and a soft, slightly warm paper light theme. Keep the frame quieter than content; use one blue for navigation and focus, neutral hover, a distinct selected row, and restrained red/green only for change meaning. This is a complete replacement for the variables in the two theme blocks, including semantic badge fills and both shadows. It intentionally retains the measured text, syntax, button and diff pairs wherever possible.

```css
:root, [data-theme="dark"] {
  color-scheme: dark;

  --chrome: #0f1216;
  --surface-0: #15191e;
  --surface-1: #1b1f25;
  --surface-2: #20252c;
  --surface-3: #2a3039;
  --border: #2e353f;
  --border-strong: #687486;
  --text: #e4e8ee;
  --text-muted: #9ba5b4;
  --accent: #7ba6f7;
  --accent-soft: #233656;

  --added: #6cc987;
  --deleted: #f58b86;
  --modified: #dcb25b;
  --renamed: #b99cf5;
  --untracked: #9ba5b4;
  --conflict: #f58b86;
  --added-bg: #1c3125;
  --deleted-bg: #3a2228;
  --modified-bg: #352c18;
  --renamed-bg: #2e2643;
  --untracked-bg: #272c34;
  --conflict-bg: #3a2228;

  --shadow-pop: 0 0 0 1px rgb(0 0 0 / 0.3), 0 8px 24px rgb(0 0 0 / 0.36);
  --shadow-dialog: 0 0 0 1px rgb(0 0 0 / 0.3), 0 16px 40px rgb(0 0 0 / 0.4);

  --hover: #252b33;
  --selection: #233656;
  --selection-text: #eef2f8;
  --row-alt: #1e2229;
  --focus-ring: #7ba6f7;
  --button-primary: #3366d6;
  --button-primary-hover: #3d70e0;
  --button-danger: #c2383f;
  --button-danger-hover: #cf434a;
  --button-primary-text: #ffffff;
  --badge-bg: #3366d6;
  --badge-text: #ffffff;
  --chip-bg: #232830;
  --chip-border: #3a424e;
  --scrollbar: #3d4655;

  --diff-gutter: #181c21;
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

  --chrome: #e9ebee;
  --surface-0: #f2f3f5;
  --surface-1: #ffffff;
  --surface-2: #f7f7f6;
  --surface-3: #e9edf2;
  --border: #d4d9e0;
  --border-strong: #7d899a;
  --text: #1a2230;
  --text-muted: #566275;
  --accent: #2b5bd0;
  --accent-soft: #e0e9fb;

  --added: #17703a;
  --deleted: #b42a35;
  --modified: #8a5d00;
  --renamed: #7442c8;
  --untracked: #566275;
  --conflict: #b4262f;
  --added-bg: #e1f2e6;
  --deleted-bg: #fbe4e6;
  --modified-bg: #f7ecd2;
  --renamed-bg: #efe6fb;
  --untracked-bg: #eceff3;
  --conflict-bg: #fbe4e6;

  --shadow-pop: 0 0 0 1px rgb(26 34 48 / 0.04), 0 6px 20px rgb(26 34 48 / 0.12);
  --shadow-dialog: 0 0 0 1px rgb(26 34 48 / 0.04), 0 12px 32px rgb(26 34 48 / 0.16);

  --hover: #edf0f4;
  --selection: #dce7fb;
  --selection-text: #1a2230;
  --row-alt: #f8f9fb;
  --focus-ring: #2b5bd0;
  --button-primary: #2b5bd0;
  --button-primary-hover: #244fbb;
  --button-danger: #b92d38;
  --button-danger-hover: #a3242f;
  --button-primary-text: #ffffff;
  --badge-bg: #2b5bd0;
  --badge-text: #ffffff;
  --chip-bg: #f1f4f7;
  --chip-border: #cfd6df;
  --scrollbar: #bcc5d1;

  --diff-gutter: #f5f7f9;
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

   **Contrast expectations:** unchanged pairs have the supplied measurements: primary text on button **5.23:1 dark / 5.98:1 light**, focus on selection **4.98:1 / 4.81:1**, and muted text on selection **4.87:1 / 4.96:1**. The changed light surfaces are a proposed starting point, **not measured results**. Require at least **4.5:1** for normal text and **3:1** for necessary control boundaries and focus; rerun the browser contrast suite and add actual composited states. Current syntax margins are narrow: dark comment on added changed text is **4.59:1**, light number on deleted changed text **4.53:1**. Do not assume either remains safe after changing diff fills.

   Palette changes alone will not deliver an 8.0. Apply these component rules and review screenshots together:

   - **Sidebar — `Sidebar.svelte:203`:** keep one uniform `surface-0`; no depth-based shading. Keep indentation, `.nav:hover { background: var(--hover) }`, `.nav.on { background: var(--selection); color: var(--selection-text); box-shadow: inset 2px 0 var(--accent) }`. Reduce the visual weight of section counts and show the current branch with one indicator.
   - **Working panes — `app.css:287`; `LocalChanges.svelte:172`; `History.svelte:132`:** use `surface-1` for content, `surface-2` only for compact headers, and a single `border` separator. Keep 28px rows but make ordinary metadata at least 12px; allow headers 32px where this improves breathing room. Make selected rows and focused rows visibly distinct without adding blue to every control.
   - **Diff — `DiffView.svelte:34`, `:231`:** retain the neutral `diff-gutter`, subtle line fills, stronger changed-text fills and 3px markers. Increase the collapsed-lines label from 11px to 12px. Add explicit old/new labels and text-accessible change context; review real source files in both split and unified modes.
   - **Segmented controls — `DiffView.svelte:236`, `:269`:** use `surface-3` for the track and `surface-1` plus `border` for the active segment. Increase the 20px button height to at least 26px and the track to 30px; retain the focus ring.
   - **Chips and file actions — `History.svelte:210`; `TabBar.svelte:156`; `FileList.svelte:327`:** use neutral `chip-bg`/`chip-border`, with semantic color on the icon or letter only. Keep status letters and make row action text 12px; selected-row actions should have a consistent, visible affordance.
   - **Welcome and dialogs — `Welcome.svelte:41`; `CheckoutDialog.svelte:97`; `SignInDialog.svelte:46`:** use the same card surface and border language as working panes. Replace hard-coded modal scrims with theme-specific scrim tokens and check their composited result; increase the checkout hint from 11px to 12px. Review 100%, 125% and 150% Windows scaling.

### P1 — Interaction, correctness and verification

5. **P1 · Make stage operations visibly busy and prevent overlap — `frontend/src/lib/views/LocalChanges.svelte:108`, `:228`; `frontend/src/lib/commands.ts:158`.** The benchmark shows **5.7 s median** for staging 5,000 files. `busy` disables header actions, but the file-list primary action is disabled only for `committing`; the command-registry path has no shared staging reservation. Users can trigger duplicate or conflicting actions while the list appears idle. **Fix:** maintain one per-repo mutation state shared by toolbar, menus, shortcuts and rows; disable relevant controls synchronously and show “Staging…” with an indeterminate indicator until refresh finishes. Test repeated clicks and keyboard actions against a delayed backend.

6. **P1 · Make diff errors and incomplete comparisons explicit — `frontend/src/lib/views/LocalChanges.svelte:87`; `frontend/src/lib/views/CommitDetail.svelte:63`; `internal/vcs/git/diff.go:99`, `:138`.** On failure, the views set `diff = null`, show a toast and then display “Select a file,” although a file remains selected. Git also treats **every exit code 128** from `cat-file` as an absent object, so corruption or an invalid object can appear as an addition/deletion. **Fix:** show a persistent inline error with Retry for the selected file; distinguish verified absent paths from command failures using explicit tree/index lookups and propagate other failures. Test a missing path, corrupt/missing object and failed filter separately.

7. **P1 · Finish SVN credential and instance lifecycle — `frontend/src/lib/auth.svelte.ts:21`; `internal/vcs/svn/repo.go:88`, `:95`; `internal/app/app.go:706`.** FIFO prompting is fixed and SVN ≥1.10 uses stdin, but `submitSignIn` can complete after a tab is closed and reopened with the same ID; the backend call is keyed only by ID, so it can set credentials on the new instance. SVN 1.8/1.9 still receives `--password` in process arguments, and the UI discloses session retention but not that fallback. **Fix:** bind prompts and credential submission to a backend repo generation, reject stale submissions, and clear credentials on close. Prefer requiring SVN ≥1.10 for prompted passwords or explicitly disclose the older-client exposure before use. Test delayed submission across close/reopen and checkout retry.

8. **P1 · Correct watcher health for linked Git directories — `internal/watch/watch.go:64`; `frontend/src/lib/state.svelte.ts:136`.** Early root-watcher errors are now stored and replayed, but **all** failures starting linked Git-directory watchers are silently skipped, including permission failures. `watchStatus` errors are also swallowed. A worktree can appear healthy while ref changes are not observed. **Fix:** report degraded watcher health separately for missing versus inaccessible linked directories, surface it persistently with manual refresh guidance, and test linked-worktree permission/startup failures and close/reopen generations.

9. **P1 · Fix accessible file status and menu focus — `frontend/src/lib/components/FileList.svelte:261`; `frontend/src/lib/a11y/menu.ts:77`; `frontend/src/lib/views/History.svelte:98`.** The visible status badge is `aria-hidden`, and the option has no status label: a screen reader can hear a filename without “modified,” “untracked” or “conflicted.” Popup menus close on Tab while their focused item is being removed; natural focus movement therefore needs real-browser verification. History IDs use only repo ID length plus hash, allowing duplicate IDs for equal-length repo IDs with the same commit. **Fix:** give each file option a localized accessible name containing full path, status and rename source; use repo-specific stable IDs for history; explicitly move Tab/Shift+Tab to the correct adjacent control after popup close. Test actual DOM focus and Narrator/NVDA announcements.

10. **P1 · Bound diff work and disclose fallback — `frontend/src/lib/components/line-diff-async.ts:54`, `:97`; `frontend/src/lib/components/DiffView.svelte:201`.** Small diffs can run synchronously with a 100ms budget, `cachedOverride` can call `fastDiff` with a 300ms budget, and the coarse result flag is never surfaced. The measured 5,000-line opens include main-thread tasks up to **64 ms**; near-2MB adversarial input was not measured. **Fix:** keep computation off the UI thread, make synchronous override fallback cheap and bounded, and show a localized “simplified diff” notice when `coarse` is true. Benchmark near-limit repetitive and wholly different files in packaged WebView2.

11. **P1 · Verify the actual Windows product — `docs/verification.md` manual checklist; `main.go:30`.** The **36 passing E2E checks** exercise Chromium and a mock; visual baselines are explicitly unapproved. The supplied checklist remains unchecked, and no race detector run is available. **Fix:** record a packaged-build run covering real Git and SVN commit/discard, progress/cancel, checkout/auth, update/conflict/resolve, watcher failure and close/reopen; test window drag, snap and mixed DPI at 125%/150%. Run `go test -race` on a Windows machine with a C toolchain, and record Narrator/NVDA results. Approve new screenshot baselines only after design review.

### P2 — Polish and resilience

12. **P2 · Avoid stale or misleading session feedback — `frontend/src/lib/state.svelte.ts:273`; `frontend/src/lib/toast.svelte.ts:23`; `frontend/src/lib/views/CommitBox.svelte:56`.** An SVN update-check toast can be emitted after its tab closes; sticky errors can still be evicted when the stack is full; a commit completion can update state after a tab instance has gone away. **Fix:** associate async completions with repo generations, suppress stale notifications, retain consequential failures in an activity/error history, and test close/reopen during a pending commit or refresh.

13. **P2 · Confirm packaged SVN and configuration behavior — `internal/vcs/svn/find.go:41`; `internal/settings/settings.go:64`.** PATH, installed locations and a bundled fallback are searched, but the inputs do not establish that the release actually includes the portable SVN binary required by the spec. Corrupt-settings recovery also removes the existing `.bak` before creating a new one. **Fix:** verify the installer contains a licensed, working portable SVN and test a clean Windows machine without SVN on PATH; preserve prior backups using unique names and surface save failures to the user.

## Top 5 things that would raise the score most

1. **Redesign the light working screens**, then refine dark mode using the same hierarchy, controls and component rules; validate with real content and Windows scaling.
2. **Make SVN selection and effective commit scope exact**, including directory changes and concurrent refreshes.
3. **Revalidate destructive actions and make diff failures unmistakable**, so the user can trust what will be discarded and what is being compared.
4. **Unify per-repo busy states and lifecycle handling**, especially long stage operations and close/reopen during authentication or commits.
5. **Verify the packaged Windows application**, including real repositories, race detection, Narrator/NVDA and approved visual baselines.

## Previous review disposition

“Fixed” means the supplied implementation and tests address the specific finding; it is not a claim of complete production verification.

### Round 2

| Item | Status | Evidence and remaining work |
|---|---|---|
| 1. SVN unversioned directory commit scope | **Partly** | Unsafe and over-budget directories are refused; adds use `--depth empty`, with relevant tests. Separately, versioned directory descendants can still be included by `commitTargets`. |
| 2. SVN selection during commit | **Partly** | `selLock`, versioned entries and commit-time UI disabling address mark/unmark during commit. `Status` can still prune selection outside that lock using a stale snapshot. |
| 3. SVN discard on Windows | **Partly** | Shared reparse-point checks, link-aware removal, immediate rechecks and junction tests are present. The documented external-process race remains. |
| 4. Theme and hierarchy | **Partly** | Uniform tree, semantic fills and measured contrast are better. The light working screens still lack a convincing hierarchy and visual polish. |
| 5. SVN update counts | **Fixed** | Both languages say “items with updates”; tests cover multiple items per revision. |
| 6. SVN diff errors | **Partly** | Known absent codes are separated from other errors and tests cover propagation. The frontend still replaces a selected diff failure with the generic empty state, without inline retry. |
| 7. SVN history cache concurrency | **Partly** | Maps are cloned under lock and generation-checked on publish; overlapping-log tests exist. A race-detector run remains outstanding. |
| 8. Watcher startup failure | **Partly** | Stored health, early-event buffering and generation tests address root-watcher startup. Linked Git-directory failures remain silently skipped. |
| 9. History failure and pagination | **Partly** | Stale rows, retry controls, generation checks and stronger continuity tests are present. Offset paging across externally changing history still needs real-workflow verification. |
| 10. Auth and checkout lifecycle | **Partly** | Prompts are queued, session retention is disclosed, credentials are cleared on close and newer SVN uses stdin. Stale submissions across repo instances and older-client argument exposure remain. |
| 11. Menus, virtual lists and tabs | **Partly** | Shared popup behavior, pinned active options and roving tabs are implemented and browser-tested. File status announcements, Tab-out behavior and real screen-reader testing remain. |
| 12. Performance and verification | **Partly** | Representative backend and mock-frontend measurements, visual baselines and 36 browser E2E checks are supplied; SVN selection scaling was fixed. Packaged WebView2, near-limit diffs, real watcher storms and `-race` remain unmeasured. |
| 13. Virtual staging copy and SVN discovery | **Partly** | The in-memory selection hint, Git-and-SVN copy and PATH-first fallback are present. Actual portable SVN packaging is not established. |

### Round 1

| Item | Status | Evidence and remaining work |
|---|---|---|
| 1. Remote-operation lifecycle | **Partly** | Reservation, buffering and close/reopen tests exist; desktop lifecycle verification and bounded-buffer edge cases remain. |
| 2. Status and diff freshness | **Partly** | Dirty reloads and selection generations address the reported race. Diff failures still lack an inline state, and SVN selection pruning has a separate concurrency issue. |
| 3. Discard safety | **Partly** | Cancel-first focus, path warnings, revalidation and junction tests are present. Changes made after confirmation and the documented filesystem race remain. |
| 4. Theme system | **Partly** | Broad token coverage and measured text contrast are in place; visual quality remains the main limitation. |
| 5. Focus and keyboard | **Partly** | Modal traps, active descendants, keyboard splitters, popup menus and tabs are implemented. Real assistive-technology validation and file-status naming remain. |
| 6. Pull controls and feedback | **Fixed** | Pull actions explicitly say they run now, share a preference, and force push has a cancel-first confirmation with target detail. |
| 7. History and large diffs | **Partly** | Ref-specific refresh, worker diffing, bounded fallback and representative benchmarks are present. Near-limit and packaged desktop cases remain. |
| 8. Backend operation boundaries | **Partly** | Git read–validate–write sequences and queue closure have tests; watcher degradation and SVN selection interactions remain. |
| 9. Verification and localization | **Partly** | Structured errors, dictionary parity, live regions, settings recovery, contrast and browser E2E are present. Packaged desktop and screen-reader checks are outstanding. |

**Score delta: 6.1 → 6.7 → 7.0** (**+0.3** since round 2). The increase credits the SVN hardening, measured performance and expanded verification. The light theme and unresolved trust issues keep the overall score below 8.0.