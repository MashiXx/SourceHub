import { beforeEach, describe, expect, it } from 'vitest'
import { CONSOLE_CAP, consoleRows, consoleStore, formatMillis, parseFileLine, visibleLines, type ConsoleLine } from './console.svelte'

let seq = 0
const line = (o: Partial<ConsoleLine> = {}): ConsoleLine => ({
  seq: ++seq, proc: 1, repoId: 'r1', kind: 'out', text: '', class: 'write', user: true, code: 0, millis: 0, time: 0, ...o,
})
const view = (o: Partial<{ lines: ConsoleLine[]; showBackground: boolean; scope: 'repo' | 'all'; query: string }>) => ({
  lines: [], showBackground: false, follow: true, scope: 'all' as const, query: '', ...o,
})

describe('parseFileLine', () => {
  it.each([
    ['U    trunk/a.c', { code: 'U', path: 'trunk/a.c' }],
    ['C    x', { code: 'C', path: 'x' }],
    [' U   y', { code: 'U', path: 'y' }],
    ['A    sub/thư mục/tệp.txt', { code: 'A', path: 'sub/thư mục/tệp.txt' }],
    ['D    old.txt', { code: 'D', path: 'old.txt' }],
    ['G    merged.c', { code: 'G', path: 'merged.c' }],
    ['UC   tree.c', { code: 'C', path: 'tree.c' }],
    ['   C tree-conflict.c', { code: 'C', path: 'tree-conflict.c' }],
    [' create mode 100644 src/a.ts', { code: 'A', path: 'src/a.ts' }],
    ['create mode 100644 src/a.ts', { code: 'A', path: 'src/a.ts' }],
    [' delete mode 100644 src/gone.ts', { code: 'D', path: 'src/gone.ts' }],
    [' src/b.ts | 4 ++--', { code: 'M', path: 'src/b.ts' }],
    [' img.png | Bin 10 -> 20 bytes', { code: 'M', path: 'img.png' }],
    [' rename old.ts => new.ts (100%)', { code: 'R', path: 'new.ts' }],
    [' rename src/{a.ts => b.ts} (90%)', { code: 'R', path: 'src/b.ts' }],
    [' rename {old => }/a.ts (100%)', { code: 'R', path: 'a.ts' }],
    [' rename src/{old => }/a.ts (100%)', { code: 'R', path: 'src/a.ts' }],
    [' {old => new}/a.ts | 0', { code: 'R', path: 'new/a.ts' }],
  ])('%j', (text, want) => {
    expect(parseFileLine(text)).toEqual(want)
  })
  it.each([
    "Updating '.':",
    'At revision 5.',
    'Updated to revision 1288.',
    'Summary of conflicts:',
    '  Text conflicts: 1',
    'Enumerating objects: 12, done.',
    ' 2 files changed, 3 insertions(+), 1 deletion(-)',
    '',
    '     ',
  ])('not a file line: %j', (text) => {
    expect(parseFileLine(text)).toBeNull()
  })
})

describe('visibleLines', () => {
  it('hides read-class unless showBackground', () => {
    const lines = [line({ proc: 1, kind: 'cmd', class: 'read', user: false, text: 'git status' }), line({ proc: 2, kind: 'cmd', class: 'write', user: false, text: 'svn update' })]
    expect(visibleLines(view({ lines }), 'r1').map((l) => l.text)).toEqual(['svn update'])
    expect(visibleLines(view({ lines, showBackground: true }), 'r1').map((l) => l.text)).toEqual(['git status', 'svn update'])
  })
  it('shows network commands only when the user started them (or showBackground)', () => {
    const lines = [line({ proc: 1, class: 'network', user: true, text: 'fetch' }), line({ proc: 2, class: 'network', user: false, text: 'ls-remote' })]
    expect(visibleLines(view({ lines }), 'r1').map((l) => l.text)).toEqual(['fetch'])
    expect(visibleLines(view({ lines, showBackground: true }), 'r1')).toHaveLength(2)
  })
  it('scope repo filters by repoId and keeps lines of no repo (clone/checkout)', () => {
    const lines = [line({ repoId: 'r1', text: 'a' }), line({ repoId: 'r2', text: 'b' }), line({ repoId: '', text: 'c' })]
    expect(visibleLines(view({ lines, scope: 'repo' }), 'r1').map((l) => l.text)).toEqual(['a', 'c'])
    expect(visibleLines(view({ lines, scope: 'repo' }), null).map((l) => l.text)).toEqual(['c'])
    expect(visibleLines(view({ lines, scope: 'all' }), 'r1').map((l) => l.text)).toEqual(['a', 'b', 'c'])
  })
  it('query keeps matching lines plus the command and exit line of their block', () => {
    const lines = [
      line({ proc: 5, kind: 'cmd', text: 'svn update' }),
      line({ proc: 5, text: 'U    src/main.c' }),
      line({ proc: 5, text: 'A    docs/new.txt' }),
      line({ proc: 5, kind: 'exit', text: '' }),
      line({ proc: 6, kind: 'cmd', text: 'svn commit' }),
      line({ proc: 6, kind: 'exit', text: '' }),
    ]
    expect(visibleLines(view({ lines, query: 'MAIN' }), 'r1').map((l) => l.text)).toEqual(['svn update', 'U    src/main.c', ''])
  })
})

describe('consoleRows', () => {
  it('groups lines into blocks per proc in order of first appearance', () => {
    const lines = [
      line({ proc: 1, kind: 'cmd', text: 'a' }),
      line({ proc: 2, kind: 'cmd', text: 'b' }),
      line({ proc: 1, text: 'a1' }),
      line({ proc: 2, kind: 'exit', text: '' }),
      line({ proc: 1, kind: 'exit', text: '' }),
    ]
    expect(consoleRows(lines).map((l) => `${l.proc}:${l.kind}`)).toEqual(['1:cmd', '1:out', '1:exit', '2:cmd', '2:exit'])
  })
})

describe('consoleStore', () => {
  beforeEach(() => consoleStore.clear())

  it('pushLines caps at 5000 keeping newest', () => {
    expect(CONSOLE_CAP).toBe(5000)
    const batch = Array.from({ length: 7000 }, (_, i) => line({ text: `l${i}` }))
    consoleStore.pushLines(batch.slice(0, 3000))
    consoleStore.pushLines(batch.slice(3000))
    expect(consoleStore.lines).toHaveLength(5000)
    expect(consoleStore.lines[0].text).toBe('l2000')
    expect(consoleStore.lines.at(-1)!.text).toBe('l6999')
  })
  it('merges overlapping history and live lines by seq', () => {
    const [a, b, c, d] = [line({ text: 'a' }), line({ text: 'b' }), line({ text: 'c' }), line({ text: 'd' })]
    consoleStore.pushLines([c, d]) // live event arrived before the history call returned
    consoleStore.pushLines([a, b, c]) // history overlaps
    expect(consoleStore.lines.map((l) => l.text)).toEqual(['a', 'b', 'c', 'd'])
    consoleStore.pushLines([d])
    expect(consoleStore.lines).toHaveLength(4)
  })
  it('clear drops lines and ignores replays of cleared lines', () => {
    const a = line({ text: 'a' })
    const b = line({ text: 'b' })
    consoleStore.pushLines([a, b])
    consoleStore.clear()
    expect(consoleStore.lines).toEqual([])
    consoleStore.pushLines([a, b]) // e.g. a stale history reply
    expect(consoleStore.lines).toEqual([])
    consoleStore.pushLines([line({ text: 'new' })])
    expect(consoleStore.lines.map((l) => l.text)).toEqual(['new'])
  })
  it('a history reply in flight during Clear is dropped', () => {
    const a = line({ text: 'a' })
    const b = line({ text: 'b' })
    const token = consoleStore.historyToken() // ConsoleHistory() requested
    consoleStore.clear() // user clears before the reply arrives (nothing was shown yet)
    consoleStore.pushHistory([a, b], token)
    expect(consoleStore.lines).toEqual([])
    // A request made after the clear is kept.
    const c = line({ text: 'c' })
    consoleStore.pushHistory([c], consoleStore.historyToken())
    expect(consoleStore.lines.map((l) => l.text)).toEqual(['c'])
  })
})

describe('formatMillis', () => {
  it.each([
    [0, '0 ms'],
    [350, '350 ms'],
    [1240, '1.2 s'],
    [125_000, '2 m 05 s'],
  ])('%d → %s', (ms, want) => expect(formatMillis(ms)).toBe(want))
})
