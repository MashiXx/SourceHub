// Per-repo Local Changes selection, kept outside the component so a remount (hidden tabs
// are unmounted, see App.svelte) restores the selected file and its diff.
export type ChangesSel = { path: string; staged: boolean }

const selections = new Map<string, ChangesSel | null>()

export function savedSelection(repoId: string): ChangesSel | null {
  return selections.get(repoId) ?? null
}

export function saveSelection(repoId: string, sel: ChangesSel | null) {
  if (sel) selections.set(repoId, { path: sel.path, staged: sel.staged })
  else selections.delete(repoId)
}

/** Drop the repo's view state (tab closed). */
export function forgetSelection(repoId: string) {
  selections.delete(repoId)
}
