// Client-side pre-check of branch / tag names (the backend validates again with
// `git check-ref-format`, this only gives instant feedback in the dialog).
export type RefNameProblem = 'empty' | 'dash' | 'space' | 'chars' | 'dots' | 'slash' | 'lock' | 'at'

/** Why `name` is not a valid Git branch/tag name, or null when it looks valid. */
export function refNameProblem(name: string): RefNameProblem | null {
  if (name.trim() === '') return 'empty'
  if (name.startsWith('-')) return 'dash'
  if (/\s/.test(name)) return 'space'
  // eslint-disable-next-line no-control-regex
  if (/[\x00-\x1f\x7f~^:?*[\\]/.test(name)) return 'chars'
  if (name.includes('..') || name.startsWith('.') || name.includes('/.') || name.endsWith('.')) return 'dots'
  if (name.startsWith('/') || name.endsWith('/') || name.includes('//')) return 'slash'
  if (name.endsWith('.lock') || name.includes('/.lock') || name.split('/').some((p) => p.endsWith('.lock'))) return 'lock'
  if (name === '@' || name.includes('@{')) return 'at'
  return null
}

/** Local branch a remote-tracking name checks out as ("origin/feat/x" → "feat/x"). */
export function localNameOf(remoteName: string): string {
  const i = remoteName.indexOf('/')
  return i < 0 ? remoteName : remoteName.slice(i + 1)
}

/** Remote of a remote-tracking name ("origin/feat/x" → "origin"). */
export function remoteOf(remoteName: string): string {
  const i = remoteName.indexOf('/')
  return i < 0 ? '' : remoteName.slice(0, i)
}
