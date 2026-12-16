// CodeMirror pieces of the merge editor: read-only side panes with their changed lines marked,
// and the editable result pane, which tracks where each conflict chunk sits while the user edits
// (positions are mapped through every change) so "Take ours/theirs/…" replaces the right text.
import { EditorState, RangeSetBuilder, StateEffect, StateField, type Extension, type Text, type TransactionSpec } from '@codemirror/state'
import { Decoration, EditorView, lineNumbers, type DecorationSet } from '@codemirror/view'
import { syntaxHighlighting, type LanguageSupport } from '@codemirror/language'
import { minimalSetup } from 'codemirror'
import { diffHighlight, diffTheme } from '../components/DiffView.svelte'

/** A conflict chunk's place in the result. `initial` is its text when the editor opened (markers). */
export interface Region {
  chunk: number
  from: number
  to: number
  initial: string
}

/** Unresolved: the region still holds its conflict markers exactly. */
export function unresolved(state: EditorState, r: Region): boolean {
  return state.sliceDoc(r.from, r.to) === r.initial
}

/**
 * Maps string offsets of `text` to document positions. The editor keeps the file's own line
 * separator (EditorState.lineSeparator), so a "\r\n" counts as one position there but two
 * characters in the string.
 */
export function docPositions(text: string, eol: string): (offset: number) => number {
  if (eol.length === 1) return (o) => o
  const at: number[] = []
  for (let i = text.indexOf(eol); i >= 0; i = text.indexOf(eol, i + eol.length)) at.push(i)
  return (o) => {
    let lo = 0
    let hi = at.length
    while (lo < hi) {
      const mid = (lo + hi) >> 1
      if (at[mid] + eol.length <= o) lo = mid + 1
      else hi = mid
    }
    return o - lo * (eol.length - 1)
  }
}

const setCurrent = StateEffect.define<number>()

const regionsField = StateField.define<Region[]>({
  create: () => [],
  update(rs, tr) {
    if (!tr.docChanged) return rs
    // Start sticks left and end right, so text typed at a region's edges joins the region.
    return rs.map((r) => {
      const from = tr.changes.mapPos(r.from, -1)
      return { ...r, from, to: Math.max(from, tr.changes.mapPos(r.to, 1)) }
    })
  },
})

const currentField = StateField.define<number>({
  create: () => -1,
  update(v, tr) {
    for (const e of tr.effects) if (e.is(setCurrent)) return e.value
    return v
  },
})

/** Line classes for [from, to) (no line for an empty range). */
function addLines(b: { line: number; cls: string }[], doc: Text, from: number, to: number, cls: string) {
  if (to <= from) return
  const first = doc.lineAt(from).number
  const last = doc.lineAt(Math.max(from, to - 1)).number
  for (let n = first; n <= last; n++) b.push({ line: n, cls })
}

function lineDecorations(doc: Text, marks: { line: number; cls: string }[]): DecorationSet {
  const byLine = new Map<number, string[]>()
  for (const m of marks) byLine.set(m.line, [...(byLine.get(m.line) ?? []), m.cls])
  const b = new RangeSetBuilder<Decoration>()
  for (const n of [...byLine.keys()].sort((x, y) => x - y)) {
    b.add(doc.line(n).from, doc.line(n).from, Decoration.line({ class: byLine.get(n)!.join(' ') }))
  }
  return b.finish()
}

const resultDecorations = EditorView.decorations.compute([regionsField, currentField, 'doc'], (state) => {
  const marks: { line: number; cls: string }[] = []
  const cur = state.field(currentField)
  state.field(regionsField).forEach((r, i) => {
    addLines(marks, state.doc, r.from, r.to, unresolved(state, r) ? 'cm-mConflict' : 'cm-mResolved')
    if (i === cur) addLines(marks, state.doc, r.from, r.to, 'cm-mCurrent')
  })
  return lineDecorations(state.doc, marks)
})

const mergeTheme = EditorView.theme({
  '.cm-content': { caretColor: 'var(--text)' },
  '.cm-cursor': { borderLeftColor: 'var(--text)' },
  '.cm-mConflict': { backgroundColor: 'var(--conflict-bg)' },
  '.cm-mResolved': { backgroundColor: 'var(--diff-add-line)' },
  '.cm-mChanged': { backgroundColor: 'var(--diff-add-line)' },
  '.cm-mCurrent': { boxShadow: 'inset 3px 0 0 var(--accent)' },
})

function common(label: string, lang: LanguageSupport | null, eol: string): Extension[] {
  return [
    // Keep the file's line separator: the saved text must equal what was edited, byte for byte.
    EditorState.lineSeparator.of(eol),
    lineNumbers(),
    EditorState.tabSize.of(4),
    diffTheme,
    mergeTheme,
    syntaxHighlighting(diffHighlight),
    lang ?? [],
    EditorView.contentAttributes.of({ 'aria-label': label }),
  ]
}

/** A read-only side pane; `marks` are string offsets of changed/conflicting text. */
export function createSide(
  parent: HTMLElement,
  text: string,
  marks: { from: number; to: number; conflict: boolean }[],
  label: string,
  lang: LanguageSupport | null,
  eol: string,
): EditorView {
  const pos = docPositions(text, eol)
  const deco = (doc: Text) => {
    const ms: { line: number; cls: string }[] = []
    for (const m of marks) addLines(ms, doc, pos(m.from), pos(m.to), m.conflict ? 'cm-mConflict' : 'cm-mChanged')
    return lineDecorations(doc, ms)
  }
  const state = EditorState.create({
    doc: text,
    extensions: [
      ...common(label, lang, eol),
      EditorState.readOnly.of(true),
      EditorView.editable.of(false),
      EditorView.contentAttributes.of({ tabindex: '0' }),
      EditorView.decorations.of((v) => deco(v.state.doc)),
    ],
  })
  return new EditorView({ state, parent })
}

/**
 * State of the result pane. `regions` hold string offsets into text (converted here). onChange
 * runs after every document change.
 */
export function resultState(
  text: string,
  regions: Region[],
  label: string,
  lang: LanguageSupport | null,
  eol: string,
  onChange: () => void = () => {},
): EditorState {
  const pos = docPositions(text, eol)
  const rs = regions.map((r) => ({ ...r, from: pos(r.from), to: pos(r.to) }))
  return EditorState.create({
    doc: text,
    extensions: [
      minimalSetup,
      ...common(label, lang, eol),
      regionsField.init(() => rs),
      currentField,
      resultDecorations,
      EditorView.updateListener.of((u) => {
        if (u.docChanged) onChange()
      }),
    ],
  })
}

/** The editable result pane (see resultState). */
export function createResult(parent: HTMLElement, state: EditorState): EditorView {
  return new EditorView({ state, parent })
}

/** The result text, with the file's own line separators. */
export function resultText(view: EditorView): string {
  return view.state.sliceDoc()
}

/** Number of regions still holding their conflict markers. */
export function unresolvedCount(view: EditorView | EditorState): number {
  const state = 'state' in view ? view.state : view
  return regionsOf(state).filter((r) => unresolved(state, r)).length
}

export function regionsOf(view: EditorView | EditorState): Region[] {
  return ('state' in view ? view.state : view).field(regionsField)
}

/** Transaction replacing region i's text (a choice); the region stays tracked (possibly empty). */
export function replaceRegionSpec(state: EditorState, i: number, text: string): TransactionSpec {
  const r = state.field(regionsField)[i]
  if (!r) return {}
  return { changes: { from: r.from, to: r.to, insert: text }, userEvent: 'input.merge' }
}

export function replaceRegion(view: EditorView, i: number, text: string) {
  view.dispatch(replaceRegionSpec(view.state, i, text))
}

/** Mark region i current, move the cursor to it and scroll it into view. */
export function focusRegion(view: EditorView, i: number) {
  const r = regionsOf(view)[i]
  if (!r) return
  view.dispatch({
    effects: [setCurrent.of(i), EditorView.scrollIntoView(r.from, { y: 'center' })],
    selection: { anchor: r.from },
  })
}

/** Scroll a side pane so that string offset `offset` of its text is centered. */
export function scrollTo(view: EditorView, offset: number, eol: string) {
  const text = view.state.sliceDoc()
  const pos = docPositions(text, eol)(Math.min(offset, text.length))
  view.dispatch({ effects: EditorView.scrollIntoView(Math.min(pos, view.state.doc.length), { y: 'center' }) })
}
