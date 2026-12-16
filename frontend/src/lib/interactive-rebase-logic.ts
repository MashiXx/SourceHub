// Pure rules of the interactive-rebase list (no UI, no backend): reordering, the actions each
// row may take, what makes the list invalid, and the request sent to the backend.

export type RebaseAction = 'pick' | 'reword' | 'squash' | 'fixup' | 'drop' | 'edit'
export const REBASE_ACTIONS: RebaseAction[] = ['pick', 'reword', 'edit', 'squash', 'fixup', 'drop']

export interface RebaseRow {
  hash: string
  subject: string
  action: RebaseAction
  /** Editable message: the commit's own for reword, an optional combined message for squash. */
  message: string
  /** The commit's current message (what a reword starts from). */
  original: string
}

/** Rows from the backend's todo (oldest first, all pick). */
export function rowsFromTodo(items: { hash: string; subject: string; message: string }[]): RebaseRow[] {
  return items.map((i) => ({ hash: i.hash, subject: i.subject, action: 'pick', message: '', original: i.message }))
}

/** A copy of rows with the row at `from` moved to index `to` (clamped); same array when nothing moves. */
export function moveRow<T>(rows: T[], from: number, to: number): T[] {
  to = Math.max(0, Math.min(rows.length - 1, to))
  if (from < 0 || from >= rows.length || from === to) return rows
  const out = rows.slice()
  const [r] = out.splice(from, 1)
  out.splice(to, 0, r)
  return out
}

/** A copy of rows with row i's action changed; reword starts from the commit's own message. */
export function setAction(rows: RebaseRow[], i: number, action: RebaseAction): RebaseRow[] {
  return rows.map((r, j) => {
    if (j !== i) return r
    const message = action === 'reword' && !r.message.trim() ? r.original : r.message
    return { ...r, action, message }
  })
}

export function needsMessage(a: RebaseAction): boolean {
  return a === 'reword' || a === 'squash'
}

export type RebaseProblem = 'squashFirst' | 'emptyMessage' | 'allDropped'

/**
 * Why the list cannot start (null when it can). squash/fixup need an earlier kept commit to
 * fold into (dropped ones do not count): the first kept row must be pick/reword/edit.
 * Returns the problem and the index of the offending row (-1 for the list as a whole).
 */
export function problem(rows: RebaseRow[]): { kind: RebaseProblem; index: number } | null {
  let kept = false
  for (let i = 0; i < rows.length; i++) {
    const r = rows[i]
    if (r.action === 'drop') continue
    if ((r.action === 'squash' || r.action === 'fixup') && !kept) return { kind: 'squashFirst', index: i }
    if (r.action === 'reword' && !r.message.trim()) return { kind: 'emptyMessage', index: i }
    kept = true
  }
  if (!kept && rows.length > 0) return { kind: 'allDropped', index: -1 }
  return null
}

/** True when starting would change nothing (every row is an untouched pick in the original order). */
export function isNoop(rows: RebaseRow[], originalOrder: string[]): boolean {
  return rows.every((r, i) => r.action === 'pick' && r.hash === originalOrder[i])
}

/** The backend request: a message is sent only where it means something (reword; custom squash). */
export function toItems(rows: RebaseRow[]): { hash: string; subject: string; action: string; message: string }[] {
  return rows.map((r) => ({
    hash: r.hash,
    subject: r.subject,
    action: r.action,
    message: needsMessage(r.action) && r.message.trim() ? r.message : '',
  }))
}
