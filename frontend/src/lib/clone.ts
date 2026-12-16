// Pure helpers for File > Clone (mirror the backend's rules in internal/vcs/git/clone.go).

/** Folder name suggested for a clone source: last path segment without ".git" or trailing slashes. */
export function cloneFolderName(src: string): string {
  let s = src.trim().replace(/[/\\]+$/, '')
  if (/^[a-z][a-z0-9+.-]*:\/\//i.test(s)) s = s.split(/[?#]/)[0]
  s = s.slice(Math.max(s.lastIndexOf('/'), s.lastIndexOf('\\'), s.lastIndexOf(':')) + 1)
  s = s.replace(/\.git$/i, '').replace(/[<>:"/\\|?*]/g, '_')
  try {
    s = decodeURIComponent(s)
  } catch {
    /* keep raw */
  }
  return s.trim()
}

const URL_SCHEMES = ['https', 'http', 'ssh', 'git', 'file']
const SCP_LIKE = /^(?:[\w.-]+@)?[\w.-]{2,}:[^/\\:][^:]*$|^[\w.-]+@[\w.-]+:.+$/

/** True when `src` is something `git clone` may be given: URL, scp-style address or local path. */
export function isValidCloneSource(src: string): boolean {
  const s = src.trim()
  if (!s || s.startsWith('-') || s.includes('::')) return false
  const m = /^([a-z][a-z0-9+.-]*):\/\//i.exec(s)
  if (m) return URL_SCHEMES.includes(m[1].toLowerCase())
  if (/^[a-z]:[\\/]/i.test(s)) return true // C:\path
  if (SCP_LIKE.test(s)) return true
  return !(/\s/.test(s) && !/[/\\]/.test(s))
}

/** Joins a parent folder and a child name with the parent's own separator style. */
export function joinPath(parent: string, name: string): string {
  const base = parent.replace(/[\\/]+$/, '')
  if (!base) return name
  if (!name) return base
  const sep = base.includes('/') && !base.includes('\\') ? '/' : '\\'
  return `${base}${sep}${name}`
}

/** Characters Windows (and git) cannot have in a folder name, or names that are only dots. */
export function isValidFolderName(name: string): boolean {
  const n = name.trim()
  return n !== '' && n !== '.' && n !== '..' && !/[<>:"/\\|?*\x00-\x1f]/.test(n)
}
