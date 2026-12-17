// Which conflicted file the merge editor shows per repo, and the ways to open it: a conflicted
// row in Local Changes (double-click / Enter), the operation banner's "Resolve…" and the
// `conflict.open` command. The editor itself is views/MergeEditor.svelte (shown in the diff panel).
import { api, type ConflictSides, type FileChange, type RepoInfo } from './api'
import { confirm } from './dialogs.svelte'
import { t } from './i18n/index.svelte'
import { ui } from './state.svelte'
import { toast } from './toast.svelte'
import { repoCaps } from './vcs-ui'

export const mergeEditor = $state<{
  /** File shown per repo. */
  path: Record<string, string | undefined>
  /** The shown file has edits that were not saved. */
  dirty: Record<string, boolean | undefined>
}>({ path: {}, dirty: {} })

/** Conflicted files of the repo, in status order. */
export function conflictedFiles(repoId: string): FileChange[] {
  return (ui.status[repoId]?.unstaged ?? []).filter((f) => f.kind === 'conflicted')
}

/** Asks before unsaved edits of the shown file are dropped; true to go on. */
export async function confirmDropEdits(repoId: string): Promise<boolean> {
  if (!mergeEditor.dirty[repoId]) return true
  return confirm({
    title: t('merge.dropTitle'),
    message: t('merge.dropMessage', { path: mergeEditor.path[repoId] ?? '' }),
    okLabel: t('merge.dropOk'),
    danger: true,
  })
}

/**
 * Show the merge editor for path (default: the file already shown if still conflicted, else the
 * first conflicted file). Returns false when there is nothing to open or the user kept edits.
 */
export async function openConflict(repo: RepoInfo, path?: string): Promise<boolean> {
  if (!repoCaps(repo).conflicts3) return false
  const files = conflictedFiles(repo.id)
  const cur = mergeEditor.path[repo.id]
  const p = path ?? (cur && files.some((f) => f.path === cur) ? cur : files[0]?.path)
  if (!p) {
    toast('info', t('merge.noConflicts'))
    return false
  }
  if (p !== cur) {
    if (!(await confirmDropEdits(repo.id))) return false
    mergeEditor.path[repo.id] = p
    mergeEditor.dirty[repo.id] = false
  }
  ui.view[repo.id] = 'merge'
  return true
}

/** Back to Local Changes (unsaved edits stay; the view is kept alive). */
export function closeMergeEditor(repoId: string) {
  if (ui.view[repoId] === 'merge') ui.view[repoId] = 'changes'
}

/** After the shown file was resolved: the next conflicted file, or Local Changes when none is left. */
export function afterResolved(repo: RepoInfo, resolved: string) {
  mergeEditor.dirty[repo.id] = false
  const next = conflictedFiles(repo.id).find((f) => f.path !== resolved)
  if (next) {
    mergeEditor.path[repo.id] = next.path
    return
  }
  mergeEditor.path[repo.id] = undefined
  closeMergeEditor(repo.id)
}

/**
 * Resolve a conflicted file by taking one side's whole file (what the merge editor's "Use whole
 * file" does; for SVN ours = mine, theirs = repository). The caller runs it under the repo's
 * mutation reservation and shows failures; pass `known` (already fetched sides) to skip the fetch. Throws when the file is no longer conflicted or changed.
 */
export async function takeSide(repo: RepoInfo, path: string, side: 'ours' | 'theirs', known?: ConflictSides): Promise<void> {
  const sides = known ?? (await api.conflictSides(repo.id, path))
  await api.resolveConflictSide(repo.id, path, side, sides.workingHash)
}

export function forgetMergeEditor(repoId: string) {
  delete mergeEditor.path[repoId]
  delete mergeEditor.dirty[repoId]
}
