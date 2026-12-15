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

export const pullMode = $state<{ value: PullMode }>({ value: load() })

export function setPullMode(m: PullMode) {
  pullMode.value = m
  try {
    localStorage.setItem(KEY, m)
  } catch {
    /* storage unavailable: keep the in-memory value */
  }
}
