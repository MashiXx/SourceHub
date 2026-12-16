// Pure helpers that map a repository's VCS kind / capabilities to UI behaviour and labels.
// Labels are i18n keys (messages.ts / menu-messages.ts); callers translate them with t().
import type { vcs } from '../../wailsjs/go/models'

export type RepoKind = 'git' | 'svn'
export type Caps = Pick<
  vcs.Capabilities,
  'staging' | 'stash' | 'rebase' | 'virtualStaging' | 'amend' | 'push' | 'fetch' | 'branches' | 'branchOps' | 'tags' | 'cleanup' | 'resolve' | 'lineStaging' | 'historyEdit' | 'interactiveRebase' | 'conflicts3' | 'blame' | 'fileHistory' | 'fileOps' | 'updateToRev' | 'ignore' | 'svnBranch' | 'svnMerge' | 'locks' | 'changelists' | 'properties' | 'submodules' | 'worktrees' | 'lfs' | 'remotes' | 'repoBrowser' | 'explorer' | 'explorerLastCommits'
>

const GIT_CAPS: Caps = {
  staging: true, stash: true, rebase: true, virtualStaging: false, amend: true,
  push: true, fetch: true, branches: true, branchOps: true, tags: true, cleanup: false, resolve: false, lineStaging: true, historyEdit: true, interactiveRebase: true, conflicts3: true, blame: true, fileHistory: true, fileOps: true, updateToRev: false, ignore: true,
  svnBranch: false, svnMerge: false, locks: false, changelists: false, properties: false, repoBrowser: false,
  submodules: true, worktrees: true, lfs: true, remotes: true,
  explorer: true, explorerLastCommits: true,
}
const SVN_CAPS: Caps = {
  staging: true, stash: false, rebase: false, virtualStaging: true, amend: false,
  push: false, fetch: true, branches: true, branchOps: false, tags: false, cleanup: true, resolve: true, lineStaging: false, historyEdit: false, interactiveRebase: false, conflicts3: true, blame: true, fileHistory: true, fileOps: true, updateToRev: true, ignore: true,
  svnBranch: true, svnMerge: true, locks: true, changelists: true, properties: true, repoBrowser: true,
  submodules: false, worktrees: false, lfs: false, remotes: false,
  explorer: true, explorerLastCommits: false,
}

/** Minimal shape of a RepoInfo needed here (kept loose so tests need no Wails models). */
export interface RepoLike { kind?: string; capabilities?: Partial<Caps> | null }

export function repoKind(repo: RepoLike | undefined | null): RepoKind {
  return repo?.kind === 'svn' ? 'svn' : 'git'
}

/**
 * Capabilities of a repo: the backend's flags over the defaults for its kind
 * (missing flags, e.g. from an older backend, fall back to the kind's defaults).
 */
export function repoCaps(repo: RepoLike | undefined | null): Caps {
  const base = repoKind(repo) === 'svn' ? SVN_CAPS : GIT_CAPS
  const c = repo?.capabilities ?? {}
  const out = { ...base }
  for (const k of Object.keys(base) as (keyof Caps)[]) if (typeof c[k] === 'boolean') out[k] = c[k] as boolean
  return out
}

/** i18n keys for VCS-dependent labels. */
export interface VcsLabels {
  /** Operation names (toasts, menus): Fetch / Pull / Push vs Check for updates / Update. */
  fetch: string
  pull: string
  push: string
  /** Short toolbar captions. */
  fetchCaption: string
  pullCaption: string
  fetchTip: string
  /** Tooltip of the Pull/Update button (git: chosen per pull mode by the caller). */
  pullTip: string
  running: { fetch: string; pull: string; push: string; update: string; switch: string; merge: string; submodule: string; lfs: string }
  unstagedHeader: string
  stagedHeader: string
  stage: string
  unstage: string
  stageAll: string
  unstageAll: string
  noUnstaged: string
  noStaged: string
  unstagedList: string
  stagedList: string
  stageFailed: string
  unstageFailed: string
  cmdStageAll: string
  cmdUnstageAll: string
  /** Menu labels (title case in English). */
  cmdFetch: string
  cmdPull: string
  /** Count-aware (tn) tooltips for "behind": toolbar badge and branch chip. */
  behindBadge: string
  behindChip: string
}

const GIT_LABELS: VcsLabels = {
  fetch: 'ops.fetch',
  pull: 'ops.pull',
  push: 'ops.push',
  fetchCaption: 'ops.fetch',
  pullCaption: 'ops.pull',
  fetchTip: 'ops.fetchTip',
  pullTip: 'ops.pullMergeTip',
  running: { fetch: 'ops.running.fetch', pull: 'ops.running.pull', push: 'ops.running.push', update: 'ops.svn.running.update', switch: 'ops.svn.running.switch', merge: 'ops.svn.running.merge', submodule: 'ops.running.submodule', lfs: 'ops.running.lfs' },
  unstagedHeader: 'changes.unstaged',
  stagedHeader: 'changes.staged',
  stage: 'changes.stage',
  unstage: 'changes.unstage',
  stageAll: 'changes.stageAll',
  unstageAll: 'changes.unstageAll',
  noUnstaged: 'changes.noUnstaged',
  noStaged: 'changes.noStaged',
  unstagedList: 'fileList.unstaged',
  stagedList: 'fileList.staged',
  stageFailed: 'changes.stageFailed',
  unstageFailed: 'changes.unstageFailed',
  cmdStageAll: 'cmd.repo.stageAll',
  cmdUnstageAll: 'cmd.repo.unstageAll',
  cmdFetch: 'cmd.repo.fetch',
  cmdPull: 'cmd.repo.pull',
  behindBadge: 'ops.behind',
  behindChip: 'appbar.behind',
}

const SVN_LABELS: VcsLabels = {
  fetch: 'ops.svn.checkUpdates',
  pull: 'ops.svn.update',
  push: 'ops.push',
  fetchCaption: 'ops.svn.checkCaption',
  pullCaption: 'ops.svn.update',
  fetchTip: 'ops.svn.checkTip',
  pullTip: 'ops.svn.updateTip',
  running: { fetch: 'ops.svn.running.fetch', pull: 'ops.svn.running.pull', push: 'ops.running.push', update: 'ops.svn.running.update', switch: 'ops.svn.running.switch', merge: 'ops.svn.running.merge', submodule: 'ops.running.submodule', lfs: 'ops.running.lfs' },
  unstagedHeader: 'changes.svn.unstaged',
  stagedHeader: 'changes.svn.staged',
  stage: 'changes.svn.stage',
  unstage: 'changes.svn.unstage',
  stageAll: 'changes.svn.stageAll',
  unstageAll: 'changes.svn.unstageAll',
  noUnstaged: 'changes.svn.noUnstaged',
  noStaged: 'changes.svn.noStaged',
  unstagedList: 'fileList.svn.unstaged',
  stagedList: 'fileList.svn.staged',
  stageFailed: 'changes.svn.stageFailed',
  unstageFailed: 'changes.svn.unstageFailed',
  cmdStageAll: 'cmd.repo.svn.stageAll',
  cmdUnstageAll: 'cmd.repo.svn.unstageAll',
  cmdFetch: 'cmd.repo.svn.fetch',
  cmdPull: 'cmd.repo.svn.pull',
  behindBadge: 'appbar.svn.behind',
  behindChip: 'appbar.svn.behind',
}

/** Label keys for a repo: virtual staging ("mark for commit") and SVN op names where they apply. */
export function vcsLabels(repo: RepoLike | undefined | null): VcsLabels {
  if (repoKind(repo) === 'svn') return SVN_LABELS
  // A git-like repo with virtual staging still gets the "mark for commit" wording.
  return repoCaps(repo).virtualStaging ? { ...GIT_LABELS, ...pick(SVN_LABELS, STAGING_KEYS) } : GIT_LABELS
}

const STAGING_KEYS = [
  'unstagedHeader', 'stagedHeader', 'stage', 'unstage', 'stageAll', 'unstageAll', 'noUnstaged', 'noStaged',
  'unstagedList', 'stagedList', 'stageFailed', 'unstageFailed', 'cmdStageAll', 'cmdUnstageAll',
] as const

function pick<T extends object, K extends keyof T>(o: T, keys: readonly K[]): Pick<T, K> {
  const r = {} as Pick<T, K>
  for (const k of keys) r[k] = o[k]
  return r
}

/** Every key used by vcsLabels (for the i18n completeness test). */
export function allLabelKeys(): string[] {
  const keys = new Set<string>()
  for (const l of [GIT_LABELS, SVN_LABELS]) {
    for (const v of Object.values(l)) {
      if (typeof v === 'string') keys.add(v)
      else for (const x of Object.values(v as Record<string, string>)) keys.add(x)
    }
  }
  return [...keys]
}

/** True when a pull needs the merge/rebase choice (git); SVN update has none. */
export function hasPullModes(repo: RepoLike | undefined | null): boolean {
  return repoCaps(repo).rebase
}

/** Paths of conflicted files that can be marked resolved (empty when the VCS has no resolve). */
export function resolvablePaths(repo: RepoLike | undefined | null, files: { path: string; kind: string }[]): string[] {
  if (!repoCaps(repo).resolve) return []
  return files.filter((f) => f.kind === 'conflicted').map((f) => f.path)
}

/**
 * Folder name suggested for a checkout of `url`: its last path segment, skipping a final
 * "trunk" (".../project/trunk" → "project"). "" when the URL has no usable segment.
 */
export function checkoutFolderName(url: string): string {
  const path = url.trim().replace(/^[a-z+]+:\/\/[^/]*/i, '').split(/[?#]/)[0]
  const segs = path.split('/').filter(Boolean).map((s) => {
    try {
      return decodeURIComponent(s)
    } catch {
      return s
    }
  })
  if (segs.length > 1 && segs[segs.length - 1].toLowerCase() === 'trunk') segs.pop()
  const name = segs[segs.length - 1] ?? ''
  return name.replace(/[<>:"/\\|?*]/g, '_').trim()
}

/**
 * Target folder after the user picked `picked` with Browse: the picked folder plus the
 * suggested name from the URL (the picked folder is usually the parent), unless it already
 * ends with that name or the URL gives none.
 */
export function checkoutTarget(picked: string, url: string): string {
  const name = checkoutFolderName(url)
  if (!picked || !name) return picked
  const base = picked.replace(/[\\/]+$/, '')
  const last = base.split(/[\\/]/).pop() ?? ''
  if (last.toLowerCase() === name.toLowerCase()) return base
  const sep = base.includes('/') && !base.includes('\\') ? '/' : '\\'
  return `${base}${sep}${name}`
}

/**
 * Toast detail after an SVN "check for updates": the count is of out-of-date items
 * (files/folders), not revisions — one revision can touch many files. Returns
 * [key, n] for tn(); null for other repos/ops.
 */
export function updateCheckSummary(repo: RepoLike | undefined | null, kind: string, behind: number | undefined): [string, number] | null {
  if (repoKind(repo) !== 'svn' || kind !== 'fetch' || behind === undefined) return null
  return behind > 0 ? ['ops.svn.updatesFound', behind] : ['ops.svn.upToDate', 0]
}
