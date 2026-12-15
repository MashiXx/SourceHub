# Codex review — round 1

**Overall: 6.1/10**

| Area | Score | Assessment |
|---|---:|---|
| Visual design & theme | **5.1/10** | **Dark: 5.8; light: 4.4.** The layout is recognizable and the welcome screen is tidy, but the working screens feel assembled from controls rather than designed as a coherent product. Light mode’s depth-based tree stripes, washed-out surfaces and tiny secondary text make it especially tiring. The screenshots do not yet approach the refinement of the named benchmark apps. |
| UX & interaction | **5.8/10** | The central commit workflow, split diff, tabs and operation controls are present. Duplicate navigation, hidden row actions, surprising pull-mode behavior and silent refresh failures weaken confidence in daily use. |
| Backend correctness & robustness | **6.8/10** | Literal NUL-separated pathspecs, explicit push refspecs, cancellation and tests for nested repositories are strong choices. A real operation-event race and stale-status behavior can leave the UI misleading; several filesystem and concurrency boundaries need hardening. |
| Frontend code quality & maintainability | **6.2/10** | Components, typed API wrappers and a shared command registry provide a useful structure. Async lifecycle handling, duplicated interaction patterns and hard-coded component colors undermine that foundation. |
| Performance | **6.2/10** | Paged history, virtualized lists, lazy diffs and a size limit are sensible. Full history reloads on every repository change, retained views in every tab and worst-case diff work remain unmeasured risks. |
| Tests & verification | **7.1/10** | The supplied results show passing Go packages, 71 frontend tests and a clean Svelte check. Test names cover many meaningful Git edge cases, but there is no evidence of end-to-end desktop, visual, accessibility, race or representative large-repository testing. |
| i18n & accessibility | **5.4/10** | Dictionary parity, plural handling and Vietnamese keyboard-layout tests are good. Several measured text combinations fail 4.5:1, and dialogs, virtual lists, menus and splitters need more complete keyboard and assistive-technology behavior. |

The scores are based on the supplied code, test results and screenshots. The screenshots use the development mock, so they establish appearance and layout, not correctness against a live repository. No performance or accessibility audit results were supplied.

## Changes required to reach ≥ 8.0/10

### P0 — Reliability and data safety

1. **Remote-operation lifecycle — `frontend/src/lib/state.svelte.ts:121`, `:156`; `internal/app/ops.go:75`.** The comment says an early completion is handled, but `op:done` can arrive before `startOp()` receives the ID; the handler then has no matching operation to clear, and line 161 installs a permanently busy operation. Two starts can also pass `if (ui.ops[id])` before either returns. Reserve a per-repo pending state synchronously, buffer early events by operation ID or use a start/subscribe handshake, and enforce one active remote operation per repo in the backend. Test immediate success, immediate failure, double-click, cancellation, and close/reopen with late events.

2. **Freshness of status and diff — `frontend/src/lib/state.svelte.ts:30`; `frontend/src/lib/views/LocalChanges.svelte:49`.** A change notification during an in-flight status request is coalesced without scheduling another request, so an older response can remain visible. Status errors only reach `console.warn`, leaving the screen loading indefinitely or showing stale data. Separately, clearing selection does not increment `seq`, so an earlier diff response can repopulate a deselected view. Use a dirty flag and rerun status after the current request; show a persistent error and retry action, mark existing data stale, and disable destructive actions when freshness is unknown. Increment the diff generation on every selection change, including clearing it.

3. **Discard safety — `internal/vcs/git/status.go:114`, `:235`; `frontend/src/lib/components/Dialogs.svelte:31`.** The backend checks lexical paths and fresh untracked status, but external processes can change files between verification and `RemoveAll`; intermediate symlink or Windows junction behavior is not proven safe. Also, the last dialog option receives autofocus, which is the destructive confirmation in `confirm()`. Default destructive dialogs to **Cancel**, show the affected paths and explicitly say untracked files will be deleted. Reject traversal through reparse points/symlinked ancestors, minimize the check/delete window, and add Windows junction, symlink-swap and concurrent external-change tests. Do not claim deletion is atomic against outside processes.

### P1 — Theme and visual hierarchy

4. **Replace the theme system — `frontend/src/app.css:7`; `frontend/src/lib/components/DiffView.svelte:242`.** In `changes-light.png` and `history-light.png`, the gray tree bands compete with the content, while the selected rows, panels and large white diff area have weak hierarchy. Input B measures light muted text at **4.39:1 on surface-0**, **4.23:1 on surface-2** and **3.83:1 on surface-3**; dark muted text falls to **4.05:1 on surface-3**. Dark deleted and renamed text also fall below 4.5:1 on several surfaces.

   Use cool neutral surfaces, a restrained blue for navigation and focus, and distinct semantic fills for diff changes. Surfaces establish location; borders separate panels; hover and selection are separate states; primary text stays dark or light enough to read without relying on saturation. Start with this complete replacement for the existing theme variables and the additional state tokens:

```css
:root, [data-theme="dark"] {
  color-scheme: dark;
  --surface-0: #171b22;
  --surface-1: #202630;
  --surface-2: #29313d;
  --surface-3: #343e4c;
  --border: #485463;
  --text: #f1f4f8;
  --text-muted: #c4cdd8;
  --accent: #9dc3ff;
  --accent-soft: #293d59;
  --added: #9ce2ae;
  --deleted: #ffb4ae;
  --modified: #f5d18a;
  --renamed: #d3baff;
  --untracked: #c4cdd8;
  --conflict: #ffb4ae;
  --shadow-pop: 0 12px 32px rgb(0 0 0 / 0.38);

  --hover: #303b4a;
  --selection: #293d59;
  --selection-text: #f1f4f8;
  --row-alt: #202630;
  --focus-ring: #9dc3ff;
  --button-primary: #245fc9;
  --button-primary-text: #ffffff;
  --diff-add-line: #243c32;
  --diff-del-line: #482e34;
  --diff-add-text: #365c46;
  --diff-del-text: #6a3a42;
  --diff-gutter: #1b212a;
}

[data-theme="light"] {
  color-scheme: light;
  --surface-0: #eef1f5;
  --surface-1: #ffffff;
  --surface-2: #f3f5f8;
  --surface-3: #e3e8ef;
  --border: #c4ccd7;
  --text: #17212f;
  --text-muted: #48586c;
  --accent: #174fb5;
  --accent-soft: #e2ecfc;
  --added: #176235;
  --deleted: #a12332;
  --modified: #765000;
  --renamed: #6038a3;
  --untracked: #48586c;
  --conflict: #a12332;
  --shadow-pop: 0 12px 32px rgb(27 39 55 / 0.16);

  --hover: #e9eef5;
  --selection: #e2ecfc;
  --selection-text: #17212f;
  --row-alt: #f8f9fb;
  --focus-ring: #174fb5;
  --button-primary: #174fb5;
  --button-primary-text: #ffffff;
  --diff-add-line: #e5f5e9;
  --diff-del-line: #fce9e8;
  --diff-add-text: #bde8c8;
  --diff-del-text: #f5c3c0;
  --diff-gutter: #f3f5f8;
}
```

   These are **proposed values, not measured results**. Expected targets are at least 4.5:1 for normal text and 3:1 for essential control boundaries and focus indicators. In particular, verify muted and semantic text on every actual hover, selected, badge and diff background; syntax colors and composited opacity need separate checks. The light accent is deliberately darker, while dark mode separates light accent text from a darker primary-button fill so white button labels remain legible.

   Apply the tokens consistently:

   - **Sidebar — `Sidebar.svelte:102`, `:238`:** remove `--shade` and the depth-based `color-mix`; use a uniform sidebar surface, indentation for hierarchy, `var(--hover)` on hover and `var(--selection)` for the active navigation item. Keep the current-branch icon and dot, but do not shade every subtree.
   - **Controls — `AppBar.svelte:132`, `DiffView.svelte:210`:** use `surface-2` for the track, `surface-1` plus a subtle border for the active segment, and a visible focus ring. Remove the two competing treatments of the same view state; retain the sidebar navigation and turn the toolbar space into operation controls.
   - **Buttons and chips — `Welcome.svelte:49`, `CommitBox.svelte:104`, `History.svelte:116`, `TabBar.svelte:87`:** use `--button-primary` and `--button-primary-text` for primary actions. Reduce chip saturation and padding; use semantic text on a neutral or lightly tinted background, and replace hard-coded Git badge colors with theme tokens. Do not put white text on the dark theme’s light `--accent`.
   - **Diff — `DiffView.svelte:34`, `:242`:** move all diff backgrounds to the global tokens above and remove local overrides. Use `--diff-gutter`, retain clear add/delete gutter markers, and test syntax colors on both line and changed-text fills. Keep labels or markers in addition to red and green.
   - **Density — `app.css:74`, `History.svelte:128`:** retain 28px data rows, but increase routinely read metadata and toolbar captions from 11px to 12px where space permits. Use 11px uppercase only for section labels, and reserve stronger weights for the selected item and main content.

5. **Focus and keyboard interaction — `Dialogs.svelte:13`; `AboutDialog.svelte:45`; `FileList.svelte:158`; `SplitPane.svelte:49`; `MenuDropdown.svelte:46`.** Dialogs declare `aria-modal` but do not trap focus or restore it; the file list has a focused container without `aria-activedescendant`, and its primary buttons are removed from tab order. The splitter is pointer-only, while menu highlighting is managed visually without corresponding DOM focus. Implement a reusable modal focus trap and restoration, a named listbox with active descendant and keyboard-accessible context actions, roving menu focus, and a focusable `role="separator"` with arrow-key resizing and value attributes. Add a 2px `:focus-visible` ring using `--focus-ring`, including CodeMirror; do not suppress its outline without a replacement. Test with keyboard and Windows screen readers.

6. **Pull controls and operation feedback — `OpsButtons.svelte:13`, `:30`; `OpProgress.svelte:32`; `state.svelte.ts:87`.** Selecting a pull mode immediately starts a pull, although the checkmark makes it look like a preference; each mounted repo also caches its own copy while the command registry reads global storage. Make the menu choices explicit actions, such as “Pull with merge now” and “Pull with rebase now,” or make them settings that do not execute; use one reactive source of truth. Display target branch and upstream before force push, and keep its confirmation cancel-focused. On tab close, clear operation state only after reconciling cancellation and ignore late events from the old repo instance.

7. **History refresh and large-repository behavior — `History.svelte:32`, `:87`; `line-diff.ts:8`.** Every repository change reloads all previously loaded history, even for a working-tree edit; as users scroll, this can become increasingly expensive. Myers trace storage grows quadratically with edit distance up to 4,000, and diff computation runs on the UI thread. Separate status changes from ref/history changes, cap refresh work and preserve the visible anchor. Put large diff computation in a worker with a time/memory budget and a coarse fallback. Measure startup, scrolling, refresh and diff latency on Windows with thousands of changed files, tens of thousands of commits and near-limit adversarial diffs before claiming the performance goal is met.

8. **Backend operation boundaries — `internal/vcs/git/status.go:38`; `internal/vcs/git/remote.go:51`; `internal/execx/queue.go:82`; `internal/app/app.go:124`.** Unstage and push perform several reads before entering the write queue, so another queued mutation can invalidate their decisions. Queue the entire read–validate–mutate sequence and revalidate the target immediately before mutation. Make queue close/enqueue behavior deterministic under concurrency, and surface watcher startup or runtime failure so the user knows auto-refresh is unavailable. Add race tests for these cases. The existing literal-path and force-with-lease tests remain valuable but do not prove these interleavings safe.

9. **Verification and localization — `frontend/src/lib/i18n/index.svelte.ts:66`; `internal/settings/settings.go:62`; `frontend/src/lib/components/Toasts.svelte:9`.** Translating backend errors by matching Vietnamese strings is brittle, and error toasts are neither announced nor guaranteed to remain available. Return stable error codes with structured parameters, retain raw Git output as detail, and give errors an accessible live region plus persistent dismissal for consequential failures. Preserve a corrupt settings backup if renaming fails instead of silently proceeding toward overwrite. Add desktop integration tests for commit, discard, progress/cancel and failure recovery; add screenshot baselines for both themes and automated contrast and keyboard checks. Input A’s passing tests are a good baseline, not evidence that these flows have been verified end to end.

## Top 5 things that would raise the score most

1. **Redesign and validate light mode**, then apply the same coherent component system to dark mode.
2. **Fix operation and refresh races** so the visible state can be trusted after every Git action.
3. **Make destructive actions safer**, with cancel-first focus, clear affected paths and Windows filesystem tests.
4. **Complete keyboard and screen-reader interaction**, especially dialogs, lists, menus and splitters.
5. **Measure and improve large-repository behavior** using realistic Windows workloads and end-to-end tests.