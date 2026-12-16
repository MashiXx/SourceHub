// File operations of the file list's context menu (add, delete, rename/move, ignore) and the
// "update to revision" dialog request. Every change runs under the repo's mutation reservation
// (so it can't overlap stage/commit/...); failures are toasts, the refresh follows the
// backend's repo:changed event and the mutation's own status reload.
import { api, errText, type FileChange, type RepoInfo } from './api'
import type { ContextMenuItem } from './components/ContextMenu.svelte'
import { choose } from './dialogs.svelte'
import { t, tn, translateError } from './i18n/index.svelte'
import { isCurrent, runMutation, tabGeneration } from './state.svelte'
import { toast } from './toast.svelte'
import { repoCaps, repoKind } from './vcs-ui'
import { svnFileItems } from './svn-ops.svelte'

export type FileDialogMode = 'update' | 'move'
export interface FileDialogRequest {
  repoId: string
  mode: FileDialogMode
  /** update: the revision to start with ("" = HEAD); move: the repo-relative path being renamed. */
  target: string
}

/** Dialog request rendered by <FileOpsDialog/> (mounted once in App.svelte). */
export const fileDialog = $state<{ current: FileDialogRequest | null }>({ current: null })

export function openUpdateDialog(repo: RepoInfo, rev = '') {
  if (repoCaps(repo).updateToRev) fileDialog.current = { repoId: repo.id, mode: 'update', target: rev }
}

export function openMoveDialog(repo: RepoInfo, path: string) {
  fileDialog.current = { repoId: repo.id, mode: 'move', target: path }
}

async function run(repo: RepoInfo, fn: () => Promise<unknown>, failTitle: string, okMsg?: string): Promise<boolean> {
  const id = repo.id
  const gen = tabGeneration(id)
  let ok = false
  try {
    await runMutation(id, 'fileops', async () => {
      await fn()
      ok = true
    })
  } catch (e) {
    if (isCurrent(id, gen)) toast('error', failTitle, translateError(errText(e)))
  }
  if (ok && okMsg && isCurrent(id, gen)) toast('success', okMsg)
  return ok
}

/** Puts untracked files under version control (SVN `svn add`; Git's equivalent is Stage). */
export function addFiles(repo: RepoInfo, fs: FileChange[]): Promise<boolean> {
  const paths = fs.filter((f) => f.kind === 'untracked').map((f) => f.path)
  if (!paths.length) return Promise.resolve(false)
  return run(repo, () => api.addFiles(repo.id, paths), t('fileops.addFailed'), tn('fileops.added', paths.length))
}

/**
 * Deletes tracked files after a confirmation that names them. Choices: delete from disk too,
 * or only stop tracking them (keep the files). Local modifications of deleted files are lost.
 */
export async function removeFiles(repo: RepoInfo, fs: FileChange[]): Promise<boolean> {
  const tracked = fs.filter((f) => f.kind !== 'untracked')
  if (!tracked.length) return false
  const choice = await choose(
    t('fileops.deleteTitle'),
    tn('fileops.deleteMessage', tracked.length),
    [
      { label: t('common.cancel'), value: 'cancel' },
      { label: t('fileops.deleteKeep'), value: 'keep' },
      { label: t('fileops.deleteOk'), value: 'delete', danger: true },
    ],
    { items: tracked.map((f) => f.path), warning: t('fileops.deleteWarning') },
  )
  if (choice !== 'keep' && choice !== 'delete') return false
  const paths = tracked.map((f) => f.path)
  return run(repo, () => api.removeFiles(repo.id, paths, choice === 'keep'), t('fileops.deleteFailed'), tn('fileops.deleted', paths.length))
}

/** Appends the untracked files to the ignore list (Git: root .gitignore; SVN: svn:ignore of the parent folder). */
export function ignoreFiles(repo: RepoInfo, fs: FileChange[]): Promise<boolean> {
  const paths = fs.filter((f) => f.kind === 'untracked').map((f) => f.path)
  if (!paths.length) return Promise.resolve(false)
  const svn = repoKind(repo) === 'svn'
  return run(repo, () => api.ignoreFiles(repo.id, paths), t(svn ? 'fileops.svn.ignoreFailed' : 'fileops.ignoreFailed'), tn(svn ? 'fileops.svn.ignored' : 'fileops.ignored', paths.length))
}

/**
 * Context-menu entries for the selected file rows, by capability. "Add" is SVN's explicit
 * schedule-for-add (in Git the Stage entry already does it); "Ignore" is Git's .gitignore or SVN's
 * svn:ignore; lock / changelist / properties entries follow for SVN.
 */
export function fileOpsItems(repo: RepoInfo, fs: FileChange[]): ContextMenuItem[] {
  const caps = repoCaps(repo)
  if (!caps.fileOps || !fs.length) return []
  const items: ContextMenuItem[] = []
  const untracked = fs.every((f) => f.kind === 'untracked')
  const conflicted = fs.some((f) => f.kind === 'conflicted')
  if (untracked && caps.virtualStaging) items.push({ label: t('fileops.add'), run: () => void addFiles(repo, fs) })
  if (untracked && caps.ignore) items.push({ label: t(repoKind(repo) === 'svn' ? 'fileops.svn.ignore' : 'fileops.ignore'), run: () => void ignoreFiles(repo, fs) })
  if (fs.length === 1 && fs[0].kind !== 'deleted') items.push({ label: t('fileops.rename'), run: () => openMoveDialog(repo, fs[0].path) })
  if (!untracked && !conflicted) items.push({ label: t('fileops.delete'), danger: true, run: () => void removeFiles(repo, fs) })
  return [...items, ...svnFileItems(repo, fs)]
}
