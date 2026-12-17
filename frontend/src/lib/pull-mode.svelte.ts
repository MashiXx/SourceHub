// Remembered pull mode (merge/rebase): the single source of truth for the toolbar Pull
// button, its dropdown and the Repository › Pull command. Persisted in localStorage.
export type PullMode = 'merge' | 'rebase'

const KEY = 'sh.pullMode'

function load(): PullMode {
  try {
    return localStorage.getItem(KEY) === 'rebase' ? 'rebase' : 'merge'
  } catch {
    return 'merge'
  }
}

function loadChosen(): boolean {
  try {
    return localStorage.getItem(KEY) !== null
  } catch {
    return false
  }
}

export const pullMode = $state<{ value: PullMode }>({ value: load() })
const chosen = $state({ value: loadChosen() })

/** True once the user picked merge or rebase (the first Pull asks; later ones just run). */
export function isPullModeChosen(): boolean {
  return chosen.value
}

export function setPullMode(m: PullMode) {
  pullMode.value = m
  chosen.value = true
  try {
    localStorage.setItem(KEY, m)
  } catch {
    /* storage unavailable: keep the in-memory value */
  }
}
