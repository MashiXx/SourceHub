// Pure checks for the file-operation dialogs (the backend validates again; these give instant feedback).

export type MoveProblem = 'empty' | 'same' | 'absolute' | 'outside' | 'admin' | 'intoSelf'

/** Slash form of a path typed by the user: backslashes → "/", no "./" prefix, no duplicate or trailing "/". */
export function normalizePath(p: string): string {
  const segs = p
    .trim()
    .replace(/\\/g, '/')
    .split('/')
    .filter((s) => s !== '' && s !== '.')
  return segs.join('/')
}

/** Why `target` can't be the new path of `from` (both repo-relative), or null when it looks fine. */
export function movePathProblem(from: string, target: string, isDir = false): MoveProblem | null {
  const raw = target.trim()
  if (!raw) return 'empty'
  if (/^([a-zA-Z]:|\/|\\)/.test(raw)) return 'absolute'
  const segs = raw
    .replace(/\\/g, '/')
    .split('/')
    .filter((s) => s !== '' && s !== '.')
  let depth = 0
  for (const s of segs) {
    depth += s === '..' ? -1 : 1
    if (depth < 0) return 'outside'
  }
  const norm = normalizePath(raw)
  if (!norm || segs.every((s) => s === '..')) return 'empty'
  if (segs.some((s) => s === '..')) return 'outside' // keep it simple: no ".." at all inside the repo path
  if (segs.some((s) => /^\.(git|svn)$/i.test(s))) return 'admin'
  const f = normalizePath(from)
  if (norm === f) return 'same'
  if (isDir && norm.startsWith(f + '/')) return 'intoSelf'
  return null
}

export type RevisionProblem = 'empty' | 'invalid'

/** Revision field of the update dialog: "HEAD" (also empty when `head` is chosen) or a number, optionally "r"-prefixed. */
export function revisionProblem(input: string): RevisionProblem | null {
  const v = input.trim()
  if (!v) return 'empty'
  return /^r?\d+$/i.test(v) ? null : 'invalid'
}

/** Revision text sent to the backend: "" = HEAD. */
export function revisionArg(head: boolean, input: string): string {
  return head ? '' : input.trim().replace(/^r/i, '')
}
