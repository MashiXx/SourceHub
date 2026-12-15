// Keyboard math for the focusable split-pane separator (WAI-ARIA window splitter pattern).

export const SPLIT_STEP = 16
export const SPLIT_BIG_STEP = 64

export function clampSize(size: number, min: number, max: number): number {
  return Math.max(min, Math.min(Math.max(min, max), size))
}

/**
 * New size of the first pane for a key on the separator, or null if the key does nothing.
 * `direction` 'h' = panes side by side (vertical separator, Left/Right), 'v' = stacked (horizontal separator, Up/Down).
 */
export function splitterKey(
  key: string,
  shift: boolean,
  direction: 'h' | 'v',
  size: number,
  min: number,
  max: number,
): number | null {
  const step = shift ? SPLIT_BIG_STEP : SPLIT_STEP
  const [dec, inc] = direction === 'h' ? ['ArrowLeft', 'ArrowRight'] : ['ArrowUp', 'ArrowDown']
  switch (key) {
    case dec:
      return clampSize(size - step, min, max)
    case inc:
      return clampSize(size + step, min, max)
    case 'Home':
      return clampSize(min, min, max)
    case 'End':
      return clampSize(max, min, max)
    default:
      return null
  }
}
