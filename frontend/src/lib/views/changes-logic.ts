// Pure helpers for the Local Changes view (unit-tested).
import type { FileChange } from '../api'

/**
 * Selection after a list update. `files` is the list BEFORE removal; `removedPaths` are the paths
 * that disappeared. Keeps `current` if it is still present, otherwise picks the surviving file
 * at the same index (or the last surviving file); null when nothing is left.
 */
export function nextSelection(files: FileChange[], removedPaths: string[], current: string | null): string | null {
  if (current === null) return null
  const removed = new Set(removedPaths)
  const remaining = files.filter((f) => !removed.has(f.path))
  if (remaining.some((f) => f.path === current)) return current
  if (remaining.length === 0) return null
  const idx = files.findIndex((f) => f.path === current)
  if (idx < 0) return null
  // Survivors that were before the current file keep their index; the next survivor slides into idx.
  const before = files.slice(0, idx).filter((f) => !removed.has(f.path)).length
  return remaining[Math.min(before, remaining.length - 1)].path
}

/** Inclusive range of paths between anchor and target (in list order). Falls back to [target]. */
export function rangeSelect(paths: string[], anchor: string, target: string): string[] {
  const a = paths.indexOf(anchor)
  const b = paths.indexOf(target)
  if (b < 0) return []
  if (a < 0) return [target]
  return a <= b ? paths.slice(a, b + 1) : paths.slice(b, a + 1)
}

/** Length (in characters) of the first line of a commit message. */
export function firstLineLength(msg: string): number {
  const nl = msg.indexOf('\n')
  const line = nl < 0 ? msg : msg.slice(0, nl)
  return [...line.replace(/\r$/, '')].length
}
