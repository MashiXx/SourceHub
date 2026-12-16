// Console → explorer: a click on a file line of the console (svn update/checkout rows, git
// diffstat/create/delete lines) selects that file in the repo's explorer. Lives outside both
// modules so neither imports the other; App.svelte calls wireConsoleToExplorer() once at init.
import { consoleEvents } from './console.svelte'
import { explorerOf, explorerSelect, loadTree } from './explorer.svelte'
import { t } from './i18n/index.svelte'
import { repoById, ui } from './state.svelte'
import { toast } from './toast.svelte'
import { repoCaps } from './vcs-ui'

const norm = (p: string) => p.replace(/\\/g, '/').replace(/\/+/g, '/')

/**
 * Maps a path printed by svn/git to a path of the explorer snapshot (`has`), or null when none (or
 * more than one) matches. Accepted: repo-relative paths, "./"-prefixed paths, absolute paths under
 * `root`, paths relative to a sub-folder update target (matched as a unique "/"-suffix) and diffstat
 * paths truncated to ".../tail" (also matched as a unique suffix).
 */
export function resolveConsolePath(raw: string, root: string, has: (p: string) => boolean, all: () => Iterable<string>): string | null {
  let p = norm(raw.trim())
  let truncated = false
  if (p.startsWith('...')) {
    truncated = true
    p = p.slice(3)
  }
  while (p.startsWith('./')) p = p.slice(2)
  p = p.replace(/^\/+(?=.)/, truncated ? '' : '/').replace(/\/+$/, '')
  if (!truncated) {
    const r = norm(root).replace(/\/+$/, '')
    if (r && (/^[a-zA-Z]:\//.test(p) || p.startsWith('/'))) {
      const win = /^[a-zA-Z]:\//.test(r)
      const head = p.slice(0, r.length)
      if (!(win ? head.toLowerCase() === r.toLowerCase() : head === r) || (p.length > r.length && p[r.length] !== '/')) return null
      p = p.slice(r.length + 1)
    }
  }
  if (!p || p === '.') return null
  if (!truncated && has(p)) return p
  const tail = '/' + p
  let hit: string | null = null
  for (const e of all()) {
    if (e === p || e.endsWith(tail)) {
      if (hit !== null) return null // ambiguous
      hit = e
    }
  }
  return hit
}

/** Selects the console's file `raw` in the explorer of `repoId`, or says it can't (info toast). */
export async function openConsoleFile(repoId: string, raw: string): Promise<void> {
  const repo = repoById(repoId)
  if (!repo || !repoCaps(repo).explorer) {
    toast('info', t('console.fileNotFound', { path: raw }))
    return
  }
  const s = explorerOf(repoId)
  // A file the command just added is only in a fresh snapshot.
  if (!s.entries || s.stale) await loadTree(repo)
  const cur = explorerOf(repoId)
  const path = resolveConsolePath(raw, repo.root, (p) => cur.byPath.has(p) || cur.remote.has(p), function* () {
    yield* cur.byPath.keys()
    for (const k of cur.remote.keys()) if (!cur.byPath.has(k)) yield k
  })
  if (!path) {
    toast('info', t('console.fileNotFound', { path: raw }))
    return
  }
  if (repoById(repoId)) ui.activeId = repoId
  explorerSelect(repoId, path)
}

export function wireConsoleToExplorer() {
  consoleEvents.onFileClick = (repoId, path) => void openConsoleFile(repoId, path)
}
