// Which repos the dock panels keep mounted, and the per-repo mode of the history panel.
// Only the most recently visited repos keep their views mounted (diff editors, history lists);
// others are unmounted and rebuilt from the per-repo stores when shown again.
import { mruTouch } from '../tabs'
import { ui, type View } from '../state.svelte'

export const KEEP_MOUNTED = 3

const keep = $state({ recent: [] as string[] })

/** The active repo moves to the front of the kept list. */
export function touchKept(id: string) {
  keep.recent = mruTouch(keep.recent, id, KEEP_MOUNTED)
}

/** Open repos whose panel views stay mounted: the active one and the most recently used. */
export function keptRepos() {
  return ui.tabs.filter((r) => r.id === ui.activeId || keep.recent.includes(r.id))
}

/** Views shown inside the history panel (spec §8.2). */
export const HISTORY_MODES: readonly View[] = ['history', 'stash', 'fileHistory', 'blame', 'repoBrowser', 'revGraph']
export const isHistoryMode = (v: View) => HISTORY_MODES.includes(v)

/** Last history-panel mode per repo: what the history panel shows while another view is selected. */
export const lastHistoryMode = $state<Record<string, View>>({})

/** The view the history panel of `repoId` shows. */
export function historyModeOf(repoId: string): View {
  const v = ui.view[repoId] ?? 'changes'
  return isHistoryMode(v) ? v : (lastHistoryMode[repoId] ?? 'history')
}

/** How many times a view was picked per repo (menu / shortcut): a pick shows its panels even unchanged. */
export const viewPicks = $state<Record<string, number>>({})

/**
 * View ▸ Changes / History / Explorer… (Ctrl+1/2/3): sets the repo's view and always brings its
 * panels forward (shown again when hidden), also when the view is already the selected one.
 */
export function pickView(repoId: string, v: View) {
  ui.view[repoId] = v
  viewPicks[repoId] = (viewPicks[repoId] ?? 0) + 1
}
