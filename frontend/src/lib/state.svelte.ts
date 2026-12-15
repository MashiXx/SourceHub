// Global UI state shared by all views.
import { api, errText, onEvent, type GitInfo, type RepoInfo, type Status } from './api'
import { choose } from './dialogs.svelte'
import { toast } from './toast.svelte'
import { applyLanguage, errorCode, t, tn, type Lang } from './i18n/index.svelte'
import { OpsTracker, type DoneEvent, type OpKind, type TrackedOp } from './ops-tracker'
import { Refresher } from './refresher'
import { repoCaps, updateCheckSummary, vcsLabels } from './vcs-ui'
import { authRequiredUrl } from './auth-retry'
import { forgetSignIn, requestSignIn } from './auth.svelte'
import { pullMode } from './pull-mode.svelte'
import { PendingEvents } from './pending-events'
import { forgetHistory } from './views/history-store.svelte'
import { forgetSelection } from './views/changes-store'

export type View = 'changes' | 'history'

export type OpState = TrackedOp

export const ui = $state<{
  tabs: RepoInfo[]
  activeId: string | null
  view: Record<string, View>
  status: Record<string, Status | undefined>
  /** Last status load error per repo ('' / undefined = none). Persistent until a load succeeds. */
  statusError: Record<string, string | undefined>
  /** True while the shown status may be outdated (reload pending/in flight, or it failed). */
  statusStale: Record<string, boolean | undefined>
  /** Watcher failure per repo (auto-refresh unavailable). */
  watchError: Record<string, string | undefined>
  /** Remote operation per repo id (opId "" while Start* is still pending). */
  ops: Record<string, OpState | undefined>
  /** True while a commit runs: mark/unmark (stage/unstage) is disabled meanwhile. */
  committing: Record<string, boolean | undefined>
  /** Path of a "will commit" row the last commit failed on (must be unmarked); cleared on the next attempt. */
  commitProblem: Record<string, string | undefined>
  /** Bumped on every repo:changed / manual refresh. */
  version: Record<string, number>
  /** Bumped only when refs/history may have changed (history and branch lists reload on this). */
  refsVersion: Record<string, number>
  git: GitInfo | null
  theme: 'system' | 'dark' | 'light'
}>({
  tabs: [],
  activeId: null,
  view: {},
  status: {},
  statusError: {},
  statusStale: {},
  watchError: {},
  ops: {},
  committing: {},
  commitProblem: {},
  version: {},
  refsVersion: {},
  git: null,
  theme: 'system',
})

export function activeRepo(): RepoInfo | undefined {
  return ui.tabs.find((t) => t.id === ui.activeId)
}

const isOpen = (id: string) => ui.tabs.some((t) => t.id === id)

/** Open repo by id. */
export function repoById(id: string): RepoInfo | undefined {
  return ui.tabs.find((t) => t.id === id)
}

const statusLoader = new Refresher<Status>((id) => api.status(id), {
  start: (id) => {
    ui.statusStale[id] = true
  },
  ok: (id, s, final) => {
    if (!isOpen(id)) return
    ui.status[id] = s
    ui.statusError[id] = undefined
    if (final) ui.statusStale[id] = false
  },
  error: (id, e, final) => {
    if (!isOpen(id)) return
    ui.statusError[id] = errText(e)
    ui.statusStale[id] = true
    void final
  },
})

/**
 * Reload status for a repo. At most one request is in flight; a call made meanwhile
 * schedules exactly one more load after it. Errors land in ui.statusError[id].
 */
export function refresh(id: string): Promise<void> {
  return statusLoader.request(id)
}

/** True when destructive actions must wait: status is outdated, failing or missing. */
export function statusUnsure(id: string): boolean {
  return !ui.status[id] || !!ui.statusStale[id] || !!ui.statusError[id]
}

/** Manual refresh (F5 / toolbar): reloads status, history and branches. */
export function refreshAll(id: string): Promise<void> {
  bump(id, true)
  return refresh(id)
}

function bump(id: string, refs: boolean) {
  ui.version[id] = (ui.version[id] ?? 0) + 1
  if (refs) ui.refsVersion[id] = (ui.refsVersion[id] ?? 0) + 1
}

/** watch:error events that arrived before their repo was registered as a tab. */
const earlyWatchErrors = new PendingEvents<string>()

function setWatchError(id: string, error: string) {
  ui.watchError[id] = error || 'watch failed'
}

/** Register an opened repo (OpenRepo / Checkout result) as a tab and activate it. */
export function addTab(info: RepoInfo) {
  const isNew = !ui.tabs.some((t) => t.id === info.id)
  if (isNew) ui.tabs.push(info)
  ui.view[info.id] ??= 'changes'
  ui.version[info.id] ??= 0
  ui.refsVersion[info.id] ??= 0
  ui.activeId = info.id
  refresh(info.id)
  if (isNew) checkWatch(info.id)
}

/**
 * A watcher can fail before OpenRepo returns (its watch:error then precedes addTab):
 * replay a buffered event and ask the backend for the stored watcher health.
 */
function checkWatch(id: string) {
  const early = earlyWatchErrors.take(id)
  if (early !== undefined) setWatchError(id, early)
  api
    .watchStatus(id)
    .then((err) => {
      if (err && isOpen(id)) setWatchError(id, err)
    })
    .catch(() => {})
}

/** Open a folder as a repo tab; asks which VCS when ambiguous. */
export async function openPath(path: string): Promise<void> {
  if (!path) return
  try {
    addTab(await api.openRepo(path))
  } catch (e) {
    const msg = errText(e)
    if (errorCode(msg) === 'ambiguous_repo') {
      const v = await choose(t('dialog.repoKind.title'), t('dialog.repoKind.message'), [
        { label: t('common.cancel'), value: '' },
        { label: 'SVN', value: 'svn' },
        { label: 'Git', value: 'git', primary: true },
      ])
      if (!v) return
      try {
        addTab(await api.openRepoAs(path, v as 'git' | 'svn'))
      } catch (e2) {
        toast('error', t('toast.openRepoFailed'), errText(e2))
      }
      return
    }
    toast('error', t('toast.openRepoFailed'), msg)
  }
}

export async function openFolderDialog(): Promise<void> {
  try {
    const p = await api.pickFolder()
    if (p) await openPath(p)
  } catch (e) {
    toast('error', t('toast.pickFolderFailed'), errText(e))
  }
}

export function closeTab(id: string) {
  const i = ui.tabs.findIndex((t) => t.id === id)
  if (i < 0) return
  ui.tabs.splice(i, 1)
  delete ui.status[id]
  delete ui.statusError[id]
  delete ui.statusStale[id]
  delete ui.watchError[id]
  delete ui.committing[id]
  delete ui.commitProblem[id]
  earlyWatchErrors.drop(id)
  forgetHistory(id)
  forgetSelection(id)
  statusLoader.forget(id)
  forgetSignIn(id)
  authRetried.delete(id)
  // Drop the op state now; late op events / Start* results of this instance are ignored.
  // The backend cancels the repo's running op itself in CloseRepo (its op:done is ignored).
  ops.close(id)
  if (ui.activeId === id) ui.activeId = ui.tabs[Math.min(i, ui.tabs.length - 1)]?.id ?? null
  api.closeRepo(id)
}

export function applyTheme(theme: 'system' | 'dark' | 'light') {
  ui.theme = theme
  const dark = theme === 'dark' || (theme === 'system' && matchMedia('(prefers-color-scheme: dark)').matches)
  document.documentElement.dataset.theme = dark ? 'dark' : 'light'
}

/** Switch the UI language and persist it in the settings. */
export async function setLanguage(lang: Lang): Promise<void> {
  applyLanguage(lang)
  try {
    await api.setLanguage(lang)
  } catch (e) {
    toast('error', t('toast.languageSaveFailed'), errText(e))
  }
}

let started = false
/** Call once from App.svelte onMount. */
export async function startApp() {
  if (started) return
  started = true
  onEvent('repo:changed', (p) => {
    if (!isOpen(p.repoId)) return
    // Older backends sent no `refs`: treat a missing flag as "may have changed".
    bump(p.repoId, p.refs !== false)
    refresh(p.repoId)
  })
  onEvent('watch:error', (p) => {
    if (isOpen(p.repoId)) setWatchError(p.repoId, p.error)
    else earlyWatchErrors.put(p.repoId, p.error)
  })
  onEvent('op:progress', (p) => ops.progress(p))
  onEvent('op:done', (p) => ops.done(p))
  matchMedia('(prefers-color-scheme: dark)').addEventListener('change', () => {
    if (ui.theme === 'system') applyTheme('system')
  })

  try {
    const s = await api.getSettings()
    applyLanguage(s.language === 'en' ? 'en' : 'vi')
    applyTheme((s.theme as any) || 'system')
  } catch {
    applyTheme('system')
  }
  ui.git = await api.gitInfo().catch(() => null)
  const tabs = await api.restoreTabs().catch(() => [])
  for (const t of tabs ?? []) addTab(t)
  if (tabs?.length) ui.activeId = tabs[0].id
}

/** Display name of a remote operation ("Fetch", "Pull", "Push"; SVN: "Check for updates", "Update"). */
export function opName(kind: string, repoId?: string): string {
  if (kind !== 'fetch' && kind !== 'pull' && kind !== 'push') return kind
  return t(vcsLabels(repoId ? repoById(repoId) : activeRepo())[kind])
}

/** Repos whose current op is the one retry after an SVN sign-in (a second auth failure is just shown). */
const authRetried = new Set<string>()

function opFinished(p: DoneEvent) {
  const name = opName(p.kind, p.repoId)
  const retried = authRetried.delete(p.repoId)
  const url = p.error ? authRequiredUrl(p.error) : null
  if (url !== null && !retried && isOpen(p.repoId) && (p.kind === 'fetch' || p.kind === 'pull')) {
    void retryAfterSignIn(p, url, name)
    return
  }
  if (p.error === 'canceled') toast('info', t('ops.canceled', { name }))
  else if (p.error) toast('error', t('ops.failed', { name }), p.error)
  else if (repoById(p.repoId)?.kind === 'svn' && p.kind === 'fetch') {
    // SVN check for updates: say what was found once the status (out-of-date count) is reloaded.
    const id = p.repoId
    refresh(id).finally(() => {
      const sum = isOpen(id) && !ui.statusError[id] ? updateCheckSummary(repoById(id), p.kind, ui.status[id]?.behind) : null
      toast('success', t('ops.done', { name }), sum ? tn(sum[0], sum[1]) : undefined)
    })
  } else toast('success', t('ops.done', { name }))
}

/** An SVN op failed with svn_auth_required: ask for credentials, then start the same op once more. */
async function retryAfterSignIn(p: DoneEvent, url: string, name: string) {
  const ok = await requestSignIn(p.repoId, url, { background: false })
  if (!ok || !isOpen(p.repoId)) {
    toast('error', t('ops.failed', { name }), p.error)
    return
  }
  const kind = p.kind as OpKind
  authRetried.add(p.repoId)
  try {
    const started = await startOp(p.repoId, kind, kind === 'pull' ? { rebase: pullMode.value === 'rebase' && repoCaps(repoById(p.repoId)).rebase } : {})
    if (!started) authRetried.delete(p.repoId)
  } catch (e) {
    authRetried.delete(p.repoId)
    toast('error', t('ops.failed', { name }), errText(e))
  }
}

/** Remote-op bookkeeping (see ops-tracker.ts); mirrors its state into ui.ops. */
const ops = new OpsTracker({
  set: (id, op) => {
    ui.ops[id] = op
  },
  done: opFinished,
})

function alreadyRunning(kind: string, repoId: string) {
  toast('info', t('ops.alreadyRunning', { name: opName(kind, repoId) }))
}

/**
 * Start a remote op for a repo and track it in ui.ops. The repo is reserved synchronously,
 * so repeated calls before Start* returns are refused. Returns false when nothing started.
 * Throws when Start* itself fails.
 */
export async function startOp(id: string, kind: OpKind, opts: { rebase?: boolean; force?: boolean } = {}): Promise<boolean> {
  const r = ops.reserve(id, kind)
  if (!r) {
    alreadyRunning(ops.get(id)?.kind ?? kind, id)
    return false
  }
  let opId: string
  try {
    opId =
      kind === 'fetch' ? await api.startFetch(id) : kind === 'pull' ? await api.startPull(id, !!opts.rebase) : await api.startPush(id, !!opts.force)
  } catch (e) {
    ops.fail(r)
    throw e
  }
  const res = ops.resolve(r, opId)
  if (res.status === 'busy') {
    alreadyRunning(kind, id)
    return false
  }
  if (res.status === 'tracked' && res.cancel) api.cancelOp(opId).catch(() => {})
  return res.status === 'tracked' || res.status === 'done'
}

/** Cancel the repo's remote op (deferred until Start* returns when still pending). */
export async function cancelOp(id: string): Promise<void> {
  const opId = ops.requestCancel(id)
  if (opId) await api.cancelOp(opId)
}
