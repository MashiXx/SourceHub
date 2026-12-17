# Changes panel: one list with checkboxes (IntelliJ-style)

## Why

The user wants to tick exactly the files to commit and commit only those with the message they wrote,
the way IntelliJ's Commit window works. Today the panel has two lists (Git: Unstaged / Staged, SVN:
Changes / Will commit) and files are moved between them, which is less direct.

## Approaches

- **A. Tick = stage (chosen by the user).** A ticked file is staged (`git add`; SVN: marked for
  commit), unticking unstages it. Commit commits the index as today. Keeps hunk/line staging and the
  git CLI view consistent; a partly staged file shows a mixed checkbox. No backend change.
- B. Tick = a separate selection, `git commit -- <paths>` (IntelliJ's default). Rejected: a second
  "selected" notion next to the index, and a path commit takes the whole file even when only some
  hunks were staged.

## Design

- One list replaces the two. Each changed path is one row (Git's staged + unstaged parts of a file are
  merged): checkbox, status letter, file name, folder (muted).
- Checkbox: on = fully staged, off = not staged, mixed = partly staged (Git only). Clicking it or
  Space on selected rows: if every selected row is on, unstage them, else stage them.
- Groups with a tri-state checkbox and a count, collapsible: **Changes** (tracked) and **New files**
  (untracked and added), so ticking a new file does not move it to another group. SVN changelists
  keep their own groups (one per changelist) as today.
- Clicking a row shows its diff: the unstaged part when there is one, else the staged part. A mixed
  row's menu offers the other part.
- Header: "Changes" with "n of m selected", the busy and watcher indicators as today. SVN keeps the
  one-line note that its selection lives in this session.
- Context menu: the union of today's two menus (stage/unstage by state, discard for rows with
  unstaged changes, resolve, file ops, history/blame). Double-click / Enter keeps opening conflicts in
  the merge editor.
- Commit button says how many files: "Commit 3 files".

## Non-goals

"Commit and Push", tree view by folder, changelists for Git. Hunk/line staging stays in the Diff
panel as today.

## Builder's calls

Accessible structure: a listbox whose options carry `aria-checked` (true / false / mixed); group
header rows as today's changelist headers. Tests that used the two lists move to the single
"Changes" list.
