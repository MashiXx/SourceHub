// Per-repo Local Changes selection, kept outside the components: the changes list and the diff
// panel (separate dock panels) share it, and a remount (hidden tabs are unmounted) restores the
// selected file and its diff.
export type ChangesSel = { path: string; staged: boolean }

const selections = $state<Record<string, ChangesSel | null>>({})

export function savedSelection(repoId: string): ChangesSel | null {
  return selections[repoId] ?? null
}

export function saveSelection(repoId: string, sel: ChangesSel | null) {
  const cur = selections[repoId]
  if (sel && cur && cur.path === sel.path && cur.staged === sel.staged) return
  if (sel) selections[repoId] = { path: sel.path, staged: sel.staged }
  else delete selections[repoId]
}

/** Drop the repo's view state (tab closed). */
export function forgetSelection(repoId: string) {
  delete selections[repoId]
}
