// Line/hunk selection of each repo's Local Changes diff, published by DiffView so the command
// registry (menus, shortcuts S / U / Delete / ] / [ scoped to the diff) can act on it.
import type { LineAction } from './components/line-select'

export interface LineTarget {
  /** Component instance that published it (a stale cleanup must not remove a newer one). */
  owner: string
  /** Selected change lines. */
  count: number
  /** Hunks of the shown diff. */
  hunks: number
  actions: LineAction[]
  disabled: LineAction[]
  run: (action: LineAction) => void
  step: (dir: 1 | -1) => void
}

/** Per repo id; absent while the repo's diff offers no line selection. */
export const lineTargets: Record<string, LineTarget | undefined> = $state({})
