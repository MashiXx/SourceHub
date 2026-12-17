# Daily flow modelled on SmartGit / SmartSVN

## Why

The user finds SourceHub's flow awkward and asked for it to follow SmartGit / SmartSVN, judging
the priorities themselves ("evaluate it yourself"). Research (official docs: docs.smartgit.dev,
docs.syntevo.com/SmartSVN) and a walk through SourceHub's code give the gaps below.

## Gaps, ranked by how often they bite

1. **Views swap panels.** The sidebar views (Local Changes / History / Explorer…) bring a view's
   panels forward and push others away; in Classic, History shares a tab group with Diff. SmartGit /
   SmartSVN keep one stable layout where every view stays on screen; the selection drives them, and
   bigger changes are "perspectives" (Main / Review). The explorer's double-click was fixed with
   `dock.showQuietly` (commit ecd158d); the same rule should hold everywhere.
2. **Blocked operations are dead ends.** A dirty tree blocks checkout / pull with an error. SmartGit
   stashes, retries and restores. *Done for checkout in this round*; pull is next.
3. **No one-click sync, no pull-mode question.** SmartGit asks Merge or Rebase on the first pull
   (remembered) and has Synchronize (pull + push).
4. **History hides the working tree and the remote state.** SmartGit shows local changes as a
   "Working Tree" node on top of the graph (green clean / red dirty) and colours unpushed (orange) and
   incoming (green) commits.
5. **Conflicts need too many hops.** SmartGit puts Conflict Solver / Take Ours / Take Theirs /
   Mark Resolved on the conflicted file's diff.
6. **Filters can hide work silently.** SmartGit tints the Files table light red when a state filter
   hides committable files.
7. **Toolbar does not follow the daily loop.** *Commit and Stash added this round*; Synchronize and
   Merge are missing, and Theme sits on the main toolbar.
8. **Remote changes are only seen after a manual fetch.** SmartGit marks repositories with incoming
   changes (green arrow) from a background `ls-remote`.

## Non-goals

A separate Log window, Feature-Flow (Start/Integrate/Finish), AI messages, SVN Change Sets (SVN
changelists already group and tick together), SVN Transactions with read/unread state.

## Decided

- Tick = stage stays (2026-12-17 Changes design).
- Auto-stash always asks first; the stash message names the operation; a conflicting restore keeps
  the stash and says so (as implemented for checkout in `frontend/src/lib/ref-actions.svelte.ts`).
