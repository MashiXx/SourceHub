// Global UI state shared by all views.
import { api, errText, onEvent, type GitInfo, type OpDone, type OpProgress, type RepoChanged, type RepoInfo, type Status } from './api'
import { choose } from './dialogs.svelte'
import { toast } from './toast.svelte'
import { applyLanguage, t, type Lang } from './i18n/index.svelte'

export type View = 'changes' | 'history'

export interface OpState { opId: string; kind: 'fetch' | 'pull' | 'push'; line: string }

export const ui = $state<{
  tabs: RepoInfo[]
  activeId: string | null
  view: Record<string, View>
  status: Record<string, Status | undefined>
  /** Running remote operation per repo id. */
  ops: Record<string, OpState | undefined>
  /** Bumped on every repo:changed so views can reload (history, branches). */
  version: Record<string, number>
  git: GitInfo | null
  theme: 'system' | 'dark' | 'light'
}>({ tabs: [], activeId: null, view: {}, status: {}, ops: {}, version: {}, git: null, theme: 'system' })

export function activeRepo(): RepoInfo | undefined {
  return ui.tabs.find((t) => t.id === ui.activeId)
}

const inflight = new Map<string, Promise<void>>()

/** Reload status for a repo (coalesces concurrent calls). */
export function refresh(id: string): Promise<void> {
  const cur = inflight.get(id)
  if (cur) return cur
  const p = api
    .status(id)
    .then((s) => {
      ui.status[id] = s
    })
    .catch((e) => console.warn('status failed', id, errText(e)))
    .finally(() => inflight.delete(id))
  inflight.set(id, p)
  return p
}

function addTab(info: RepoInfo) {
  if (!ui.tabs.some((t) => t.id === info.id)) ui.tabs.push(info)
  ui.view[info.id] ??= 'changes'
  ui.version[info.id] ??= 0
  ui.activeId = info.id
  refresh(info.id)
}

/** Open a folder as a repo tab; asks which VCS when ambiguous. */
export async function openPath(path: string): Promise<void> {
  if (!path) return
  try {
    addTab(await api.openRepo(path))
  } catch (e) {
    const msg = errText(e)
    if (msg.startsWith('ambiguous:')) {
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
  onEvent<RepoChanged>('repo:changed', (p) => {
    ui.version[p.repoId] = (ui.version[p.repoId] ?? 0) + 1
    refresh(p.repoId)
  })
  onEvent<OpProgress>('op:progress', (p) => {
    const op = ui.ops[p.repoId]
    if (op && op.opId === p.opId) op.line = p.line
  })
  onEvent<OpDone>('op:done', (p) => {
    const op = ui.ops[p.repoId]
    if (op && op.opId === p.opId) ui.ops[p.repoId] = undefined
    const name = opName(p.kind)
    if (p.error === 'canceled') toast('info', t('ops.canceled', { name }))
    else if (p.error) toast('error', t('ops.failed', { name }), p.error)
    else toast('success', t('ops.done', { name }))
  })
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

/** Display name of a remote operation ("Fetch", "Pull", "Push"). */
export function opName(kind: string): string {
  return kind === 'fetch' || kind === 'pull' || kind === 'push' ? t(`ops.${kind}`) : kind
}

/** Start a remote op for a repo and track it in ui.ops. */
export async function startOp(id: string, kind: 'fetch' | 'pull' | 'push', opts: { rebase?: boolean; force?: boolean } = {}) {
  if (ui.ops[id]) return
  const opId =
    kind === 'fetch' ? await api.startFetch(id) : kind === 'pull' ? await api.startPull(id, !!opts.rebase) : await api.startPush(id, !!opts.force)
  // op:done may already have arrived for very fast failures; only track if not.
  ui.ops[id] = { opId, kind, line: '' }
}
