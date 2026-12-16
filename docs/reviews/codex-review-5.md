# Codex review 5

**Overall: 7.5/10**

SourceHub has made meaningful progress since round 4. The discard checks, merge-editor default, SVN revision lookup, keyboard coverage and worker-based diff calculation address substantial findings. The light theme is more neutral, but the working screens still look flat and busy; the user’s complaint remains valid. Review freshness has improved without yet guaranteeing that the commit matches what was reviewed.

This assessment uses only the supplied screenshots, code and test reports. The screenshots and browser tests use a dev mock; they do not establish packaged Wails behavior. The prepared macOS build has not been verified on a real Mac.

| Area | Score | Assessment |
|---|---:|---|
| Visual design & theme quality | **6.5** | **Dark: 7.0; light: 6.0.** Dark is coherent and readable, but its many similar strips and borders make the workspace feel mechanical. Light has shed the beige cast, yet its large near-white planes, faint separators and dense small controls still feel clinical and lack the hierarchy and finish of the named benchmarks. |
| UX & interaction | **7.3** | Daily actions, conflict handling, the palette, image comparison and SVN virtual-staging explanation have useful coverage. The review dialog still cannot promise the exact resulting commit; narrow layouts and some navigation states need work. |
| Backend correctness & robustness | **7.8** | Queue-bound discard verification, full-content hashing, stale-content checks and extensive real CLI tests are strong improvements. External-process races remain, and a panic in a queued job can terminate the queue worker without returning a result. |
| Frontend code quality & maintainability | **7.2** | Typed capability gates, reusable state helpers and per-view IDs are good foundations. Shared styles are only partly adopted, and several correctness rules rely on separately maintained UI state and command gates. |
| Performance | **8.0** | The supplied harness shows virtual lists near 57 fps, fast page loads and off-thread diff and hunk calculations. Near-limit editor construction still reaches 67–70 ms; packaged startup, real watcher storms and multi-repository memory are unmeasured. |
| Tests & verification | **7.9** | 421 frontend tests, 186 mock-browser E2E tests and real Git/SVN integration coverage are substantial. The packaged desktop checklist, race detector, screen readers and real Mac run remain open; passing snapshots are not design approval. |
| i18n & accessibility | **7.4** | Dictionary parity, keyboard tests and named file statuses are meaningful. Input B reports zero failures for tested token pairs, but those checks do not prove composited controls or assistive-technology behavior; the graph also contains a remaining duplicate ID. |

## Changes required to reach ≥ 8.0/10

### P1 · Make the commit review describe and protect the actual result

**Area: commit integrity · `frontend/src/lib/components/CommitReview.svelte:49`, `:77`, `:133`; `frontend/src/lib/views/CommitBox.svelte:175`; `internal/app/app.go:776`.** The new grouping is clearer, and refreshes reload the selected diff. It still shows HEAD’s original changes and the staged delta separately, not the *net tree* of the amended commit. For example, a file added in HEAD and staged for deletion appears in both groups even though it is absent from the resulting commit. More generally, `fresh` is based on the latest received status; `api.commit` carries no reviewed index or selection identity. An external stage, an SVN file edit, or a delayed watcher event can change what is committed after the review.

**Fix:** For amend, compute the resulting diff from `HEAD^` to the current index, with explicit root-commit handling. Capture a review identity covering the Git HEAD and index tree, or the SVN selection and reviewed content; revalidate it inside the same repository write-queue job immediately before committing. Refuse with a localized “changes changed; review again” message. Test cancellation of a HEAD-added file, external staging after review, SVN edits and delayed watcher delivery. The ordinary commit button may remain a separate, explicitly unreviewed path.

### P1 · Redesign working-screen hierarchy in both themes

**Area: visual system · `frontend/src/app.css:31`, `:105`, `:311`, `:389`; `RepoView.svelte:38`; screenshots `changes-light.png`, `history-light.png`, `merge-editor-light.png`, and their dark counterparts.** The neutral palette is an improvement, but it mostly changes hue. In light mode, the sidebar, list, diff and headers still form almost continuous pale sheets: Input B measures the frame/content step at **1.08:1**, and border/content at **1.29:1**. The many horizontal strips do more visual work than typography or spacing. The dark version has a similar density problem, though its planes are more comfortable. The welcome screen and dialogs are cleaner than the screens used for hours.

Use this **small, deliberately conservative token experiment** as the next design candidate. These replacements reuse colors whose relevant contrast is supplied in Input B; unlisted variables stay unchanged.

```css
:root, [data-theme="dark"] {
  --surface-0: #14171c; /* matches current chrome */
  --surface-2: #1e2228; /* matches current content surface */
}

[data-theme="light"] {
  --surface-0: #ececea; /* matches current chrome */
  --surface-2: #fdfdfc; /* matches current content surface */
}
```

This makes the navigation frame more distinct while removing a competing fill from repeated content headers. Expected normal-text contrast on the new frame is **14.61:1 dark / 14.11:1 light**; muted text is **7.21:1 / 5.75:1**, from Input B’s chrome measurements. Expected content text contrast remains **12.99:1 / 16.40:1**. The frame/content surface step becomes **1.12:1 / 1.16:1**; those are visual hierarchy measurements, not WCAG text thresholds. Re-run all token and composited checks: the existing `border-strong` values were not reported against the newly assigned frame colors. Treat this as a starting candidate, not a claim that token changes alone solve the design.

Make the following component changes with it:

- **Working panes — `LocalChanges.svelte:333`, `History.svelte:249`, `DiffView.svelte:627`:** keep `.panel-head` at 36 px, but remove its fill using the proposed `--surface-2` and retain only one separator between adjacent regions. Use 13 px section titles with weight 600 and 12 px muted counts. Give the file list and diff a consistent 12 px horizontal inset.
- **History — `History.svelte:203`:** inset rows with `mx-1 rounded-md` and reduce chip borders to a single quiet outline. Keep the selected fill, but make the focused list’s 2 px bar distinct from selection. Give the subject more width before author/date metadata truncates.
- **Merge editor — `MergeEditor.svelte:342`:** retain the 28 px controls but group whole-file actions into one labeled cluster and per-conflict choices into another. At narrow widths, wrap the clusters as units and keep Save in a stable final position. The supplied screenshot still presents two crowded rows of similarly weighted buttons.
- **Dialogs — `CommandPalette.svelte:175`, `InteractiveRebaseDialog.svelte:128`, `RevisionInfoDialog.svelte:120`:** use the shared `.btn-secondary` / `.btn-primary` definitions everywhere, remove scoped copies, and retain the palette’s inset focus treatment. Standardize dialog padding at 20 px and button height at 32 px.
- **Diff — `DiffView.svelte:99`:** make the 11 px selection boxes discoverable without relying on hover, using a clearly visible 14 px control and adequate gutter width. Keep the shared segmented control and semantic Before/After markers.

Approve populated screenshots in both themes at 100%, 125% and 150% Windows scaling, including long Vietnamese labels and narrow panes. The current visual tests detect changes against a baseline; they do not establish that the result is beautiful or comfortable.

### P1 · Keep saved pane sizes usable after resizing

**Area: responsive desktop layout · `frontend/src/lib/components/SplitPane.svelte:28`, `:41`, `:80`.** `aria-valuenow` is clamped, but the rendered pane uses raw `size`. A width saved on a large window can exceed the available width after a resize or on a smaller monitor, leaving the second pane clipped. The 1280×800 screenshots do not exercise this.

**Fix:** Derive an effective rendered size from the measured container and clamp it whenever the container changes; preserve the preferred saved size separately if restoration on a larger window is desired. Handle containers smaller than twice the minimum. Test reload after shrinking the window, mixed-DPI movement and keyboard resizing.

### P1 · Ensure queued jobs cannot hang after a panic

**Area: backend resilience · `internal/execx/queue.go:72`; `internal/app/app.go:747`.** `q.run` calls `j.fn()` in the queue worker without recovery. The outer `callSafe` surrounds the caller, not that worker goroutine. A panic in a queued operation can terminate the worker and leave `DoCtx` waiting on `j.done`; in Go, an unrecovered goroutine panic can terminate the process.

**Fix:** Recover at the queue job boundary, return a structured internal error through `j.done`, and keep the worker able to process the next job. Add a test that deliberately panics in one queued job, observes an error, and verifies that a later job completes. Preserve logging without exposing sensitive command data.

### P1 · Verify the delivered desktop product

**Area: release verification · `docs/verification.md` manual checklist; `main.go:30`; `platform_darwin.go:20`.** Input A2 covers Chromium against a mock; the backend tests cover real CLIs separately. The supplied checklist does not record the packaged bridge, window chrome, screen readers or mixed DPI. The spec’s portable SVN and installer-size requirements also lack clean-machine evidence.

**Fix:** Record the build hash, OS, tester and results for a packaged Windows run covering real Git/SVN commit and review, discard, conflict resolution, authentication, cancellation, watcher failures, scaling and window behavior. Run `go test -race` with a suitable toolchain; test Narrator and NVDA. Record installer size, portable SVN licensing and operation without SVN on PATH. Separately smoke-test the actual Mac build, including case-sensitive paths and native window behavior.

### P2 · Finish revision navigation and accessible IDs

**Area: SVN and accessibility · `frontend/src/lib/components/RevisionInfoDialog.svelte:45`, `:114`; `frontend/src/lib/views/RevGraph.svelte:86`.** Revision details now read the correct repository revision, but “Show in History” is enabled whenever `info` exists, even when that revision is outside the working-copy history. `History.svelte:142` searches and silently leaves no selected match. Also, every mounted revision graph uses the static ID `graph-limit`; multiple repo views can remain mounted.

**Fix:** Check whether the exact revision is present in the working-copy history before enabling the jump, or show a clear localized explanation when it is absent. Generate the graph control ID with `$props.id()` and use it for both label and select. Test an unrelated branch revision and two mounted SVN tabs.

### P2 · Recheck command availability at execution

**Area: interaction consistency · `frontend/src/lib/commands.ts:567`, `:585`; `frontend/src/lib/components/CommandPalette.svelte:117`.** Menu resolution captures `enabled`, but its `run` invokes the command without checking again. The palette similarly schedules `c.run()` after closing. A repository operation or selection can change between rendering and activation.

**Fix:** Route all command execution through one function that rechecks `enabled()` immediately before running and reports a localized reason when the action is no longer available. Retain backend validation as the final guard. Test a command that becomes disabled while its menu or palette is open.

## Top 5 things that would raise the score most

1. **Redesign and approve the light working screens**, then apply the same hierarchy and component discipline to dark mode.
2. **Bind pre-commit review to the exact content that will be committed**, including the net result of amend.
3. **Verify the packaged Windows app end to end**, including real repositories, mixed DPI and assistive technology.
4. **Fix pane-size clamping and queue panic recovery**, then exercise both under failure conditions.
5. **Complete SVN navigation feedback and real Mac verification**, including clean-machine packaging and case-sensitive paths.

## Previous review disposition

“Fixed” below means the supplied implementation or named tests address the round 4 finding. It does not imply verification in the packaged desktop app.

| Round 4 item | Status | Evidence and remaining work |
|---|---|---|
| Discard verification outside the write queue | **Fixed** | `discard.go:90` passes verification to `CheckedDiscarder`; Git and SVN run it inside their queue jobs. Named tests cover queue ordering. |
| Incomplete discard fingerprints | **Fixed** | Full-content streaming hashes, cancellation, timeout and fail-closed directory limits replace metadata-only and truncated fingerprints. The documented final external-process race remains. |
| Theme system and working-screen hierarchy | **Partly** | Neutral light, graphite dark, larger type and shared controls improve consistency. The supplied working screens remain flat and crowded, especially in light mode. |
| Pre-commit review freshness and amend | **Partly** | Status generations reload the selected diff and amend displays HEAD and staged groups. The net amended result and atomic binding to the reviewed snapshot remain unresolved. |
| SVN revision lookup and navigation | **Partly** | Exact revision search and revision-info tests are supplied; browser and graph now open repository revision details. The History jump still lacks a clear unavailable state. |
| Merge-editor overwrite choice | **Fixed** | `MergeEditor.svelte:161` starts from differing disk content; tests cover resolved and unbalanced-marker files. |
| Modal shortcut gating | **Fixed** | `App.svelte:64` includes file, extras and revision dialogs; E2E tests cover the previously omitted dialog types. |
| Case-sensitive repository identity | **Partly** | Filesystem-aware `PathKey` and `SamePath` replace unconditional folding, with named tests. Real Mac and case-sensitive-volume desktop verification remain open. |
| Mounted-view IDs and review status accessibility | **Partly** | History/file-history IDs are namespaced and review options use localized status names. Real screen-reader validation remains open; `graph-limit` is still static across mounted graphs. |
| Desktop release verification | **Open** | Packaged Windows, race detector, screen readers, installer/portable SVN and real Mac checks are not recorded. |
| Image-diff state | **Fixed** | Decode state and dimensions reset when URLs change; the supplied E2E test covers failure followed by a valid image. |
| Selectable diff performance | **Fixed** | Hunk calculation is sent to a worker and unavailability is disclosed. Packaged WebView2 performance remains unmeasured. |
| SVN search filters | **Fixed** | The supplied test names include distinct field-filter and pagination coverage; the implementation itself is omitted from Input E. |

**Score delta: 7.2 → 7.5 (+0.3).** The increase credits the substantive safety and interaction fixes and broader test evidence. The remaining review-integrity gap, unfinished desktop verification and the still-unresolved light-theme complaint prevent an 8.0.