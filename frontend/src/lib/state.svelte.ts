// Global UI state shared by all views.
import { api, errText, onEvent, type GitInfo, type RepoInfo, type Status } from './api'
import { choose, confirm } from './dialogs.svelte'
import { withAutoStash } from './auto-stash'
import { toast } from './toast.svelte'
import { applyLanguage, errorCode, t, tn, translateError, type Lang } from './i18n/index.svelte'
import { OpsTracker, type DoneEvent, type OpKind, type TrackedOp } from './ops-tracker'
import { Refresher } from './refresher'
import { repoCaps, updateCheckSummary, vcsLabels } from './vcs-ui'
import { authRequiredUrl } from './auth-retry'
import { forgetSignIn, requestSignIn, setGenerationLookup } from './auth.svelte'
import { MutationGate, type MutationKind } from './mutation'
import { pullMode } from './pull-mode.svelte'
import { PendingEvents } from './pending-events'
import { forgetHistory } from './views/history-store.svelte'
import { forgetSelection } from './views/changes-store.svelte'
import { forgetStashes } from './stash.svelte'
import { forgetExtras } from './git-extras.svelte'
import { forgetMergeEditor } from './merge-editor.svelte'
import { forgetFileViews } from './file-views.svelte'
import { forgetBrowser } from './repo-browser.svelte'
import { forgetGraph } from './rev-graph.svelte'
import { forgetExplorer } from './explorer.svelte'
import { operationOf } from './operation'

export type View = 'changes' | 'history' | 'stash' | 'merge' | 'fileHistory' | 'blame' | 'repoBrowser' | 'revGraph' | 'explorer'

export type OpState = TrackedOp

const CONSOLE_KEY = 'sh.consoleOpen'

export const ui = $state<{
  tabs: RepoInfo[]
  activeId: string | null
  view: Record<string, View>
  status: Record<string, Status | undefined>
  /** Last status load error per repo ('' / undefined = none). Persistent until a load succeeds. */
  statusError: Record<string, string | undefined>
  /** True while the shown status may be outdated (reload pending/in flight, or it failed). */
  statusStale: Record<string, boolean | undefined>
  /** Watcher failure per repo: code watch_failed (auto-refresh off) or watch_degraded (limited). */
  watchError: Record<string, string | undefined>
  /** The watcher health check itself failed (auto-refresh state unknown). */
  watchUnknown: Record<string, string | undefined>
  /** The repo's running local mutation (stage/unstage/discard/commit/…); see mutation.ts. */
  mutation: Record<string, MutationKind | undefined>
  /** Remote operation per repo id (opId "" while Start* is still pending). */
  ops: Record<string, OpState | undefined>
  /** The repo's last finished remote operation (status bar: "Update completed · 2 minutes ago"). */
  lastOp: Record<string, LastOp | undefined>
  /** Path of a "will commit" row the last commit failed on (must be unmarked); cleared on the next attempt. */
  commitProblem: Record<string, string | undefined>
  /** Bumped on every repo:changed / manual refresh. */
  version: Record<string, number>
  /** Bumped only when refs/history may have changed (history and branch lists reload on this). */
  refsVersion: Record<string, number>
  git: GitInfo | null
  theme: 'system' | 'dark' | 'light'
  /** Console panel shown (View › Console, Ctrl+Shift+Y); persisted like the zoom. */
  consoleOpen: boolean
}>({
  tabs: [],
  activeId: null,
  view: {},
  status: {},
  statusError: {},
  statusStale: {},
  watchError: {},
  watchUnknown: {},
  mutation: {},
  ops: {},
  lastOp: {},
  commitProblem: {},
  version: {},
  refsVersion: {},
  git: null,
  theme: 'system',
  consoleOpen: storedFlag(CONSOLE_KEY),
})

function storedFlag(key: string): boolean {
  try {
    return globalThis.localStorage?.getItem(key) === '1'
  } catch {
    return false
  }
}

export function setConsoleOpen(open: boolean) {
  ui.consoleOpen = open
  try {
    localStorage.setItem(CONSOLE_KEY, open ? '1' : '0')
  } catch {
    /* storage unavailable */
  }
}

export function activeRepo(): RepoInfo | undefined {
  return ui.tabs.find((t) => t.id === ui.activeId)
}

const isOpen = (id: string) => ui.tabs.some((t) => t.id === id)

/**
 * Backend generation of the open tab (RepoInfo.generation; changes on every reopen of the
 * same id), or undefined when the tab is closed. Async flows capture it when they start
 * and drop their completion when isCurrent() no longer holds.
 */
export function tabGeneration(id: string): number | undefined {
  return ui.tabs.find((t) => t.id === id)?.generation
}

/** True while the tab is open and is still the instance with generation `gen`. */
export function isCurrent(id: string, gen: number | undefined): boolean {
  const g = tabGeneration(id)
  return g !== undefined && g === gen
}

setGenerationLookup(tabGeneration)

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
  const next = error || 'watch failed'
  // A full failure is not downgraded to "limited" by a later degraded report.
  if (errorCode(ui.watchError[id] ?? '') === 'watch_failed' && errorCode(next) === 'watch_degraded') return
  ui.watchError[id] = next
  ui.watchUnknown[id] = undefined
}

type TabAdded = (info: RepoInfo, isNew: boolean, restore: boolean) => void
const tabAddedHooks: TabAdded[] = []
/** Runs `fn` after every addTab (the project list notes opened repos and keeps the open limit). */
export function onTabAdded(fn: TabAdded) {
  tabAddedHooks.push(fn)
}

/**
 * Register an opened repo (OpenRepo / Checkout result) as a tab and activate it.
 * `restore`: the tab is one restored at startup (not a new open by the user).
 */
export function addTab(info: RepoInfo, restore = false) {
  const i = ui.tabs.findIndex((t) => t.id === info.id)
  const isNew = i < 0
  if (isNew) ui.tabs.push(info)
  else if (ui.tabs[i].generation !== info.generation) ui.tabs[i] = info
  ui.view[info.id] ??= 'changes'
  ui.version[info.id] ??= 0
  ui.refsVersion[info.id] ??= 0
  ui.activeId = info.id
  refresh(info.id)
  if (isNew) checkWatch(info.id)
  for (const fn of tabAddedHooks) fn(info, isNew, restore)
}

/**
 * A watcher can fail before OpenRepo returns (its watch:error then precedes addTab):
 * replay a buffered event and ask the backend for the stored watcher health.
 */
function checkWatch(id: string) {
  const early = earlyWatchErrors.take(id)
  if (early !== undefined) setWatchError(id, early)
  const gen = tabGeneration(id)
  api
    .watchStatus(id)
    .then((err) => {
      if (err && isCurrent(id, gen)) setWatchError(id, err)
    })
    .catch((e) => {
      // Don't pretend auto-refresh works: show "status unknown" with manual-refresh guidance.
      if (isCurrent(id, gen) && !ui.watchError[id]) ui.watchUnknown[id] = errText(e) || 'watch status failed'
    })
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

/** File > Initialize Repository…: pick a folder, `git init` it and open it as a tab. */
export async function initRepoDialog(): Promise<void> {
  let dir = ''
  try {
    dir = await api.pickFolder()
  } catch (e) {
    toast('error', t('toast.pickFolderFailed'), errText(e))
    return
  }
  if (!dir) return
  try {
    const info = await api.initRepo(dir)
    addTab(info)
    toast('success', t('init.done', { name: info.name }))
  } catch (e) {
    toast('error', t('init.failed'), errText(e))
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
  delete ui.watchUnknown[id]
  mutations.forget(id)
  delete ui.mutation[id]
  delete ui.commitProblem[id]
  delete ui.lastOp[id]
  earlyWatchErrors.drop(id)
  forgetHistory(id)
  forgetSelection(id)
  forgetStashes(id)
  forgetExtras(id)
  forgetMergeEditor(id)
  forgetFileViews(id)
  forgetBrowser(id)
  forgetGraph(id)
  forgetExplorer(id)
  statusLoader.forget(id)
  forgetSignIn(id)
  authRetried.delete(id)
  // Drop the op state now; late op events / Start* results of this instance are ignored.
  // The backend cancels the repo's running op itself in CloseRepo (its op:done is ignored).
  ops.close(id)
  // Callers waiting on this tab's pull/push (auto-stash, Synchronize) stop here: a reopened tab's
  // ops are not theirs, and they must not pop a stash or push after it.
  for (const [key, resolve] of waiters) {
    if (key.slice(key.indexOf(':') + 1) !== id) continue
    waiters.delete(key)
    resolve(null)
  }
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

/** Background settings saves (open/close tab) that failed: said once per session (the log keeps it). */
let settingsErrorShown = false
function settingsSaveFailed(error: string) {
  if (settingsErrorShown) return
  settingsErrorShown = true
  toast('error', t('settings.saveFailed'), error)
}

let started = false
/** Startup progress: `settings` once the language and theme are applied (notices are worded then). */
export const boot = $state({ settings: false })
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
  onEvent('settings:error', (p) => settingsSaveFailed(p.error))
  // Repo-less ops (clone, repoId "") are handled by their own dialog, not the per-repo tracker.
  onEvent('op:progress', (p) => p.repoId && ops.progress(p))
  onEvent('op:done', (p) => p.repoId && ops.done(p as DoneEvent))
  matchMedia('(prefers-color-scheme: dark)').addEventListener('change', () => {
    if (ui.theme === 'system') applyTheme('system')
  })

  try {
    const s = await api.getSettings()
    applyLanguage(s.language === 'vi' ? 'vi' : 'en')
    applyTheme((s.theme as any) || 'system')
  } catch {
    applyTheme('system')
  }
  boot.settings = true
  api
    .settingsNotice()
    .then((n) => {
      if (n?.backupPath) toast('error', t('settings.corrupt'), t('settings.corruptDetail', { path: n.backupPath }))
      else if (n?.readOnly) toast('error', t('settings.readOnly'), n.readError || undefined)
    })
    .catch(() => {})
  ui.git = await api.gitInfo().catch(() => null)
  const tabs = await api.restoreTabs().catch(() => [])
  for (const t of tabs ?? []) addTab(t, true)
  if (tabs?.length) ui.activeId = tabs[0].id
}

/** Display name of a remote operation ("Fetch", "Pull", "Push"; SVN: "Check for updates", "Update"). */
export function opName(kind: string, repoId?: string): string {
  if (kind === 'update') return t('ops.svn.updateRev')
  if (kind === 'switch') return t('ops.svn.switch')
  if (kind === 'merge') return t('ops.svn.merge')
  if (kind === 'submodule') return t('ops.submodule')
  if (kind === 'lfs') return t('ops.lfs')
  if (kind !== 'fetch' && kind !== 'pull' && kind !== 'push') return kind
  return t(vcsLabels(repoId ? repoById(repoId) : activeRepo())[kind])
}

/** Arguments of each repo's running update / switch / merge (a sign-in retry starts the same op again). */
export interface OpArgs { rev?: string; url?: string; src?: string; mode?: 'range' | 'auto'; revs?: string; paths?: string[]; init?: boolean }
const opArgs = new Map<string, OpArgs>()

/** Repos whose current op is the one retry after an SVN sign-in (a second auth failure is just shown). */
const authRetried = new Set<string>()

/** A finished remote operation, as the status bar shows it. `at` is unix seconds. */
export interface LastOp { kind: string; outcome: 'ok' | 'error' | 'canceled'; at: number; error?: string }

function recordLastOp(p: DoneEvent) {
  if (!isOpen(p.repoId)) return
  ui.lastOp[p.repoId] = {
    kind: p.kind,
    outcome: p.error === 'canceled' ? 'canceled' : p.error ? 'error' : 'ok',
    at: Math.floor(Date.now() / 1000),
    error: p.error && p.error !== 'canceled' ? p.error : undefined,
  }
}

/**
 * Runs a caller drives to the end (auto-stash, Synchronize), keyed by kind+repo: resolved with the
 * op's error ('' on success), or null when the tab was closed (closeTab).
 */
const waiters = new Map<string, (error: string | null) => void>()
const waiterKey = (kind: string, id: string) => `${kind}:${id}`

/**
 * How a pull/push a caller waited for ended without an error: 'done'; 'refused' (it did not start —
 * startOp already said why); 'canceled' (by the user — said here); 'closed' (the tab was closed —
 * nothing to say). Callers toast none of these again and go no further unless 'done'.
 */
export type OpWait = 'done' | 'refused' | 'canceled' | 'closed'

/** Start a pull/push and wait for it to finish; throws the op's error (or when Start* failed). */
export async function opAndWait(id: string, kind: 'pull' | 'push', opts: { rebase?: boolean } = {}): Promise<OpWait> {
  const key = waiterKey(kind, id)
  let resolve!: (error: string | null) => void
  const done = new Promise<string | null>((r) => (resolve = r))
  waiters.set(key, resolve)
  const drop = () => waiters.get(key) === resolve && waiters.delete(key)
  let started: boolean
  try {
    started = await startOp(id, kind, opts)
  } catch (e) {
    drop()
    throw e
  }
  if (!started) {
    drop()
    return 'refused'
  }
  const err = await done
  if (err === null) return 'closed'
  if (err === 'canceled') {
    toast('info', t('ops.canceled', { name: opName(kind, id) }))
    return 'canceled'
  }
  if (err) throw new Error(err)
  return 'done'
}

const pullAndWait = (id: string, rebase: boolean) => opAndWait(id, 'pull', { rebase })

/** A pull blocked by local changes: ask, then stash, pull again and restore (nothing is lost when a step fails). */
async function offerStashPull(p: DoneEvent) {
  const repo = repoById(p.repoId)
  if (!repo || refuseDuringOperation(p.repoId)) return
  const gen = tabGeneration(p.repoId)
  const go = await confirm({
    title: t('refs.autoStash.title'),
    message: t('pull.autoStash.message'),
    okLabel: t('pull.autoStash.ok'),
  })
  if (!go || !isCurrent(p.repoId, gen)) return
  const name = opName('pull', p.repoId)
  try {
    const rebase = pullMode.value === 'rebase' && repoCaps(repo).rebase
    if ((await withAutoStash(repo, { stash: 'pull', label: name }, () => pullAndWait(p.repoId, rebase))) === 'done') toast('success', t('ops.done', { name }))
  } catch (e) {
    toast('error', t('ops.failed', { name }), translateError(errText(e)))
  }
}

function opFinished(p: DoneEvent) {
  const waiter = waiters.get(waiterKey(p.kind, p.repoId))
  if (waiter) {
    waiters.delete(waiterKey(p.kind, p.repoId))
    recordLastOp(p)
    waiter(p.error)
    return
  }
  const name = opName(p.kind, p.repoId)
  if (p.kind === 'pull' && p.error && errorCode(p.error) === 'pull_would_overwrite' && isOpen(p.repoId) && repoCaps(repoById(p.repoId)).stash) {
    recordLastOp(p)
    void offerStashPull(p)
    return
  }
  const retried = authRetried.delete(p.repoId)
  const url = p.error ? authRequiredUrl(p.error) : null
  if (url !== null && !retried && isOpen(p.repoId) && (p.kind === 'fetch' || p.kind === 'pull' || p.kind === 'update' || p.kind === 'switch' || p.kind === 'merge')) {
    void retryAfterSignIn(p, url, name)
    return
  }
  recordLastOp(p)
  if (p.error === 'canceled') toast('info', t('ops.canceled', { name }))
  else if (p.error) toast('error', t('ops.failed', { name }), p.error)
  else if (repoById(p.repoId)?.kind === 'svn' && p.kind === 'fetch') {
    // SVN check for updates: say what was found once the status (out-of-date count) is reloaded.
    // Nothing is said if the tab was closed (or closed and reopened) meanwhile.
    const id = p.repoId
    const gen = tabGeneration(id)
    refresh(id).finally(() => {
      if (!isCurrent(id, gen)) return
      const sum = !ui.statusError[id] ? updateCheckSummary(repoById(id), p.kind, ui.status[id]?.behind) : null
      toast('success', t('ops.done', { name }), sum ? tn(sum[0], sum[1]) : undefined)
    })
  } else if (p.kind === 'update' || p.kind === 'switch' || p.kind === 'merge') {
    // Conflicts are postponed by the update / switch / merge: say how many files now need the merge editor.
    const id = p.repoId
    const gen = tabGeneration(id)
    refresh(id).finally(() => {
      if (!isCurrent(id, gen)) return
      const n = ui.statusError[id] ? 0 : (ui.status[id]?.unstaged ?? []).filter((f) => f.kind === 'conflicted').length
      toast('success', t('ops.done', { name }), n ? tn('ops.svn.updateConflicts', n) : undefined)
    })
  } else toast('success', t('ops.done', { name }))
}

/** An SVN op failed with svn_auth_required: ask for credentials, then start the same op once more. */
async function retryAfterSignIn(p: DoneEvent, url: string, name: string) {
  const gen = tabGeneration(p.repoId)
  const ok = await requestSignIn(p.repoId, url, { background: false })
  if (!isCurrent(p.repoId, gen)) return // tab closed or reopened: this op's news is stale
  if (!ok) {
    recordLastOp(p)
    toast('error', t('ops.failed', { name }), p.error)
    return
  }
  const kind = p.kind as OpKind
  authRetried.add(p.repoId)
  try {
    const started = await startOp(
      p.repoId,
      kind,
      kind === 'pull' ? { rebase: pullMode.value === 'rebase' && repoCaps(repoById(p.repoId)).rebase } : kind === 'update' || kind === 'switch' || kind === 'merge' ? (opArgs.get(p.repoId) ?? {}) : {},
    )
    if (!started) authRetried.delete(p.repoId)
  } catch (e) {
    authRetried.delete(p.repoId)
    toast('error', t('ops.failed', { name }), errText(e))
  }
}

/** Per-repo local mutation reservation (see mutation.ts); mirrored into ui.mutation. */
const mutations = new MutationGate((id, kind) => {
  if (kind || isOpen(id)) ui.mutation[id] = kind
})

/** The repo's running local mutation, if any. */
export function mutationOf(id: string): MutationKind | undefined {
  return mutations.get(id)
}

/** Status-bar text of a running mutation ("Staging…" / "Marking…" for SVN, …). */
export function mutationLabel(id: string, kind: MutationKind): string {
  const svn = repoById(id)?.kind === 'svn'
  if (kind === 'staging') return t(svn ? 'mutation.marking' : 'mutation.staging')
  if (kind === 'unstaging') return t(svn ? 'mutation.unmarking' : 'mutation.unstaging')
  return t(`mutation.${kind}`)
}

/**
 * Run a local mutation of a repo under its single reservation: refused (with a short
 * notice, unless `quiet`) while another one runs; the reservation is held until the
 * follow-up status refresh finished. Errors of `fn` propagate.
 * Returns false when it did not run.
 */
export async function runMutation(
  id: string,
  kind: MutationKind,
  fn: () => Promise<unknown>,
  opts: { quiet?: boolean } = {},
): Promise<boolean> {
  const gen = tabGeneration(id)
  const res = await mutations.run(id, kind, fn, () => (isCurrent(id, gen) ? refresh(id) : Promise.resolve()))
  if (!res.ran && !opts.quiet) {
    const cur = mutations.get(id)
    toast('info', t('mutation.busy', { what: cur ? mutationLabel(id, cur) : '' }))
  }
  return res.ran
}

/** Reserve a repo for a mutation whose steps the caller drives (e.g. a dialog in between); null when busy. */
export function reserveMutation(id: string, kind: MutationKind) {
  return mutations.reserve(id, kind)
}

/** Release a reservation from reserveMutation (no-op when the tab was closed meanwhile). */
export function releaseMutation(r: NonNullable<ReturnType<typeof reserveMutation>>) {
  mutations.release(r)
}

/** The repo's stopped merge / rebase / cherry-pick / revert ('' when none). */
export function repoOperation(id: string) {
  return operationOf(ui.status[id])
}

/**
 * While an operation is stopped, pull / merge / rebase / cherry-pick / revert / reset /
 * stash / checkout are refused with a short notice (the banner offers Continue/Skip/Abort).
 * Returns true when refused.
 */
export function refuseDuringOperation(id: string): boolean {
  const op = repoOperation(id)
  if (!op) return false
  toast('info', t('op.blocked', { op: t(`op.name.${op}`) }))
  return true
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
export async function startOp(id: string, kind: OpKind, opts: { rebase?: boolean; force?: boolean } & OpArgs = {}): Promise<boolean> {
  if ((kind === 'pull' || kind === 'update') && refuseDuringOperation(id)) return false
  const r = ops.reserve(id, kind)
  if (!r) {
    alreadyRunning(ops.get(id)?.kind ?? kind, id)
    return false
  }
  let opId: string
  try {
    if (kind === 'update' || kind === 'switch' || kind === 'merge') opArgs.set(id, { rev: opts.rev, url: opts.url, src: opts.src, mode: opts.mode, revs: opts.revs })
    opId =
      kind === 'fetch'
        ? await api.startFetch(id)
        : kind === 'pull'
          ? await api.startPull(id, !!opts.rebase)
          : kind === 'update'
            ? await api.startUpdate(id, opts.rev ?? '')
            : kind === 'switch'
              ? await api.startSwitch(id, opts.url ?? '', opts.rev ?? '')
              : kind === 'merge'
                ? await api.startSvnMerge(id, opts.src ?? '', opts.mode ?? 'auto', opts.revs ?? '')
                : kind === 'submodule'
                  ? await api.startSubmoduleUpdate(id, opts.paths ?? [], !!opts.init)
                  : kind === 'lfs'
                    ? await api.startLFSPull(id)
                    : await api.startPush(id, !!opts.force)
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
