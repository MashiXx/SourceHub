// CodeMirror pieces of the Blame view: a read-only editor (same theme and highlighting as the diff
// view) whose gutter shows, on the first line of each group, who last changed it and when.
// CodeMirror renders only the visible lines, so a file with thousands of lines stays smooth.
import { EditorState, RangeSetBuilder, StateEffect, StateField, type Extension } from '@codemirror/state'
import { Decoration, EditorView, GutterMarker, drawSelection, gutter, highlightSpecialChars, lineNumbers, type DecorationSet } from '@codemirror/view'
import { syntaxHighlighting, type LanguageSupport } from '@codemirror/language'
import { diffHighlight, diffTheme } from '../components/DiffView.svelte'
import { commitHue, groupAt, type BlameGroup } from './blame-logic'

/** Display strings of one group's first line (built by the view: i18n, relative dates). */
export interface GroupText {
  author: string
  date: string
  id: string
  /** Tooltip: full details. */
  title: string
  uncommitted: boolean
}

export interface BlameOptions {
  groups: BlameGroup[]
  text: (g: BlameGroup) => GroupText
  /** A line was clicked or moved to with the keyboard (0-based). */
  onLine: (line: number) => void
  /** The gutter's commit was clicked / Enter on the current line. */
  onJump: (g: BlameGroup) => void
  aria: string
  describedby: string
  lang: LanguageSupport | null
}

class BlameMarker extends GutterMarker {
  constructor(
    readonly g: BlameGroup,
    readonly first: boolean,
    readonly s: GroupText,
  ) {
    super()
  }
  eq(o: BlameMarker) {
    return o.g === this.g && o.first === this.first && o.s.date === this.s.date
  }
  toDOM() {
    const el = document.createElement('div')
    el.className = 'cm-blameCell' + (this.first ? ' first' : '') + (this.g.uncommitted ? ' uncommitted' : '')
    el.style.setProperty('--blame-hue', String(this.g.uncommitted ? 0 : commitHue(this.g.hash)))
    if (!this.first) return el
    el.title = this.s.title
    const a = document.createElement('span')
    a.className = 'cm-blameAuthor'
    a.textContent = this.s.uncommitted ? this.s.author : this.s.author
    const d = document.createElement('span')
    d.className = 'cm-blameDate'
    d.textContent = this.s.date
    const h = document.createElement('span')
    h.className = 'cm-blameId'
    h.textContent = this.s.uncommitted ? '' : this.s.id
    el.append(a, d, h)
    return el
  }
}

const setCurrent = StateEffect.define<number>()

/** The current line (0-based) and its group are tinted. */
function currentField(groups: BlameGroup[]) {
  return StateField.define<{ line: number; deco: DecorationSet }>({
    create: () => ({ line: -1, deco: Decoration.none }),
    update(v, tr) {
      for (const e of tr.effects) {
        if (!e.is(setCurrent)) continue
        const line = e.value
        const gi = groupAt(groups, line)
        const b = new RangeSetBuilder<Decoration>()
        if (gi >= 0) {
          const g = groups[gi]
          const doc = tr.state.doc
          for (let i = g.start; i < g.start + g.count && i < doc.lines; i++) {
            b.add(doc.line(i + 1).from, doc.line(i + 1).from, Decoration.line({ class: i === line ? 'cm-blameCurLine' : 'cm-blameCurGroup' }))
          }
        }
        return { line, deco: b.finish() }
      }
      return v
    },
    provide: (f) => EditorView.decorations.from(f, (v) => v.deco),
  })
}

const blameTheme = EditorView.theme({
  '.cm-blameGutter': { width: '288px', backgroundColor: 'var(--diff-gutter)' },
  '.cm-blameGutter .cm-gutterElement': { padding: '0' },
  '.cm-blameCell': {
    boxSizing: 'border-box',
    display: 'flex',
    alignItems: 'center',
    gap: '8px',
    width: '100%',
    height: '100%',
    padding: '0 8px',
    fontFamily: 'var(--font-sans, system-ui)',
    fontSize: '12px',
    color: 'var(--text-muted)',
    borderLeft: '3px solid hsl(var(--blame-hue) 55% 55% / 0.85)',
    cursor: 'pointer',
    whiteSpace: 'nowrap',
  },
  '.cm-blameCell.first': { borderTop: '1px solid var(--border)' },
  '.cm-blameCell.uncommitted': { borderLeftColor: 'var(--modified)', fontStyle: 'italic' },
  '.cm-blameCell:hover': { color: 'var(--text)' },
  '.cm-blameAuthor': { flex: '1 1 0', minWidth: '0', overflow: 'hidden', textOverflow: 'ellipsis', color: 'var(--text)' },
  '.cm-blameDate': { flex: '0 0 auto', width: '78px', overflow: 'hidden', textOverflow: 'ellipsis' },
  '.cm-blameId': { flex: '0 0 auto', width: '62px', fontFamily: 'var(--font-mono)', fontSize: '11px' },
  '.cm-line.cm-blameCurGroup': { backgroundColor: 'color-mix(in srgb, var(--accent) 7%, transparent)' },
  '.cm-line.cm-blameCurLine': { backgroundColor: 'color-mix(in srgb, var(--accent) 16%, transparent)' },
})

export interface BlameEditor {
  view: EditorView
  /** Make `line` (0-based) current and scroll it into view. */
  show(line: number, scroll?: boolean): void
  destroy(): void
}

export function createBlame(parent: HTMLElement, lines: readonly string[], o: BlameOptions): BlameEditor {
  const groups = o.groups
  const marker = (view: EditorView, from: number): BlameMarker | null => {
    const n = view.state.doc.lineAt(from).number - 1
    const gi = groupAt(groups, n)
    if (gi < 0) return null
    const g = groups[gi]
    return new BlameMarker(g, g.start === n, g.start === n ? o.text(g) : { author: '', date: '', id: '', title: '', uncommitted: g.uncommitted })
  }
  const lineAt = (view: EditorView, pos: number) => view.state.doc.lineAt(pos).number - 1

  const ext: Extension[] = [
    lineNumbers(),
    gutter({
      class: 'cm-blameGutter',
      lineMarker: (view, line) => marker(view, line.from),
      lineMarkerChange: (u) => u.docChanged,
      initialSpacer: () => new BlameMarker({ start: 0, count: 1, hash: '', author: '', time: 0, summary: '', uncommitted: false }, false, { author: '', date: '', id: '', title: '', uncommitted: false }),
      domEventHandlers: {
        mousedown(view, line) {
          const n = lineAt(view, line.from)
          o.onLine(n)
          const gi = groupAt(groups, n)
          if (gi >= 0 && !groups[gi].uncommitted) o.onJump(groups[gi])
          return true
        },
      },
    }),
    highlightSpecialChars(),
    drawSelection(),
    EditorState.readOnly.of(true),
    EditorView.editable.of(false),
    EditorState.tabSize.of(4),
    diffTheme,
    blameTheme,
    syntaxHighlighting(diffHighlight),
    currentField(groups),
    // The read-only content is a Tab stop; the arrow keys move the current line (see BlameView).
    EditorView.contentAttributes.of({ 'aria-label': o.aria, 'aria-describedby': o.describedby, tabindex: '0' }),
    EditorView.domEventHandlers({
      mousedown(e, view) {
        const pos = view.posAtCoords({ x: e.clientX, y: e.clientY })
        if (pos !== null) o.onLine(lineAt(view, pos))
        return false
      },
    }),
    o.lang ?? [],
  ]
  const view = new EditorView({ parent, state: EditorState.create({ doc: lines.join('\n'), extensions: ext }) })
  return {
    view,
    show(line, scroll = true) {
      if (line < 0 || line >= view.state.doc.lines) return
      const effects: StateEffect<unknown>[] = [setCurrent.of(line)]
      if (scroll) effects.push(EditorView.scrollIntoView(view.state.doc.line(line + 1).from, { y: 'nearest', yMargin: 40 }))
      view.dispatch({ effects })
    },
    destroy: () => view.destroy(),
  }
}
