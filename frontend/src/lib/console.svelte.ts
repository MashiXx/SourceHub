// Console panel state: the lines of the commands the app ran (backend "console:lines" events +
// ConsoleHistory), the toolbar filters, and the pure helpers that turn them into rows.
// No Wails imports here (unit-tested); ConsolePanel.svelte wires the backend.
import type { app } from '../../wailsjs/go/models'

export type ConsoleLine = Pick<app.ConsoleLine, 'seq' | 'proc' | 'repoId' | 'kind' | 'text' | 'class' | 'user' | 'code' | 'millis' | 'time'>
export type FileCode = 'A' | 'M' | 'D' | 'C' | 'G' | 'R' | 'U'

/** Lines kept in the UI; the backend ring holds the same number. */
export const CONSOLE_CAP = 5000

export interface ConsoleView {
  lines: ConsoleLine[]
  showBackground: boolean
  follow: boolean
  scope: 'repo' | 'all'
  query: string
}

class ConsoleStore implements ConsoleView {
  /** Sorted by seq, unique. Raw: thousands of plain objects, replaced (never mutated) on change. */
  lines = $state.raw<ConsoleLine[]>([])
  showBackground = $state(false)
  follow = $state(true)
  scope = $state<'repo' | 'all'>('repo')
  query = $state('')
  /** Lines with seq ≤ floor were cleared; a late history reply must not bring them back. */
  private floor = 0
  /** Bumped by clear(): a history request started before it must not bring cleared lines back. */
  private epoch = 0

  pushLines(ls: ConsoleLine[] | null | undefined) {
    if (!ls?.length) return
    const cur = this.lines
    const last = cur.length ? cur[cur.length - 1].seq : this.floor
    const incoming = ls.filter((l) => l.seq > this.floor)
    if (!incoming.length) return
    let next: ConsoleLine[]
    if (incoming[0].seq > last && isAscending(incoming)) {
      next = cur.concat(incoming) // live events: the common, cheap path
    } else {
      // History overlapping live events (or out-of-order batches): merge and dedupe by seq.
      const bySeq = new Map<number, ConsoleLine>()
      for (const l of cur) bySeq.set(l.seq, l)
      for (const l of incoming) bySeq.set(l.seq, l)
      next = [...bySeq.values()].sort((a, b) => a.seq - b.seq)
    }
    this.lines = next.length > CONSOLE_CAP ? next.slice(next.length - CONSOLE_CAP) : next
  }

  clear() {
    const cur = this.lines
    if (cur.length) this.floor = Math.max(this.floor, cur[cur.length - 1].seq)
    this.epoch++
    this.lines = []
  }

  /** Token to pass to pushHistory with the reply of a ConsoleHistory() call started now. */
  historyToken(): number {
    return this.epoch
  }

  /** A ConsoleHistory() reply: dropped when Clear was pressed while it was in flight. */
  pushHistory(ls: ConsoleLine[] | null | undefined, token: number) {
    if (token === this.epoch) this.pushLines(ls)
  }
}

function isAscending(ls: ConsoleLine[]): boolean {
  for (let i = 1; i < ls.length; i++) if (ls[i].seq <= ls[i - 1].seq) return false
  return true
}

export const consoleStore = new ConsoleStore()

/** Hooks other panels fill in (Task 4: select the file in the explorer). */
export const consoleEvents: { onFileClick: (repoId: string, path: string) => void } = {
  onFileClick: () => {},
}

/**
 * Lines the panel shows: write commands and commands the user started (fetch/pull/…) always,
 * background reads/network only with showBackground (background non-writes carry only their
 * command and exit lines: the backend drops their output); scope "repo" keeps the active repo's
 * lines and the lines of no repo (clone/checkout run before the repo is open); a query keeps matching lines plus the command and exit line of their block.
 */
export function visibleLines(store: Pick<ConsoleView, 'lines' | 'showBackground' | 'scope' | 'query'>, activeRepoId: string | null): ConsoleLine[] {
  const repo = activeRepoId ?? ''
  let out = store.lines.filter((l) => (store.showBackground || l.user || l.class === 'write') && (store.scope === 'all' || l.repoId === repo || l.repoId === ''))
  const q = store.query.trim().toLowerCase()
  if (!q) return out
  const hit = new Set<number>()
  for (const l of out) if ((l.kind === 'out' || l.kind === 'err' || l.kind === 'cmd') && l.text.toLowerCase().includes(q)) hit.add(l.proc)
  out = out.filter((l) => hit.has(l.proc) && (l.kind === 'cmd' || l.kind === 'exit' || l.text.toLowerCase().includes(q)))
  return out
}

/** Orders lines into one block per process (blocks by first line, lines by seq inside a block). */
export function consoleRows(lines: ConsoleLine[]): ConsoleLine[] {
  const blocks = new Map<number, ConsoleLine[]>()
  for (const l of lines) {
    const b = blocks.get(l.proc)
    if (b) b.push(l)
    else blocks.set(l.proc, [l])
  }
  if (blocks.size === 1) return lines
  const out: ConsoleLine[] = []
  for (const b of blocks.values()) for (const l of b) out.push(l)
  return out
}

const SVN_ROW = /^([UGADCER ])([UGADCER ])([ B])([ C]) +(\S.*)$/
const GIT_CREATE = /^\s*create mode \d+ (.+)$/
const GIT_DELETE = /^\s*delete mode \d+ (.+)$/
const GIT_RENAME = /^\s*rename (.+) \(\d+%\)$/
const GIT_STAT = /^\s*(\S.*?)\s+\|\s+(?:\d+(?: [+-]*)?|Bin\b.*)$/

/** "a => b" → "b"; "src/{a.ts => b.ts}" → "src/b.ts" (git's rename notation, new side). */
function renamedTo(s: string): string {
  const brace = s.match(/^(.*)\{(.*) => (.*)\}(.*)$/)
  if (brace) return (brace[1] + brace[3] + brace[4]).replace(/\/\//g, '/').replace(/^\//, '')
  const i = s.indexOf(' => ')
  return i >= 0 ? s.slice(i + 4) : s
}

/**
 * A file row of `svn update/switch/merge` (status columns + path) or of git's pull/merge summary
 * (create/delete/rename mode lines, diffstat rows). Paths as given (renames: the new path). null = not a file row.
 */
export function parseFileLine(text: string): { code: FileCode; path: string } | null {
  const s = SVN_ROW.exec(text)
  if (s) {
    const cols = [s[1], s[2], s[3], s[4]]
    if (cols.includes('C')) return { code: 'C', path: s[5] }
    const c = cols.find((x) => x !== ' ' && x !== 'B')
    if (!c) return null
    // E = existed (an unversioned obstruction was taken over): shown like an add.
    return { code: c === 'E' ? 'A' : (c as FileCode), path: s[5] }
  }
  let m = GIT_CREATE.exec(text)
  if (m) return { code: 'A', path: m[1] }
  if ((m = GIT_DELETE.exec(text))) return { code: 'D', path: m[1] }
  if ((m = GIT_RENAME.exec(text))) return { code: 'R', path: renamedTo(m[1]) }
  if ((m = GIT_STAT.exec(text))) return m[1].includes(' => ') ? { code: 'R', path: renamedTo(m[1]) } : { code: 'M', path: m[1] }
  return null
}

/** Run time of a finished command: "350 ms", "1.2 s", "2 m 05 s". */
export function formatMillis(ms: number): string {
  if (ms < 1000) return `${Math.max(0, Math.round(ms))} ms`
  if (ms < 60_000) return `${(ms / 1000).toFixed(1)} s`
  const s = Math.round(ms / 1000)
  return `${Math.floor(s / 60)} m ${String(s % 60).padStart(2, '0')} s`
}

/** stderr text that reads as a failure (git fatal/error, svn E-codes); other stderr is progress/info. */
export function isErrorText(text: string): boolean {
  return /^(fatal:|error:|svn: E\d+)/.test(text)
}
