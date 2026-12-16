# Codex review 4

**Overall: 7.2/10**

SourceHub has made substantial progress in breadth, safety checks and automated coverage. The supplied evidence supports a capable prototype, but the light theme still falls short of the product’s central visual goal, and several review and mutation flows can present stale or misleading information. I would not yet recommend it as a dependable Fork replacement for daily work.

The screenshots and browser tests use the dev mock. Backend integration tests use real CLI binaries, but the supplied results do not establish end-to-end behavior through the packaged Wails application. The macOS build is prepared, not verified on a Mac.

| Area | Score | Assessment |
|---|---:|---|
| Visual design & theme quality | **6.0** | **Dark: 6.5; light: 5.5.** Dark is readable and reasonably coherent, but panel boundaries and hierarchy remain weak. Light has improved warmth, yet large near-white panes, beige chrome, small metadata and many similarly weighted horizontal strips produce a flat, utilitarian interface. The welcome card is cleaner than the working screens; neither theme reaches the refinement of the named benchmarks. |
| UX & interaction | **7.0** | The expanded feature set, keyboard paths, inline diff errors, busy indication and SVN selection explanation are valuable. The screenshots still show crowded merge controls and hidden advanced actions; more seriously, review content and SVN navigation can misrepresent the operation or target. |
| Backend correctness & robustness | **7.2** | Real Git/SVN integration tests cover many difficult cases, including CRLF, rebase stops, junctions and stale content. The SVN selection and commit-scope fixes are substantive. Destructive verification is nevertheless outside the repository write queue, and fingerprint limits allow changes to go undetected. |
| Frontend code quality & maintainability | **7.0** | Typed capabilities, shared commands, generation checks and testable state helpers are good foundations. Incomplete modal tracking, duplicated list IDs across mounted views and duplicated segmented-control styling show that shared abstractions are not yet consistently applied. |
| Performance | **7.8** | The supplied Windows benchmarks show virtualized lists near 57 fps and a substantial SVN selection improvement. Stage-all takes 5.7 s; near-limit editor construction reaches 67–70 ms, and selectable hunk calculation still has a 200 ms UI-thread budget. Packaged WebView2 and watcher storms remain unmeasured. |
| Tests & verification | **7.8** | Input A reports 45 frontend test files and 409 tests; A2 reports 177 passing mock-browser E2E tests, alongside real CLI integration tests. This is strong coverage, but visual baselines are not approved designs, the packaged desktop checklist is unchecked, and neither the race detector nor real screen readers were run. |
| i18n & accessibility | **7.2** | Dictionary parity, localized file status names, keyboard navigation and focus tests are meaningful improvements. Input B reports zero failures across the tested token pairs; that does not prove every composited state or assistive-technology flow works. Duplicate IDs, the review list’s hidden status, and unverified desktop screen-reader behavior remain concerns. |

## Changes required to reach ≥ 8.0/10

### P0 · Preserve the changes the user confirmed

**P0 · Discard verification · `internal/app/discard.go:59`; `internal/vcs/git/status.go:157`; `internal/vcs/svn/discard.go:53`.** `DiscardChecked` calls `verifyUnchanged` **before** `r.Discard` enters the backend write queue. A queued mutation can therefore change the working copy or index after verification but before discard executes. This is a larger, controllable gap than the documented unavoidable race with an external process.

Move the status and fingerprint recheck into the same backend queue job as the actual Git/SVN discard; avoid nesting the existing queue calls by exposing an internal `discardNow` or a checked-discard repository method. Add a deterministic test that blocks the queue, starts checked discard, changes the target through an earlier queued operation, then asserts discard refuses without losing the newer change.

**P0 · Incomplete fingerprints · `internal/app/discard.go:20`, `:141`, `:159`.** Files over 8 MB are checked by size and mtime only. Directory fingerprints use metadata, stop after 20,000 entries and encode `:truncated` as a successful fingerprint; walk errors are also folded into the hash. A same-size edit with restored mtime, or a change beyond the traversal limit, can pass verification and be discarded.

Hash the full contents of files whose destruction is confirmed, including relevant descendants, with streaming and cancellation. Fail closed on unreadable entries or traversal limits; present a clear error rather than accepting a partial fingerprint. Test a same-size, restored-mtime edit and a change beyond the directory limit. State separately that path-based verification still cannot eliminate the final external-process race.

### P1 · Establish a coherent theme and working-screen hierarchy

**P1 · Theme system · `frontend/src/app.css:26`, `:100`; screenshots `changes-light.png`, `history-light.png`, `merge-editor-light.png`, `changes-dark.png`.** The light theme’s beige frame occupies a large part of the screen while the list, diff and history regions read as similarly stark sheets. Thin borders, header strips and small labels carry too much of the hierarchy. In dark mode, the frame and content are comfortable but too close in value. The visual problem is hierarchy and proportion as well as color: Input B’s zero token-pair failures does not measure beauty, fatigue or every composited state.

Use the following **limited starting replacement** in `app.css`; every variable changed here is listed, and all unlisted tokens remain at their supplied values. This deliberately reuses measured colors rather than claiming unmeasured contrast results:

```css
:root, [data-theme="dark"] {
  --chrome: #14171c;      /* was #0e1014 */
  --surface-0: #14171c;   /* unchanged, included for the intended relationship */
  --surface-1: #1c2026;   /* unchanged */
  --surface-2: #21262d;   /* unchanged */
  --border: #2f363f;      /* unchanged */
}

[data-theme="light"] {
  --chrome: #f0efea;      /* was #e6e4de */
  --surface-0: #f6f5f1;   /* was #f0efea */
  --surface-1: #fcfcfa;   /* unchanged */
  --surface-2: #f6f5f1;   /* unchanged */
  --border: #dcd9d2;      /* unchanged */
}
```

The lighter chrome reduces the heavy beige band; the content remains a quiet paper surface. Dark chrome joins the navigation frame so the workspace is the higher-value plane. This is a starting direction, not a finished visual design. With the supplied colors, Input B measures dark text on the new chrome at **14.61:1**, light text on the new chrome at **14.33:1**, and light text on the new frame at **15.13:1**. Selection text remains **10.78:1 dark / 13.02:1 light**. The changed dark chrome/content step is **1.10:1** and light frame/content is approximately the existing surface-2/surface-1 relationship; these surface ratios describe hierarchy, not WCAG text requirements. Re-run all 198 token checks and composited probes after implementation; retain at least **4.5:1** for normal text and **3:1** for required control boundaries and focus.

Apply the palette as a component system:

- **Working panes — `RepoView.svelte:38`, `LocalChanges.svelte:322`, `History.svelte:286`:** keep `bg-surface-1` for content and `bg-surface-2` for compact headers. Remove redundant adjacent header borders where one separator suffices. Increase section spacing and distinguish the selected file from the active keyboard focus without making every strip blue.
- **Typography and controls — `app.css:215`, `DiffView.svelte:129`, `MergeEditor.svelte:313`:** use 13 px body and code text where space permits, 12 px minimum for functional labels, and 28–32 px controls. The merge screenshot currently packs several 24 px controls into two dense rows; group whole-file actions separately from per-conflict actions and let the header wrap predictably.
- **Selection and navigation — `Sidebar.svelte:531`, `FileList.svelte:470`:** retain the single 2 px accent indicator, but give rows more breathing room and keep selected-row actions consistently visible. Avoid adding another fill or border to each nested tree level.
- **Dialogs and palette — `CommandPalette.svelte:175`, `InteractiveRebaseDialog.svelte:128`, `AboutDialog.svelte:47`:** align padding, border radius, secondary actions and focus treatment across overlays. In `palette-light.png`, the input’s full rectangular focus outline dominates the dialog; use an inset 2 px ring with padding that does not touch the surrounding border.
- **Diff and image comparison — `DiffView.svelte:643`, `ImageDiff.svelte:122`:** extract one shared segmented-control style; keep the 30 px track and 26 px selected segment. Give the image checkerboard lower visual prominence and preserve clear Before/After labels. Review split, unified and merge views with real files in both themes.

Approve revised screenshots at 100%, 125% and 150% Windows scaling, including long Vietnamese labels and populated large panes. A passing snapshot merely records a rendering; it does not approve the design.

### P1 · Make review and navigation trustworthy

**P1 · Pre-commit review freshness · `frontend/src/lib/components/CommitReview.svelte:53`; `frontend/src/lib/views/CommitBox.svelte:154`.** The diff effect depends on `selected` and `retry`, while `files.find(...)` is inside `untrack`. If the selected file’s staged content changes during a status refresh, the dialog can continue showing the old diff while Commit invokes the current commit path. For amend, the dialog lists current staged rows, but the resulting amended commit also contains the existing commit’s changes.

Reload the selected diff when a status/index generation changes, and disable Commit until the displayed review is fresh. For amend, explicitly show both the existing commit changes and staged additions, or label the staged list accurately and provide a combined resulting-commit preview. Test external staging while review is open and an amend with no newly staged files.

**P1 · SVN revision lookup · `internal/vcs/svn/log.go:141`, `:147`; `frontend/src/lib/views/RepoBrowser.svelte:94`; `frontend/src/lib/views/RevGraph.svelte:64`.** Hash/revision search calls `logRange(..., rev, rev, 1, ...)`, which requests a range from that revision down to 1. If the requested revision did not touch the working-copy URL, it can return an older revision. It also ignores `skip`, so a paged request can repeat the same result. Browser and graph actions jump through this working-copy history even when the selected repository path is outside it.

Query the exact revision with `-r N:N`, return no later pages, and distinguish “revision not in this working-copy history” from errors. Open repository-browser and graph nodes against the selected repository path/revision, or clearly explain when the target is unavailable. Add real SVN tests for an unrelated revision, a branch outside the WC URL, and a second search page.

**P1 · Merge editor overwrite choice · `frontend/src/lib/views/MergeEditor.svelte:122`, `:149`, `:249`.** When the working file has no parseable markers, the editor generates a merge from the sides and merely offers “use disk” if it differs. Saving can replace already manually resolved working content with the generated result. The warning exists, but the default result is risky.

When `diskDiffers` is true, start with the working file or require an explicit choice between working content and generated merge before enabling save. Preserve the existing stale-content check. Test a manually resolved file with no markers and an unbalanced-marker file.

### P1 · Close platform, interaction and verification gaps

**P1 · Modal shortcut gating · `frontend/src/App.svelte:60`; `frontend/src/lib/commands.ts:628`.** `host.modalOpen()` omits `fileDialog.current` and `extras.dialog`, although both dialogs render later in `App.svelte`. Global shortcuts can consequently run behind these dialogs.

Use one central modal registry or include every modal source in the gate; recheck command enablement before execution. Add browser tests opening each omitted dialog and pressing repository and window shortcuts.

**P1 · Repository identity on case-sensitive systems · `internal/app/app.go:341`, `:379`, `:534`; `platform_darwin.go:20`.** `repoID` unconditionally lowercases paths, and settings comparisons use `EqualFold`. On a case-sensitive macOS volume, distinct paths differing only by case collide and may resolve to the wrong open repository.

Use platform/filesystem-aware canonical identity, preserving case on case-sensitive volumes, and apply the same policy to recent tabs and stored kind choices. Test two case-distinct repositories on a case-sensitive filesystem. The real Mac run remains required even after the tests pass.

**P1 · Accessibility of mounted views and review · `frontend/src/lib/views/FileHistory.svelte:122`; `frontend/src/lib/views/History.svelte:209`; `frontend/src/lib/components/RepoView.svelte:21`; `frontend/src/lib/components/CommitReview.svelte:138`.** History and file history use the same `commitOptionId(repo.id, hash)` while both views stay mounted, so the same commit can produce duplicate document IDs. The review list also hides the status letter without an equivalent accessible name.

Namespace IDs by view instance and use the same localized full-path/status naming used by `FileList`. Test that active descendants resolve to the visible list when the same commit exists in both mounted views, then verify announcements in Narrator and NVDA.

**P1 · Desktop release verification · `docs/verification.md` manual checklist; `main.go:30`; `platform_darwin.go:20`.** Mock Chromium tests and real CLI tests do not exercise the packaged bridge together. The supplied Windows checklist remains unchecked; the Mac is unverified; installer size, bundled portable SVN and its clean-machine behavior are not established.

Record a packaged Windows run with real Git and SVN repositories covering commit/review/discard, conflicts, authentication, cancellation, watcher failure, window chrome and mixed DPI. Run the race detector on a suitable Windows toolchain and record Narrator/NVDA results. Verify installer size and portable SVN licensing and operation without SVN on PATH. Separately record an actual Mac build and desktop smoke test, including case-sensitive paths and native window behavior.

### P2 · Polish and resilience

**P2 · Image state follows the selected file · `frontend/src/lib/components/ImageDiff.svelte:22`.** `dims` and `failed` are retained in the component with no reset when image URLs or `path` change. After a decode failure, the conditional can keep rendering the failure instead of trying the next image; dimensions can also temporarily belong to the previous file.

Reset both sides’ decode state when their URL changes, or key the image component by path and image identity. Test switching from a failed image to a valid image and between differently sized images.

**P2 · Selectable diff performance · `frontend/src/lib/components/DiffView.svelte:167`, `:509`.** The worker handles the displayed diff, but `computeHunks` can still run on the UI thread with a **200 ms** deadline when line staging is offered. The supplied near-limit measurements do not establish that this path meets an interactive-frame budget.

Reuse the worker’s precise result for selection, or compute hunks in the worker; display a localized explanation if selection is unavailable. Measure selectable near-limit diffs in the packaged app and set a repeatable main-thread budget.

**P2 · SVN search filters · `internal/vcs/svn/log.go:135`; `frontend/src/lib/views/History.svelte:49`.** The UI offers message and author filters for SVN, but the backend says every non-hash kind behaves as “all.” That can return results that do not match the chosen field.

Implement field-specific filtering with correct pagination, or offer only the supported “All” and revision choices for SVN. Add tests that distinguish an author-only match from a message-only match.

## Top 5 things that would raise the score most

1. **Redesign the light working screens and refine dark hierarchy**, then approve both themes with real content and scaled Windows screenshots.
2. **Make destructive verification execute inside the write queue and fail closed on incomplete fingerprints.**
3. **Make pre-commit review and merge resolution accurately represent the content that will be written.**
4. **Correct SVN revision navigation and search semantics**, including repository paths outside the open working copy.
5. **Verify the packaged Windows product end to end**, including real repositories, accessibility, race detection and portable SVN; then validate the prepared Mac build on a real Mac.

## Previous review disposition

“Fixed” means the supplied code and tests address the stated finding, subject to the verification limits above. It does not mean every related workflow has been proven in the packaged application.

| Round 3 item | Status | Evidence and remaining work |
|---|---|---|
| 1. SVN selection during status refresh | **Fixed** | `svn/status.go:322` checks selection and working-copy generations and takes the selection lock before pruning; blocked-status tests are listed. |
| 2. Discard changes after confirmation | **Partly** | `DiscardChecked` adds status and fingerprint revalidation and generation checks. Verification remains outside the backend write queue, and fingerprints can be incomplete. |
| 3. SVN commit scope for selected directories | **Fixed** | `svn/commit.go:164` constructs exact targets and refuses required unselected children; the supplied tests include directory and moved-directory cases. |
| 4. Visual hierarchy and light-mode comfort | **Partly** | Tokens, uniform tree styling, larger segmented controls and theme-specific scrims are present. The screenshots still show flat working panes and weak hierarchy, especially in light mode. |
| 5. Stage busy state and overlap | **Fixed** | Shared mutation reservation and “Staging…” feedback are present; delayed-operation browser tests cover repeated clicks and shortcuts. |
| 6. Diff errors and incomplete comparisons | **Fixed** | Persistent inline Retry is implemented; Git resolves tree/index entries and propagates corrupt-object errors. |
| 7. SVN credential and instance lifecycle | **Fixed** | Credentials carry a repo generation; tests cover stale submissions. The older SVN command-line password fallback is disclosed in the UI. |
| 8. Linked Git-directory watcher health | **Fixed** | Degraded and unknown health states are surfaced, with linked-directory and stale-generation tests listed. Real desktop watcher behavior remains unverified. |
| 9. Accessible file status and menu focus | **Partly** | File options now have localized accessible names and browser tests check Tab-out and repo-specific IDs. Real screen-reader verification remains open, and the newly added review/file-history surfaces have gaps described above. |
| 10. Bound diff work and disclose fallback | **Partly** | Worker handoff, bounded fallback, coarse-diff notice and near-limit measurements are supplied. Selectable hunk work retains a 200 ms UI-thread budget; packaged WebView2 is unmeasured. |
| 11. Verify the actual Windows product | **Open** | The supplied packaged desktop, DPI, screen-reader and race-detector checklist remains unchecked. |
| 12. Stale or misleading session feedback | **Fixed** | Generation checks, retained activity history and tests for stale update checks and commit completion address the listed cases. |
| 13. Packaged SVN and configuration behavior | **Partly** | Unique corrupt-settings backups and save-failure reporting are tested. Portable SVN inclusion and clean-machine execution remain unverified. |

**Score delta: 7.0 → 7.2 (+0.2).** The increase credits the broader implemented roadmap and the fixes to SVN selection, commit scope, busy states and error handling. Visual quality, the newly identified trust gaps, and missing packaged-product verification keep the score below 8.0.