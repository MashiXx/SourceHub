// Diff layout shared by every DiffView and the View menu (check mark).
// Persisted in localStorage "sh.diffMode". The menu may also dispatch
// window event "sh:diff-mode" (CustomEvent<'split' | 'unified'>); DiffView applies it.
export type DiffMode = 'split' | 'unified'

const KEY = 'sh.diffMode'

function stored(): DiffMode {
  try {
    return localStorage.getItem(KEY) === 'unified' ? 'unified' : 'split'
  } catch {
    return 'split'
  }
}

export const diffMode = $state<{ value: DiffMode }>({ value: stored() })

export function setDiffMode(m: DiffMode) {
  const v: DiffMode = m === 'unified' ? 'unified' : 'split'
  diffMode.value = v
  try {
    localStorage.setItem(KEY, v)
  } catch {
    /* storage unavailable */
  }
}
