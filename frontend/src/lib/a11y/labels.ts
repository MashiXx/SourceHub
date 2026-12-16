// Accessible names and DOM ids for list options (file lists, history) and the diff header.
import type { FileChange } from '../api'
import { t, tn } from '../i18n/index.svelte'

const KINDS = new Set(['modified', 'added', 'deleted', 'renamed', 'copied', 'typechange', 'untracked', 'conflicted'])

/** Localized status word for a change kind ("modified", "untracked", …). */
export function statusWord(kind: string): string {
  return t(KINDS.has(kind) ? `fileStatus.${kind}` : 'fileStatus.unknown')
}

function split(p: string): [dir: string, name: string] {
  const i = p.lastIndexOf('/')
  return i < 0 ? ['', p] : [p.slice(0, i), p.slice(i + 1)]
}

/**
 * Accessible name of a file option: "<name>, <status>, in <dir>[, renamed from <old path>][, <problem>]".
 * The visible status badge is aria-hidden, so the status must be part of the name.
 */
export function fileAccessibleName(f: { path: string; kind: FileChange['kind'] | string; oldPath?: string; lockOwner?: string; changelist?: string }, problem?: string): string {
  const [dir, name] = split(f.path)
  const parts = [name, statusWord(f.kind)]
  if (dir) parts.push(t('fileList.inDir', { dir }))
  if (f.oldPath) parts.push(t(f.kind === 'copied' ? 'fileList.copiedFrom' : 'fileList.renamedFrom', { path: f.oldPath }))
  if (f.lockOwner) parts.push(t('svn.lock.badge', { owner: f.lockOwner }))
  if (f.changelist) parts.push(t('svn.changelist.badge', { name: f.changelist }))
  if (problem) parts.push(problem)
  return parts.join(', ')
}

/** 32-bit FNV-1a of a string (UTF-16 code units), as 8 hex digits. */
export function fnv1a(s: string): string {
  let h = 0x811c9dc5
  for (let i = 0; i < s.length; i++) {
    h ^= s.charCodeAt(i)
    h = Math.imul(h, 0x01000193)
  }
  return (h >>> 0).toString(16).padStart(8, '0')
}

/**
 * DOM id of a history row: unique per repository (hash of the full repo id, not just its length)
 * and stable across re-renders. Only [A-Za-z0-9_-] so it is safe in selectors and IDREFs.
 */
export function commitOptionId(repoId: string, hash: string, scope = ''): string {
  // `scope` namespaces the id per view instance (History and File history are mounted together).
  return `commit-${scope ? scope.replace(/[^A-Za-z0-9_-]/g, '_') + '-' : ''}${fnv1a(repoId)}-${hash.replace(/[^A-Za-z0-9_-]/g, '_')}`
}

/** "12 additions, 3 deletions" (line counts) for the diff header. */
export function diffStatsText(added: number, deleted: number): string {
  return t('diff.stats', { added: tn('diff.additions', added), deleted: tn('diff.deletions', deleted) })
}
