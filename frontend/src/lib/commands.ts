// Single command registry used by the menu bar, the global keyboard handler and the
// Keyboard Shortcuts dialog. Labels are i18n keys (see i18n/menu-messages.ts).
import { tick } from 'svelte'
import * as Runtime from '../../wailsjs/runtime/runtime'
import { isMac, platform, type OS } from './platform'
import { api, errText } from './api'
import { dialog } from './dialogs.svelte'
import { diffMode, setDiffMode } from './diff-mode.svelte'
import { i18n, t, type Lang } from './i18n/index.svelte'
import { activeRepo, applyTheme, closeTab, isCurrent, opName, initRepoDialog, openFolderDialog, refreshAll, runMutation, setConsoleOpen, setLanguage, startOp, tabGeneration, ui } from './state.svelte'
import { pullMode } from './pull-mode.svelte'
import { canSynchronize, pullRebaseFlag, synchronize } from './sync'
import { toast } from './toast.svelte'
import { hasPullModes, repoCaps, vcsLabels } from './vcs-ui'
import { openRefDialog } from './ref-actions.svelte'
import { applyStash, openStashDialog, stashState } from './stash.svelte'
import { extras, lfsAvailable, lfsPull, openExtrasDialog, updateSubmodules } from './git-extras.svelte'
import { lineTargets } from './line-selection.svelte'
import { copyText } from './clipboard'
import { abortOp, continueOp, historySelection, openInteractiveRebase, opLabel, skipOp } from './history-edit.svelte'
import { operationBanner } from './operation'
import { conflictedFiles, openConflict } from './merge-editor.svelte'
import { activeFocus, canBlameKind, openBlame, openFileHistory } from './file-views.svelte'
import { mergeTargets } from './merge-targets.svelte'
import { openUpdateDialog } from './file-ops.svelte'
import { openSvnDialog, type SvnDialogMode } from './svn-ops.svelte'
import type { LineAction } from './components/line-select'
import { projects, setNav } from './projects.svelte'
import { dock } from './dock/dock.svelte'
import { pickView } from './dock/keep.svelte'
import { PANEL_IDS, PRESET_NAMES, type PanelId } from './dock/layouts'
import { activeSaved, applySaved, openLayoutDialog, savedNames } from './dock/saved-layouts.svelte'
import { dockLock, toggleDockLock } from './dock/lock.svelte'

export type MenuId = 'file' | 'edit' | 'view' | 'repo' | 'window' | 'help'
export type PaletteMode = 'commands' | 'branches' | 'projects' | 'move'

export interface Command {
  id: string
  labelKey: string
  /** Overrides t(labelKey) for the menu (e.g. "Maximize" vs "Restore"). */
  label?: () => string
  /** The palette's text, for a menu label that needs its submenu for context ("Console" → "Show/Hide Panel: Console"). */
  paletteLabel?: () => string
  /** Display form, e.g. "Ctrl+Shift+K". Matched by matchShortcut. */
  shortcut?: string
  /** Shown in menus/dialog but left to the browser/OS (Ctrl+C in an input, …). */
  native?: boolean
  /** Radio item (check mark column shows a dot-like check when checked). */
  radio?: boolean
  group: MenuId
  run: () => void | Promise<void>
  enabled?: () => boolean
  checked?: () => boolean
  /**
   * Shortcut only active inside that region (e.g. plain "S" in the Local Changes diff); the
   * global handler ignores it, the region calls handleScopedShortcut.
   */
  scope?: 'diff'
}

// ---------------------------------------------------------------- host hooks

/** Hooks filled in by App.svelte / TitleBar.svelte (things that live in components). */
export const host = {
  showShortcuts: () => {},
  showAbout: () => {},
  /** Opens the SVN checkout dialog, optionally with the URL filled in. */
  showCheckout: (_url?: string) => {},
  showClone: (_source?: string) => {},
  showGitHubAccount: () => {},
  showActivity: () => {},
  /**
   * Opens the command palette: the command list, the "Go to branch" list, the "Switch project" list
   * or the "Move panel to…" targets of `panel`.
   */
  showPalette: (_mode: PaletteMode = 'commands', _panel?: PanelId) => {},
  /** True while one of the app's own modal dialogs (shortcuts/about) is open. */
  modalOpen: () => false,
  maximised: false,
}

/** Element that had focus when a menu was opened (Edit menu acts on it). */
export const editTarget: { el: Element | null; selection: string } = { el: null, selection: '' }

export function rememberFocus() {
  editTarget.el = document.activeElement
  editTarget.selection = window.getSelection?.()?.toString() ?? ''
}

// ---------------------------------------------------------------- runtime helpers

/** Calls a Wails window runtime function; ignores the error when the runtime is missing (plain browser). */
function win<T>(fn: () => T): T | undefined {
  try {
    return fn()
  } catch (e) {
    console.warn('window runtime unavailable', e)
    return undefined
  }
}

export const windowCtl = {
  minimise: () => win(() => Runtime.WindowMinimise()),
  toggleMaximise: () => win(() => Runtime.WindowToggleMaximise()),
  close: () => win(() => Runtime.Quit()),
  isMaximised: async () => (await win(() => Runtime.WindowIsMaximised())) ?? false,
  setTitle: (s: string) => win(() => Runtime.WindowSetTitle(s)),
  toggleFullscreen: async () => {
    const fs = await win(() => Runtime.WindowIsFullscreen())
    win(() => (fs ? Runtime.WindowUnfullscreen() : Runtime.WindowFullscreen()))
  },
}


async function readText(): Promise<string> {
  try {
    if ((window as any).runtime?.ClipboardGetText) return await Runtime.ClipboardGetText()
  } catch {
    /* fall through */
  }
  return navigator.clipboard.readText()
}

// ---------------------------------------------------------------- zoom

export const ZOOM_STEPS = [0.8, 0.9, 1, 1.1, 1.2, 1.3, 1.4, 1.5]
const ZOOM_KEY = 'sh.zoom'

export function currentZoom(): number {
  const z = parseFloat(document.documentElement.style.zoom || '1')
  return Number.isFinite(z) && z > 0 ? z : 1
}

export function setZoom(z: number) {
  const v = Math.min(1.5, Math.max(0.8, Math.round(z * 100) / 100))
  document.documentElement.style.zoom = v === 1 ? '' : String(v)
  try {
    localStorage.setItem(ZOOM_KEY, String(v))
  } catch {
    /* storage unavailable */
  }
}

export function applyStoredZoom() {
  const z = parseFloat(localStorage.getItem(ZOOM_KEY) ?? '1')
  if (Number.isFinite(z) && z !== 1) setZoom(z)
}

function stepZoom(dir: 1 | -1) {
  const z = currentZoom()
  const next = dir > 0 ? ZOOM_STEPS.find((s) => s > z + 0.001) : [...ZOOM_STEPS].reverse().find((s) => s < z - 0.001)
  if (next !== undefined) setZoom(next)
}

// ---------------------------------------------------------------- helpers

const repoId = () => activeRepo()?.id ?? null
const hasRepo = () => !!repoId()
const idle = () => {
  const id = repoId()
  return !!id && !ui.ops[id]
}
/** Local mutations (stage/unstage/commit/discard/cleanup/…) run one at a time per repo. */
const noMutation = () => !ui.mutation[repoId() ?? '']
/** No merge/rebase/cherry-pick/revert is stopped in the active repo. */
const noOperation = () => !ui.status[repoId() ?? '']?.operation
/** Banner state of the active repo's stopped operation (null when none). */
const opState = () => {
  const id = repoId()
  return id && idle() ? operationBanner(ui.status[id], !!ui.mutation[id]) : null
}
/** Menu label of a Continue/Skip/Abort command, naming the operation when one is stopped. */
const opCmdLabel = (key: string) => () => {
  const b = opState() ?? operationBanner(ui.status[repoId() ?? ''])
  return b ? t(`${key}Named`, { op: opLabel(b.op) }) : t(key)
}
const withRepo = (fn: (r: NonNullable<ReturnType<typeof activeRepo>>) => unknown) => () => {
  const r = activeRepo()
  if (r) void fn(r)
}
/** Capabilities of the active repo (git defaults when none is open). */
const caps = () => repoCaps(activeRepo())
const labels = () => vcsLabels(activeRepo())
/** The active repo's Local Changes diff line selection, while that view is shown. */
const lineTarget = () => {
  const id = repoId()
  return id && (ui.view[id] ?? 'changes') === 'changes' ? lineTargets[id] : undefined
}
/** The active repo's merge editor navigation, while that view is shown. */
const mergeTarget = () => {
  const id = repoId()
  return id && ui.view[id] === 'merge' ? mergeTargets[id] : undefined
}
const canLines = (a: LineAction) => {
  const l = lineTarget()
  return idle() && noMutation() && !!l && l.count > 0 && l.actions.includes(a) && !l.disabled.includes(a)
}

function cycleTab(step: number) {
  const n = ui.tabs.length
  if (n < 2) return
  const i = ui.tabs.findIndex((t) => t.id === ui.activeId)
  ui.activeId = ui.tabs[(i + step + n) % n].id
}

function svnDialogFor(mode: SvnDialogMode) {
  const id = repoId()
  if (id) openSvnDialog({ repoId: id, mode, target: '' })
}

async function op(kind: 'fetch' | 'pull' | 'push') {
  const id = repoId()
  if (!id) return
  try {
    // startOp reserves the repo synchronously and reports "already running" itself.
    let rebase = false
    if (kind === 'pull') {
      const r = activeRepo()
      const flag = r ? await pullRebaseFlag(r) : false
      if (flag === null) return
      rebase = flag
    }
    await startOp(id, kind, kind === 'pull' ? { rebase } : {})
  } catch (e) {
    toast('error', t('menu.err.op', { name: opName(kind, id) }), errText(e))
  }
}

async function stageAll(stage: boolean) {
  const id = repoId()
  const s = id ? ui.status[id] : undefined
  if (!id || !s) return
  const paths = (stage ? s.unstaged : s.staged)?.map((f) => f.path) ?? []
  if (!paths.length) return
  const gen = tabGeneration(id)
  const l = labels()
  // Shares the repo's one mutation slot with the view's buttons/rows (repeats are refused).
  await runMutation(id, stage ? 'staging' : 'unstaging', async () => {
    try {
      await (stage ? api.stage(id, paths) : api.unstage(id, paths))
    } catch (e) {
      if (isCurrent(id, gen)) toast('error', t(stage ? l.stageFailed : l.unstageFailed), errText(e))
    }
  })
}

async function focusCommit() {
  const id = repoId()
  if (!id) return
  ui.view[id] = 'changes'
  await tick()
  requestAnimationFrame(() => {
    const el = [...document.querySelectorAll<HTMLElement>('[data-commit-message]')].find((e) => e.offsetParent !== null)
    el?.focus()
  })
}

async function cleanup() {
  const id = repoId()
  if (!id) return
  const gen = tabGeneration(id)
  await runMutation(id, 'cleanup', async () => {
    try {
      await api.cleanup(id)
      if (isCurrent(id, gen)) toast('success', t('menu.toast.cleanedUp'))
    } catch (e) {
      if (isCurrent(id, gen)) toast('error', t('menu.err.cleanup'), errText(e))
    } finally {
      if (isCurrent(id, gen)) refreshAll(id) // runMutation awaits the status refresh itself
    }
  })
}

function isEditable(el: Element | null): el is HTMLElement {
  if (!el) return false
  if (el instanceof HTMLTextAreaElement) return !el.readOnly && !el.disabled
  if (el instanceof HTMLInputElement) {
    const textTypes = ['text', 'search', 'url', 'tel', 'email', 'password', 'number', '']
    return textTypes.includes(el.type) && !el.readOnly && !el.disabled
  }
  return (el as HTMLElement).isContentEditable
}

const canEdit = () => isEditable(editTarget.el)

async function edit(cmd: 'undo' | 'redo' | 'cut' | 'copy' | 'paste' | 'selectAll') {
  const el = editTarget.el as HTMLElement | null
  if (cmd === 'copy' && !isEditable(el)) {
    if (editTarget.selection) await copyText(editTarget.selection).catch(() => {})
    return
  }
  if (!isEditable(el)) return
  el.focus()
  if (cmd === 'paste') {
    try {
      const text = await readText()
      if (text) document.execCommand('insertText', false, text)
    } catch (e) {
      toast('error', t('menu.err.paste'), errText(e))
    }
    return
  }
  document.execCommand(cmd)
}

async function repoAction(kind: 'explorer' | 'terminal' | 'copy') {
  const r = activeRepo()
  if (!r) return
  try {
    if (kind === 'explorer') await api.openInExplorer(r.id)
    else if (kind === 'terminal') await api.openInTerminal(r.id)
    else {
      await copyText(r.root)
      toast('success', t('menu.toast.pathCopied'), r.root)
    }
  } catch (e) {
    toast('error', t(`menu.err.${kind}`), errText(e))
  }
}

function setThemeCmd(th: 'system' | 'dark' | 'light') {
  applyTheme(th)
  api.setTheme(th).catch((e) => toast('error', t('theme.saveFailed'), errText(e)))
}

// ---------------------------------------------------------------- dock panels and layouts

const panelName = (id: PanelId) => t(`dock.panel.${id}`)
/** The projects panel only exists in list navigation (spec §8.3). */
const panelAvailable = (id: PanelId) => id !== 'projects' || projects.nav === 'list'

/**
 * View ▸ Console / Ctrl+Shift+Y. While another group is maximized the console (in the layout, but
 * behind it) is brought back on screen rather than closed.
 */
function toggleConsole() {
  // With no repo open the dock is hidden and the welcome screen shows the console: only the flag counts.
  if (ui.activeId && dock.behindMaximized('console')) dock.show('console')
  else setConsoleOpen(!ui.consoleOpen)
}

/** The panel the user is in: the one focused before the menu / palette opened. */
const userPanel = () => dock.focusedPanel(editTarget.el?.isConnected ? editTarget.el : typeof document !== 'undefined' ? document.activeElement : null)

const dockCommands: Command[] = [
  ...PRESET_NAMES.map((n): Command => ({
    id: `view.preset.${n}`, group: 'view', labelKey: `cmd.view.preset.${n}`, radio: true,
    paletteLabel: () => t('cmd.view.preset.apply', { name: t(`cmd.view.preset.${n}`) }),
    checked: () => dock.state.active === `preset:${n}`, run: () => dock.applyPreset(n),
  })),
  { id: 'view.layout.saveAs', group: 'view', labelKey: 'cmd.view.layout.saveAs', run: () => openLayoutDialog('save') },
  { id: 'view.layout.manage', group: 'view', labelKey: 'cmd.view.layout.manage', enabled: () => savedNames().length > 0, run: () => openLayoutDialog('manage') },
  { id: 'view.layout.reset', group: 'view', labelKey: 'cmd.view.layout.reset', run: () => dock.reset() },
  { id: 'view.layout.lock', group: 'view', labelKey: 'cmd.view.layout.lock', checked: () => dockLock.on, run: toggleDockLock },
  ...PANEL_IDS.map((id): Command => ({
    id: `view.panel.${id}`, group: 'view', labelKey: 'cmd.view.panel.toggle',
    label: () => panelName(id), paletteLabel: () => t('cmd.view.panel.toggleNamed', { name: panelName(id) }),
    enabled: () => panelAvailable(id), checked: () => dock.isVisible(id), run: () => dock.toggle(id),
  })),
  {
    id: 'view.panels.showAll', group: 'view', labelKey: 'cmd.view.panels.showAll',
    run: () => dock.showAll(PANEL_IDS.filter((id) => !panelAvailable(id))),
  },
  { id: 'view.panels.reset', group: 'view', labelKey: 'cmd.view.panels.reset', run: () => dock.reset() },
  {
    id: 'view.maximizePanel', group: 'view', labelKey: 'cmd.view.panel.maximize',
    label: () => t(dock.maximized() ? 'cmd.view.panel.restore' : 'cmd.view.panel.maximize'),
    enabled: () => dock.maximized() || !!userPanel(),
    run: () => {
      if (dock.maximized()) dock.exitMaximized()
      else {
        const id = userPanel()
        if (id) dock.toggleMaximize(id)
      }
    },
  },
  // Palette only: "Move panel … to…" lists the targets (spec §5.4, keyboard alternative to dragging).
  ...PANEL_IDS.map((id): Command => ({
    id: `view.move.${id}`, group: 'view', labelKey: 'cmd.view.move', label: () => t('cmd.view.moveNamed', { name: panelName(id) }),
    enabled: () => !dockLock.on && dock.moveTargets(id).length > 0, run: () => host.showPalette('move', id),
  })),
]

// ---------------------------------------------------------------- registry

export const commands: Command[] = [
  // File
  { id: 'file.open', group: 'file', labelKey: 'cmd.file.open', shortcut: 'Ctrl+O', run: openFolderDialog },
  { id: 'file.clone', group: 'file', labelKey: 'cmd.file.clone', run: () => host.showClone() },
  { id: 'file.cloneGithub', group: 'file', labelKey: 'cmd.file.cloneGithub', run: () => host.showClone('github') },
  { id: 'file.githubAccount', group: 'file', labelKey: 'cmd.file.githubAccount', run: () => host.showGitHubAccount() },
  { id: 'file.init', group: 'file', labelKey: 'cmd.file.init', run: () => void initRepoDialog() },
  { id: 'file.checkoutSvn', group: 'file', labelKey: 'cmd.file.checkoutSvn', run: () => host.showCheckout() },
  { id: 'file.closeTab', group: 'file', labelKey: 'cmd.file.closeTab', shortcut: 'Ctrl+W', enabled: hasRepo, run: () => { const id = repoId(); if (id) closeTab(id) } },
  { id: 'file.exit', group: 'file', labelKey: 'cmd.file.exit', shortcut: 'Alt+F4', run: windowCtl.close },

  // Edit — shortcuts are handled natively by the focused input.
  { id: 'edit.undo', group: 'edit', labelKey: 'cmd.edit.undo', shortcut: 'Ctrl+Z', native: true, enabled: canEdit, run: () => edit('undo') },
  { id: 'edit.redo', group: 'edit', labelKey: 'cmd.edit.redo', shortcut: 'Ctrl+Y', native: true, enabled: canEdit, run: () => edit('redo') },
  { id: 'edit.cut', group: 'edit', labelKey: 'cmd.edit.cut', shortcut: 'Ctrl+X', native: true, enabled: canEdit, run: () => edit('cut') },
  { id: 'edit.copy', group: 'edit', labelKey: 'cmd.edit.copy', shortcut: 'Ctrl+C', native: true, enabled: () => canEdit() || !!editTarget.selection, run: () => edit('copy') },
  { id: 'edit.paste', group: 'edit', labelKey: 'cmd.edit.paste', shortcut: 'Ctrl+V', native: true, enabled: canEdit, run: () => edit('paste') },
  { id: 'edit.selectAll', group: 'edit', labelKey: 'cmd.edit.selectAll', shortcut: 'Ctrl+A', native: true, enabled: canEdit, run: () => edit('selectAll') },

  // View
  { id: 'view.changes', group: 'view', labelKey: 'cmd.view.changes', shortcut: 'Ctrl+1', radio: true, enabled: hasRepo, checked: () => !!repoId() && (ui.view[repoId()!] ?? 'changes') === 'changes', run: () => { const id = repoId(); if (id) pickView(id, 'changes') } },
  { id: 'view.repoBrowser', group: 'view', labelKey: 'cmd.view.repoBrowser', radio: true, enabled: () => hasRepo() && caps().repoBrowser, checked: () => !!repoId() && ui.view[repoId()!] === 'repoBrowser', run: () => { const id = repoId(); if (id) pickView(id, 'repoBrowser') } },
  { id: 'view.revGraph', group: 'view', labelKey: 'cmd.view.revGraph', radio: true, enabled: () => hasRepo() && caps().repoBrowser, checked: () => !!repoId() && ui.view[repoId()!] === 'revGraph', run: () => { const id = repoId(); if (id) pickView(id, 'revGraph') } },
  { id: 'view.history', group: 'view', labelKey: 'cmd.view.history', shortcut: 'Ctrl+2', radio: true, enabled: hasRepo, checked: () => !!repoId() && ui.view[repoId()!] === 'history', run: () => { const id = repoId(); if (id) pickView(id, 'history') } },
  { id: 'view.explorer', group: 'view', labelKey: 'cmd.view.explorer', shortcut: 'Ctrl+3', radio: true, enabled: () => hasRepo() && caps().explorer, checked: () => !!repoId() && ui.view[repoId()!] === 'explorer', run: () => { const id = repoId(); if (id) pickView(id, 'explorer') } },
  ...(['system', 'dark', 'light'] as const).map((th): Command => ({
    id: `view.theme.${th}`, group: 'view', labelKey: `cmd.view.theme.${th}`, radio: true, checked: () => ui.theme === th, run: () => setThemeCmd(th),
  })),
  ...(['vi', 'en'] as Lang[]).map((l): Command => ({
    id: `view.lang.${l}`, group: 'view', labelKey: `cmd.view.lang.${l}`, radio: true, checked: () => i18n.lang === l, run: () => setLanguage(l),
  })),
  ...(['split', 'unified'] as const).map((m): Command => ({
    id: `view.diff.${m}`, group: 'view', labelKey: `cmd.view.diff.${m}`, radio: true, checked: () => diffMode.value === m, run: () => setDiffMode(m),
  })),
  // Project navigation: the tab bar or the Projects panel (switching never closes a repo).
  ...(['tabs', 'list'] as const).map((n): Command => ({
    id: `view.nav.${n}`, group: 'view', labelKey: `cmd.view.nav.${n}`, radio: true, checked: () => projects.nav === n, run: () => setNav(n),
  })),
  { id: 'view.console', group: 'view', labelKey: 'cmd.view.console', shortcut: 'Ctrl+Shift+Y', checked: () => ui.consoleOpen, run: toggleConsole },
  ...dockCommands,
  { id: 'view.focusNextPanel', group: 'view', labelKey: 'cmd.view.focusNextPanel', shortcut: 'F6', run: () => dock.focusNext(1) },
  { id: 'view.focusPrevPanel', group: 'view', labelKey: 'cmd.view.focusPrevPanel', shortcut: 'Shift+F6', run: () => dock.focusNext(-1) },
  { id: 'view.zoomIn', group: 'view', labelKey: 'cmd.view.zoomIn', shortcut: 'Ctrl+=', run: () => stepZoom(1) },
  { id: 'view.zoomOut', group: 'view', labelKey: 'cmd.view.zoomOut', shortcut: 'Ctrl+-', run: () => stepZoom(-1) },
  { id: 'view.zoomReset', group: 'view', labelKey: 'cmd.view.zoomReset', shortcut: 'Ctrl+0', run: () => setZoom(1) },
  { id: 'view.fullscreen', group: 'view', labelKey: 'cmd.view.fullscreen', shortcut: 'F11', run: windowCtl.toggleFullscreen },
  { id: 'palette.open', group: 'view', labelKey: 'cmd.palette.open', shortcut: 'Ctrl+Shift+P', run: () => host.showPalette('commands') },
  { id: 'view.refresh', group: 'view', labelKey: 'cmd.view.refresh', shortcut: 'F5', enabled: hasRepo, run: () => { const id = repoId(); if (id) refreshAll(id) } },

  // Repository
  { id: 'repo.fetch', group: 'repo', labelKey: 'cmd.repo.fetch', label: () => t(labels().cmdFetch), shortcut: 'Ctrl+Shift+F', enabled: () => idle() && caps().fetch, run: () => op('fetch') },
  {
    id: 'repo.pull', group: 'repo', labelKey: 'cmd.repo.pull', shortcut: 'Ctrl+Shift+L', enabled: () => idle() && noOperation(), run: () => op('pull'),
    label: () => (hasPullModes(activeRepo()) ? `${t(labels().cmdPull)} (${pullMode.value})` : t(labels().cmdPull)),
  },
  { id: 'repo.sync', group: 'repo', labelKey: 'cmd.repo.sync', enabled: () => idle() && noOperation() && canSynchronize(activeRepo()), run: withRepo(synchronize) },
  { id: 'repo.updateToRev', group: 'repo', labelKey: 'cmd.repo.updateToRev', enabled: () => idle() && noMutation() && noOperation() && caps().updateToRev, run: withRepo((r) => openUpdateDialog(r)) },
  { id: 'repo.push', group: 'repo', labelKey: 'cmd.repo.push', shortcut: 'Ctrl+Shift+K', enabled: () => idle() && caps().push, run: () => op('push') },
  { id: 'repo.stageAll', group: 'repo', labelKey: 'cmd.repo.stageAll', label: () => t(labels().cmdStageAll), shortcut: 'Ctrl+Shift+S', enabled: () => idle() && noMutation() && caps().staging && !!ui.status[repoId()!]?.unstaged?.length, run: () => stageAll(true) },
  { id: 'repo.unstageAll', group: 'repo', labelKey: 'cmd.repo.unstageAll', label: () => t(labels().cmdUnstageAll), shortcut: 'Ctrl+Shift+U', enabled: () => idle() && noMutation() && caps().staging && !!ui.status[repoId()!]?.staged?.length, run: () => stageAll(false) },
  { id: 'repo.commit', group: 'repo', labelKey: 'cmd.repo.commit', shortcut: 'Ctrl+Shift+C', enabled: idle, run: focusCommit },
  // Local Changes diff: selected lines / hunks (Git). Plain-key shortcuts, scoped to the diff.
  { id: 'diff.stageSelection', group: 'repo', labelKey: 'cmd.diff.stageSelection', shortcut: 'S', scope: 'diff', enabled: () => canLines('stage'), run: () => lineTarget()?.run('stage') },
  { id: 'diff.unstageSelection', group: 'repo', labelKey: 'cmd.diff.unstageSelection', shortcut: 'U', scope: 'diff', enabled: () => canLines('unstage'), run: () => lineTarget()?.run('unstage') },
  { id: 'diff.discardSelection', group: 'repo', labelKey: 'cmd.diff.discardSelection', shortcut: 'Delete', scope: 'diff', enabled: () => canLines('discard'), run: () => lineTarget()?.run('discard') },
  { id: 'diff.nextHunk', group: 'repo', labelKey: 'cmd.diff.nextHunk', shortcut: ']', scope: 'diff', enabled: () => !!lineTarget()?.hunks, run: () => lineTarget()?.step(1) },
  { id: 'diff.prevHunk', group: 'repo', labelKey: 'cmd.diff.prevHunk', shortcut: '[', scope: 'diff', enabled: () => !!lineTarget()?.hunks, run: () => lineTarget()?.step(-1) },
  { id: 'repo.newBranch', group: 'repo', labelKey: 'cmd.repo.newBranch', enabled: () => hasRepo() && noMutation() && caps().branchOps, run: () => { const id = repoId(); if (id) openRefDialog({ repoId: id, mode: 'branch', target: '' }) } },
  { id: 'palette.gotoBranch', group: 'repo', labelKey: 'cmd.palette.gotoBranch', shortcut: 'Ctrl+P', enabled: () => hasRepo() && noMutation() && noOperation() && caps().branches && caps().branchOps, run: () => host.showPalette('branches') },
  { id: 'repo.newTag', group: 'repo', labelKey: 'cmd.repo.newTag', enabled: () => hasRepo() && noMutation() && caps().tags, run: () => { const id = repoId(); if (id) openRefDialog({ repoId: id, mode: 'tag', target: '' }) } },
  // SVN: branch / tag from the working copy, switch, merge, properties (dialogs; switch and merge run as ops).
  { id: 'repo.svnBranch', group: 'repo', labelKey: 'cmd.repo.svnBranch', enabled: () => idle() && noMutation() && noOperation() && caps().svnBranch, run: () => svnDialogFor('branch') },
  { id: 'repo.svnTag', group: 'repo', labelKey: 'cmd.repo.svnTag', enabled: () => idle() && noMutation() && noOperation() && caps().svnBranch, run: () => svnDialogFor('tag') },
  { id: 'repo.svnSwitch', group: 'repo', labelKey: 'cmd.repo.svnSwitch', enabled: () => idle() && noMutation() && noOperation() && caps().svnBranch, run: () => svnDialogFor('switch') },
  { id: 'repo.svnMerge', group: 'repo', labelKey: 'cmd.repo.svnMerge', enabled: () => idle() && noMutation() && noOperation() && caps().svnMerge, run: () => svnDialogFor('merge') },
  { id: 'repo.svnProps', group: 'repo', labelKey: 'cmd.repo.svnProps', enabled: () => hasRepo() && noMutation() && caps().properties, run: () => svnDialogFor('props') },
  { id: 'repo.stash', group: 'repo', labelKey: 'cmd.repo.stash', enabled: () => hasRepo() && noMutation() && noOperation() && caps().stash, run: () => { const id = repoId(); if (id) openStashDialog(id) } },
  {
    id: 'repo.stashPop', group: 'repo', labelKey: 'cmd.repo.stashPop', enabled: () => hasRepo() && noMutation() && noOperation() && caps().stash && !!stashState.list[repoId()!]?.length,
    run: () => { const r = activeRepo(); const s = r && stashState.list[r.id]?.[0]; if (r && s) void applyStash(r, s, true) },
  },
  // Git extras: submodules, worktrees, remotes, LFS (the sidebar lists have their own context menus).
  { id: 'repo.submoduleUpdate', group: 'repo', labelKey: 'cmd.repo.submoduleUpdate', enabled: () => idle() && noMutation() && noOperation() && caps().submodules && !!extras.submodules[repoId()!]?.length, run: withRepo((r) => updateSubmodules(r, [], true)) },
  { id: 'repo.worktreeAdd', group: 'repo', labelKey: 'cmd.repo.worktreeAdd', enabled: () => hasRepo() && noMutation() && caps().worktrees, run: withRepo((r) => openExtrasDialog({ repoId: r.id, mode: 'worktreeAdd' })) },
  { id: 'repo.remoteAdd', group: 'repo', labelKey: 'cmd.repo.remoteAdd', enabled: () => hasRepo() && noMutation() && caps().remotes, run: withRepo((r) => openExtrasDialog({ repoId: r.id, mode: 'remoteAdd' })) },
  { id: 'repo.lfsTrack', group: 'repo', labelKey: 'cmd.repo.lfsTrack', enabled: () => hasRepo() && noMutation() && caps().lfs && lfsAvailable(repoId()!), run: withRepo((r) => openExtrasDialog({ repoId: r.id, mode: 'lfsTrack' })) },
  { id: 'repo.lfsPull', group: 'repo', labelKey: 'cmd.repo.lfsPull', enabled: () => idle() && noMutation() && noOperation() && caps().lfs && lfsAvailable(repoId()!), run: withRepo((r) => lfsPull(r)) },
  {
    id: 'repo.interactiveRebase', group: 'repo', labelKey: 'cmd.repo.interactiveRebase',
    enabled: () => { const id = repoId(); const c = id ? historySelection[id] : null; return hasRepo() && idle() && noMutation() && noOperation() && caps().interactiveRebase && !!c && c.parents.length > 0 },
    run: withRepo((r) => { const c = historySelection[r.id]; if (c) void openInteractiveRebase(r, c) }),
  },
  // A stopped merge / rebase / cherry-pick / revert (also offered by the banner).
  { id: 'repo.continueOp', group: 'repo', labelKey: 'cmd.repo.continueOp', label: opCmdLabel('cmd.repo.continueOp'), enabled: () => !!opState()?.canContinue, run: withRepo(continueOp) },
  { id: 'repo.skipOp', group: 'repo', labelKey: 'cmd.repo.skipOp', label: opCmdLabel('cmd.repo.skipOp'), enabled: () => !!opState()?.canSkip, run: withRepo(skipOp) },
  { id: 'repo.abortOp', group: 'repo', labelKey: 'cmd.repo.abortOp', label: opCmdLabel('cmd.repo.abortOp'), enabled: () => !!opState()?.canAbort, run: withRepo(abortOp) },
  { id: 'conflict.open', group: 'repo', labelKey: 'cmd.conflict.open', enabled: () => hasRepo() && caps().conflicts3 && conflictedFiles(repoId()!).length > 0, run: withRepo((r) => openConflict(r)) },
  { id: 'merge.nextConflict', group: 'repo', labelKey: 'cmd.merge.nextConflict', shortcut: 'F7', enabled: () => !!mergeTarget()?.count, run: () => mergeTarget()?.step(1) },
  { id: 'merge.prevConflict', group: 'repo', labelKey: 'cmd.merge.prevConflict', shortcut: 'Shift+F7', enabled: () => !!mergeTarget()?.count, run: () => mergeTarget()?.step(-1) },
  { id: 'file.history', group: 'repo', labelKey: 'cmd.file.history', enabled: () => hasRepo() && caps().fileHistory && !!activeFocus(repoId()!), run: withRepo((r) => { const f = activeFocus(r.id); if (f) openFileHistory(r, f.path) }) },
  { id: 'file.blame', group: 'repo', labelKey: 'cmd.file.blame', enabled: () => hasRepo() && caps().blame && !!activeFocus(repoId()!) && canBlameKind(activeFocus(repoId()!)!.kind) && activeFocus(repoId()!)!.blame, run: withRepo((r) => { const f = activeFocus(r.id); if (f && f.blame && canBlameKind(f.kind)) openBlame(r, f.path, f.rev) }) },
  { id: 'repo.explorer', group: 'repo', labelKey: 'cmd.repo.explorer', label: () => t(isMac() ? 'cmd.repo.finder' : 'cmd.repo.explorer'), shortcut: 'Ctrl+Shift+E', enabled: hasRepo, run: () => repoAction('explorer') },
  { id: 'repo.terminal', group: 'repo', labelKey: 'cmd.repo.terminal', shortcut: 'Ctrl+`', enabled: hasRepo, run: () => repoAction('terminal') },
  { id: 'repo.copyPath', group: 'repo', labelKey: 'cmd.repo.copyPath', enabled: hasRepo, run: () => repoAction('copy') },
  { id: 'repo.cleanup', group: 'repo', labelKey: 'cmd.repo.cleanup', enabled: () => idle() && noMutation() && caps().cleanup, run: cleanup },

  // Window
  { id: 'window.nextTab', group: 'window', labelKey: 'cmd.window.nextTab', shortcut: 'Ctrl+Tab', enabled: () => ui.tabs.length > 1, run: () => cycleTab(1) },
  { id: 'window.prevTab', group: 'window', labelKey: 'cmd.window.prevTab', shortcut: 'Ctrl+Shift+Tab', enabled: () => ui.tabs.length > 1, run: () => cycleTab(-1) },
  { id: 'project.switch', group: 'window', labelKey: 'cmd.project.switch', shortcut: 'Ctrl+Shift+O', enabled: () => projects.projects.some((p) => !p.missing), run: () => host.showPalette('projects') },
  { id: 'window.minimize', group: 'window', labelKey: 'cmd.window.minimize', run: windowCtl.minimise },
  { id: 'window.maximize', group: 'window', labelKey: 'cmd.window.maximize', label: () => t(host.maximised ? 'cmd.window.restore' : 'cmd.window.maximize'), run: windowCtl.toggleMaximise },

  // Help
  { id: 'help.shortcuts', group: 'help', labelKey: 'cmd.help.shortcuts', shortcut: 'Ctrl+/', run: () => host.showShortcuts() },
  { id: 'help.docs', group: 'help', labelKey: 'cmd.help.docs', run: () => api.openURL('https://git-scm.com/doc') },
  { id: 'help.activity', group: 'help', labelKey: 'cmd.help.activity', run: () => host.showActivity() },
  { id: 'help.about', group: 'help', labelKey: 'cmd.help.about', run: () => host.showAbout() },
]

const byId = new Map(commands.map((c) => [c.id, c]))
export function command(id: string): Command {
  const c = byId.get(id)
  if (!c) throw new Error(`unknown command ${id}`)
  return c
}

/**
 * Registry shortcuts are written with Windows/Linux names where "Ctrl" means "the platform's command
 * key" (Mod semantics). On macOS that becomes Command (metaKey, shown as ⌘). Exceptions are explicit:
 * MAC_LITERAL_CTRL keeps a real Control (Cmd+Tab / Cmd+` belong to the OS), MAC_OVERRIDE swaps the
 * whole chord for the Mac convention (Quit is ⌘Q, Redo is ⇧⌘Z).
 */
const MAC_LITERAL_CTRL = new Set(['Tab', '`'])
const MAC_OVERRIDE: Record<string, string> = { 'Alt+F4': 'Ctrl+Q', 'Ctrl+Y': 'Ctrl+Shift+Z' }

/** The chord actually bound on `os` ("Ctrl+W" → "Meta+W" on macOS; unchanged elsewhere). */
export function effectiveShortcut(shortcut: string, os: OS = platform.os): string {
  if (!isMac(os)) return shortcut
  const s = MAC_OVERRIDE[shortcut] ?? shortcut
  const parts = s.split('+')
  const last = parts[parts.length - 1] === '' ? '+' : parts[parts.length - 1]
  if (MAC_LITERAL_CTRL.has(last)) return s
  return parts.map((p) => (p === 'Ctrl' ? 'Meta' : p)).join('+')
}

const MAC_GLYPH: Record<string, string> = { Ctrl: '⌃', Alt: '⌥', Shift: '⇧', Meta: '⌘' }
const MAC_ORDER = ['Ctrl', 'Alt', 'Shift', 'Meta']

/**
 * Display keys of a shortcut ("Ctrl+Shift+P" → ["Ctrl", "Shift", "P"]; on macOS ["⇧", "⌘", "P"]); the one
 * place that turns the registry's shortcut text into what the UI shows (menus, the shortcuts dialog, the palette).
 */
export function shortcutKeys(shortcut: string | undefined, os: OS = platform.os): string[] {
  if (!shortcut) return []
  const eff = effectiveShortcut(shortcut, os)
  const parts = eff.split('+')
  // "Ctrl++" splits into ["Ctrl", "", ""]: the last key is "+".
  const keys = parts.flatMap((p, i) => (p === '' ? (i === parts.length - 1 ? ['+'] : []) : [p]))
  if (!isMac(os)) return keys
  const mods = keys.slice(0, -1)
  const key = keys[keys.length - 1]
  return [...MAC_ORDER.filter((m) => mods.includes(m)).map((m) => MAC_GLYPH[m]), key]
}

/** One-line text of a shortcut: "Ctrl+Shift+P", or "⇧⌘P" on macOS. */
export function shortcutText(shortcut: string | undefined, os: OS = platform.os): string {
  const keys = shortcutKeys(shortcut, os)
  return isMac(os) ? keys.join('') : keys.join('+')
}

export function commandLabel(c: Command): string {
  return c.label ? c.label() : t(c.labelKey)
}

// ---------------------------------------------------------------- menus

/** Dynamic item (recent repos, open tabs). */
export interface DynItem {
  kind: 'dyn'
  label: string
  hint?: string
  radio?: boolean
  checked?: boolean
  enabled?: boolean
  run: () => void
}
export type MenuItem =
  | { kind: 'cmd'; id: string }
  | { kind: 'sep' }
  | { kind: 'sub'; labelKey: string; items: (ctx: MenuContext) => MenuItem[] }
  | DynItem

export interface MenuContext {
  recent: { name: string; path: string }[]
  openRecent: (path: string) => void
}

export interface MenuDef { id: MenuId; labelKey: string; accessKey: string; items: (ctx: MenuContext) => MenuItem[] }

const c = (id: string): MenuItem => ({ kind: 'cmd', id })
const sep: MenuItem = { kind: 'sep' }

export const menus: MenuDef[] = [
  {
    id: 'file', labelKey: 'menu.file', accessKey: 'f',
    items: () => [
      c('file.open'), c('file.clone'), c('file.cloneGithub'), c('file.init'), c('file.githubAccount'), c('file.checkoutSvn'),
      {
        kind: 'sub', labelKey: 'menu.file.recent',
        items: (ctx) => ctx.recent.length
          ? ctx.recent.map((r): MenuItem => ({ kind: 'dyn', label: r.name, hint: r.path, run: () => ctx.openRecent(r.path) }))
          : [{ kind: 'dyn', label: t('menu.file.recentEmpty'), enabled: false, run: () => {} }],
      },
      sep, c('file.closeTab'), sep, c('file.exit'),
    ],
  },
  {
    id: 'edit', labelKey: 'menu.edit', accessKey: 'e',
    items: () => [c('edit.undo'), c('edit.redo'), sep, c('edit.cut'), c('edit.copy'), c('edit.paste'), sep, c('edit.selectAll')],
  },
  {
    id: 'view', labelKey: 'menu.view', accessKey: 'v',
    items: () => [
      c('view.changes'), c('view.history'), c('view.explorer'), c('view.repoBrowser'), c('view.revGraph'), sep, c('view.console'),
      {
        kind: 'sub', labelKey: 'menu.view.panels',
        items: () => [...PANEL_IDS.map((id) => c(`view.panel.${id}`)), sep, c('view.panels.showAll'), c('view.panels.reset'), sep, c('view.maximizePanel')],
      },
      {
        kind: 'sub', labelKey: 'menu.view.layout',
        items: () => {
          const saved = savedNames()
          const cur = activeSaved()
          return [
            ...PRESET_NAMES.map((n) => c(`view.preset.${n}`)), sep,
            ...(saved.length ? [...saved.map((n): MenuItem => ({ kind: 'dyn', label: n, radio: true, checked: n === cur, run: () => applySaved(n) })), sep] : []),
            c('view.layout.saveAs'), c('view.layout.manage'), sep, c('view.layout.reset'), sep, c('view.layout.lock'),
          ]
        },
      },
      sep,
      { kind: 'sub', labelKey: 'menu.view.theme', items: () => [c('view.theme.system'), c('view.theme.dark'), c('view.theme.light')] },
      { kind: 'sub', labelKey: 'menu.view.language', items: () => [c('view.lang.vi'), c('view.lang.en')] },
      { kind: 'sub', labelKey: 'menu.view.diff', items: () => [c('view.diff.split'), c('view.diff.unified')] },
      { kind: 'sub', labelKey: 'menu.view.projectNav', items: () => [c('view.nav.tabs'), c('view.nav.list')] },
      sep, c('view.zoomIn'), c('view.zoomOut'), c('view.zoomReset'), sep, c('view.fullscreen'), sep, c('view.refresh'), sep, c('palette.open'),
    ],
  },
  {
    id: 'repo', labelKey: 'menu.repo', accessKey: 'r',
    items: () => [
      c('repo.fetch'), c('repo.pull'), c('repo.updateToRev'), c('repo.push'), c('repo.sync'), sep,
      c('repo.stageAll'), c('repo.unstageAll'), c('repo.commit'), sep,
      c('diff.stageSelection'), c('diff.unstageSelection'), c('diff.discardSelection'), c('diff.nextHunk'), c('diff.prevHunk'), sep,
      c('repo.newBranch'), c('palette.gotoBranch'), c('repo.newTag'), c('repo.stash'), c('repo.stashPop'), c('repo.interactiveRebase'), sep,
      c('repo.svnBranch'), c('repo.svnTag'), c('repo.svnSwitch'), c('repo.svnMerge'), c('repo.svnProps'), sep,
      c('repo.remoteAdd'), c('repo.worktreeAdd'), c('repo.submoduleUpdate'), c('repo.lfsTrack'), c('repo.lfsPull'), sep,
      c('conflict.open'), c('merge.nextConflict'), c('merge.prevConflict'), sep,
      c('file.history'), c('file.blame'), sep,
      c('repo.continueOp'), c('repo.skipOp'), c('repo.abortOp'), sep,
      c('repo.cleanup'), sep,
      c('repo.explorer'), c('repo.terminal'), c('repo.copyPath'),
    ],
  },
  {
    id: 'window', labelKey: 'menu.window', accessKey: 'w',
    items: () => [
      c('window.nextTab'), c('window.prevTab'), c('project.switch'), sep,
      ...(ui.tabs.length
        ? ui.tabs.map((tab): MenuItem => ({ kind: 'dyn', label: tab.name, hint: tab.root, radio: true, checked: tab.id === ui.activeId, run: () => (ui.activeId = tab.id) }))
        : [{ kind: 'dyn', label: t('menu.window.noTabs'), enabled: false, run: () => {} } as MenuItem]),
      sep, c('window.minimize'), c('window.maximize'),
    ],
  },
  {
    id: 'help', labelKey: 'menu.help', accessKey: 'h',
    items: () => [c('help.shortcuts'), c('help.docs'), c('help.activity'), sep, c('help.about')],
  },
]

/** A menu item flattened for rendering. */
export type ResolvedItem =
  | { type: 'item'; label: string; shortcut?: string; hint?: string; enabled: boolean; checked?: boolean; radio?: boolean; run: () => void }
  | { type: 'sep' }
  | { type: 'sub'; label: string; enabled: boolean; items: ResolvedItem[] }

export function resolve(items: MenuItem[], ctx: MenuContext): ResolvedItem[] {
  return items.map((it): ResolvedItem => {
    if (it.kind === 'sep') return { type: 'sep' }
    if (it.kind === 'sub') {
      const sub = resolve(it.items(ctx), ctx)
      return { type: 'sub', label: t(it.labelKey), enabled: sub.some((s) => s.type !== 'sep' && s.enabled), items: sub }
    }
    if (it.kind === 'dyn') {
      return { type: 'item', label: it.label, hint: it.hint, enabled: it.enabled ?? true, checked: it.checked, radio: it.radio, run: it.run }
    }
    const cmd = command(it.id)
    return {
      type: 'item',
      label: commandLabel(cmd),
      shortcut: cmd.shortcut && isMac() ? shortcutText(cmd.shortcut) : cmd.shortcut,
      enabled: cmd.enabled ? cmd.enabled() : true,
      checked: cmd.checked?.(),
      radio: cmd.radio,
      run: () => void cmd.run(),
    }
  })
}

// ---------------------------------------------------------------- keyboard

const KEY_ALIASES: Record<string, { keys: string[]; codes: string[] }> = {
  '=': { keys: ['=', '+'], codes: ['Equal', 'NumpadAdd'] },
  '-': { keys: ['-', '_'], codes: ['Minus', 'NumpadSubtract'] },
  '`': { keys: ['`', '~'], codes: ['Backquote'] },
  '/': { keys: ['/', '?'], codes: ['Slash', 'NumpadDivide'] },
}

/**
 * True when the keyboard event is exactly the given shortcut, e.g. "Ctrl+Shift+K", "F11", "Ctrl+=".
 * Modifiers must match exactly (extra modifiers → no match). Letters/digits are matched
 * case-insensitively and by physical key too (non-US layouts, Vietnamese IMEs).
 * "Ctrl+=" also accepts Shift ("Ctrl++") and the numpad plus, like browsers and VS Code.
 */
export function matchShortcut(e: Pick<KeyboardEvent, 'key' | 'code' | 'ctrlKey' | 'shiftKey' | 'altKey' | 'metaKey'>, shortcut: string, os: OS = platform.os): boolean {
  const parts = effectiveShortcut(shortcut, os).split('+')
  // "Ctrl++" would split into ["Ctrl", "", ""]; we write "Ctrl+=" instead, but be lenient.
  let key = parts.pop() ?? ''
  if (key === '' && parts[parts.length - 1] === '') {
    parts.pop()
    key = '='
  }
  const mods = new Set(parts.map((p) => p.toLowerCase()))
  const ctrl = mods.has('ctrl')
  const shift = mods.has('shift')
  const alt = mods.has('alt')
  const meta = mods.has('meta') || mods.has('cmd')
  const alias = KEY_ALIASES[key]
  const shiftOk = alias && key === '=' && !shift ? true : e.shiftKey === shift
  if (e.ctrlKey !== ctrl || e.altKey !== alt || e.metaKey !== meta || !shiftOk) return false
  if (alias) return alias.keys.includes(e.key) || alias.codes.includes(e.code)
  const k = key.toLowerCase()
  if (/^[a-z]$/.test(k)) return e.key.toLowerCase() === k || e.code === `Key${k.toUpperCase()}`
  if (/^[0-9]$/.test(k)) return e.key === k || e.code === `Digit${k}` || e.code === `Numpad${k}`
  return e.key.toLowerCase() === k
}

/** Global keydown handler: runs the matching command. Returns true when handled. */
export function handleShortcut(e: KeyboardEvent): boolean {
  for (const cmd of commands) {
    if (!cmd.shortcut || cmd.native || cmd.scope || !matchShortcut(e, cmd.shortcut)) continue
    e.preventDefault()
    if (dialog.current || host.modalOpen()) return true
    if (!cmd.enabled || cmd.enabled()) void cmd.run()
    return true
  }
  return false
}

/** Keydown inside a scoped region (e.g. the diff): runs its matching scoped command. Returns true when handled. */
export function handleScopedShortcut(e: KeyboardEvent, scope: NonNullable<Command['scope']>): boolean {
  for (const cmd of commands) {
    if (cmd.scope !== scope || !cmd.shortcut || !matchShortcut(e, cmd.shortcut)) continue
    e.preventDefault()
    if (dialog.current || host.modalOpen()) return true
    if (!cmd.enabled || cmd.enabled()) void cmd.run()
    return true
  }
  return false
}
