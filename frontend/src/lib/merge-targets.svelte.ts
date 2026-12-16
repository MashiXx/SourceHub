// The merge editor shown per repo publishes its conflict navigation here, so the command
// registry (F7 / Shift+F7, menus) can drive it without importing the component.
export interface MergeTarget {
  /** Go to the next (1) / previous (-1) conflict, preferring unresolved ones. */
  step: (dir: 1 | -1) => void
  /** Number of conflict chunks in the shown file. */
  count: number
}

export const mergeTargets = $state<Record<string, MergeTarget>>({})
