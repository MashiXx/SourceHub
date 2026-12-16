// CodeMirror extension for hunk/line selection in the Local Changes diff (see line-select.ts):
// a selection gutter (one box per changed line; click, Shift+click, drag), a highlight on
// selected lines and a header above each hunk with its actions (Stage/Unstage/Discard hunk).
//
// Lines are identified by their line number in each side's document, never by CodeMirror's own
// chunks: in the unified view a deleted line is mapped through the original document
// (chunk.fromA + its row in the deletion widget), so a chunk that CodeMirror groups differently
// from our hunks can never select the wrong line — at worst a row is not selectable.
import { StateEffect, StateField, type EditorState, type Extension, type Range } from '@codemirror/state'
import {
  BlockType,
  Decoration,
  EditorView,
  GutterMarker,
  ViewPlugin,
  WidgetType,
  gutter,
  type BlockInfo,
  type DecorationSet,
  type ViewUpdate,
} from '@codemirror/view'
import { getChunks, getOriginalDoc } from '@codemirror/merge'
import { changeIndex, type Hunk, type LineAction } from './line-select'

/** Which document an editor shows: the left (old) or right (new) side, or the unified view. */
export type SelView = 'old' | 'new' | 'unified'

export interface HunkButton {
  action: LineAction
  label: string
  title: string
  danger?: boolean
}

export interface SelectHost {
  hunks: readonly Hunk[]
  isSelected(id: number): boolean
  /** Gutter press on change line `id` (shift: extend from the last anchor). */
  press(id: number, shift: boolean, view: SelView): void
  /** Pointer moved over change line `id` while the button is held. */
  dragTo(id: number, view: SelView): void
  release(): void
  /** Header buttons (empty on the old side of the split view). */
  buttons(view: SelView): HunkButton[]
  isBusy(): boolean
  /** Offered but unavailable right now. */
  isDisabled(action: LineAction): boolean
  onHunk(hunk: number, action: LineAction): void
  /** Accessible name of a hunk header ("Hunk @@ -1,2 +1,3 @@"). */
  hunkLabel(range: string): string
  /** Tooltip of the selection gutter. */
  hint: string
}

/** Dispatch (no payload) after the selection changed, so markers and highlights redraw. */
export const selectionChanged = StateEffect.define<null>()

/** "@@ -a,b +c,d @@" (1-based, like git). */
export function hunkRange(h: Hunk): string {
  const len = (s: number, e: number) => e - s
  const start = (s: number, e: number) => (e > s ? s + 1 : s)
  return `@@ -${start(h.oldStart, h.oldEnd)},${len(h.oldStart, h.oldEnd)} +${start(h.newStart, h.newEnd)},${len(h.newStart, h.newEnd)} @@`
}

function box(on: boolean, title: string): HTMLElement {
  const el = document.createElement('div')
  el.className = on ? 'cm-selBox on' : 'cm-selBox'
  el.title = title
  return el
}

class BoxMarker extends GutterMarker {
  constructor(
    readonly on: boolean,
    readonly title: string,
  ) {
    super()
  }
  eq(o: GutterMarker) {
    return o instanceof BoxMarker && o.on === this.on && o.title === this.title
  }
  toDOM() {
    return box(this.on, this.title)
  }
}

/** Boxes for the rows of a unified-view deletion widget (null: row is not a change). */
class RowsMarker extends GutterMarker {
  constructor(
    readonly rows: (boolean | null)[],
    readonly title: string,
  ) {
    super()
  }
  eq(o: GutterMarker) {
    return o instanceof RowsMarker && o.rows.join() === this.rows.join() && o.title === this.title
  }
  toDOM() {
    const el = document.createElement('div')
    el.className = 'cm-selRows'
    for (const r of this.rows) {
      const row = el.appendChild(document.createElement('div'))
      row.className = 'cm-selRow'
      if (r !== null) row.appendChild(box(r, this.title))
    }
    return el
  }
}

class HeaderWidget extends WidgetType {
  constructor(
    readonly hunk: number,
    readonly range: string,
    readonly host: SelectHost,
    readonly view: SelView,
  ) {
    super()
  }
  eq(o: WidgetType) {
    return o instanceof HeaderWidget && o.hunk === this.hunk && o.range === this.range && o.view === this.view
  }
  toDOM() {
    const outer = document.createElement('div')
    outer.className = 'cm-hunkHeader'
    // The content can be far wider than the viewport: the inner row sticks to the left edge.
    const el = outer.appendChild(document.createElement('div'))
    el.className = 'cm-hunkInner'
    el.setAttribute('role', 'group')
    el.setAttribute('aria-label', this.host.hunkLabel(this.range))
    const r = el.appendChild(document.createElement('span'))
    r.className = 'cm-hunkRange'
    r.textContent = this.range
    for (const b of this.host.buttons(this.view)) {
      const btn = el.appendChild(document.createElement('button'))
      btn.type = 'button'
      btn.className = b.danger ? 'cm-hunkBtn danger' : 'cm-hunkBtn'
      btn.textContent = b.label
      btn.title = b.title
      btn.dataset.action = b.action
      // Mouse shortcut only: one Tab stop per hunk would bury the rest of the window behind
      // dozens of stops. Keyboard users select a hunk with ] / [ and press S / U / Delete.
      btn.tabIndex = -1
      btn.addEventListener('mousedown', (e) => e.preventDefault())
      btn.addEventListener('click', (e) => {
        e.preventDefault()
        if (!this.host.isBusy() && !this.host.isDisabled(b.action)) this.host.onHunk(this.hunk, b.action)
      })
    }
    return outer
  }
  ignoreEvent() {
    return true
  }
  get estimatedHeight() {
    return 26
  }
}

/** The deletion chunk (unified view) whose widget sits at `pos`, with its first old line (0-based) and row count. */
function deletedRowsAt(state: EditorState, pos: number): { first: number; count: number } | null {
  const chunk = getChunks(state)?.chunks.find((c) => c.fromB === pos && c.fromA < c.toA)
  if (!chunk) return null
  const orig = getOriginalDoc(state)
  const first = orig.lineAt(chunk.fromA).number - 1
  const last = orig.lineAt(chunk.endA).number - 1
  return { first, count: last - first + 1 }
}

/** Selection id under a viewport y coordinate, or -1. */
function idAt(view: EditorView, host: SelectHost, sel: SelView, clientY: number): number {
  const y = clientY - view.documentTop
  let block: BlockInfo = view.lineBlockAtHeight(y)
  if (Array.isArray(block.type)) block = (block.type as BlockInfo[]).find((b) => y >= b.top && y < b.bottom) ?? block
  if (block.type === BlockType.Text) {
    const line = view.state.doc.lineAt(block.from).number - 1
    return changeIndex(host.hunks, sel === 'old' ? 'old' : 'new', line)
  }
  if (sel === 'unified' && block.type === BlockType.WidgetBefore && !(block.widget instanceof HeaderWidget)) {
    const rows = deletedRowsAt(view.state, block.from)
    if (!rows || block.height <= 0) return -1
    const i = Math.min(rows.count - 1, Math.max(0, Math.floor(((y - block.top) / block.height) * rows.count)))
    return changeIndex(host.hunks, 'old', rows.first + i)
  }
  return -1
}

function selectionGutter(host: SelectHost, sel: SelView): Extension {
  const side = sel === 'old' ? 'old' : 'new'
  const on = new BoxMarker(true, host.hint)
  const off = new BoxMarker(false, host.hint)
  return gutter({
    class: 'cm-selGutter',
    lineMarker(view, line) {
      const id = changeIndex(host.hunks, side, view.state.doc.lineAt(line.from).number - 1)
      if (id < 0) return null
      return host.isSelected(id) ? on : off
    },
    lineMarkerChange: (u) => u.transactions.some((tr) => tr.effects.some((e) => e.is(selectionChanged))),
    widgetMarker(view, widget, block) {
      if (sel !== 'unified' || widget instanceof HeaderWidget) return null
      const rows = deletedRowsAt(view.state, block.from)
      if (!rows) return null
      const states: (boolean | null)[] = []
      for (let i = 0; i < rows.count; i++) {
        const id = changeIndex(host.hunks, 'old', rows.first + i)
        states.push(id < 0 ? null : host.isSelected(id))
      }
      return new RowsMarker(states, host.hint)
    },
    domEventHandlers: {
      mousedown(view, _line, event) {
        const e = event as MouseEvent
        if (e.button !== 0) return false
        const id = idAt(view, host, sel, e.clientY)
        if (id < 0) return false
        e.preventDefault()
        // Keyboard actions (S / U / Delete) follow the focus: keep it in this diff.
        view.contentDOM.focus({ preventScroll: true })
        host.press(id, e.shiftKey, sel)
        const move = (m: MouseEvent) => {
          const to = idAt(view, host, sel, m.clientY)
          if (to >= 0) host.dragTo(to, sel)
        }
        const up = () => {
          window.removeEventListener('mousemove', move)
          window.removeEventListener('mouseup', up)
          host.release()
        }
        window.addEventListener('mousemove', move)
        window.addEventListener('mouseup', up)
        return true
      },
    },
  })
}

/** Hunk headers: block widgets above each hunk's first line (static for a read-only document). */
function headers(host: SelectHost, sel: SelView): Extension {
  const field = StateField.define<DecorationSet>({
    create(state) {
      const ranges: Range<Decoration>[] = []
      host.hunks.forEach((h, i) => {
        const line = sel === 'old' ? h.oldStart : h.newStart
        const pos = state.doc.line(Math.min(line + 1, state.doc.lines)).from
        ranges.push(Decoration.widget({ widget: new HeaderWidget(i, hunkRange(h), host, sel), block: true, side: -2 }).range(pos))
      })
      return Decoration.set(ranges, true)
    },
    update: (v) => v,
    provide: (f) => EditorView.decorations.from(f),
  })
  return field
}

/** Highlight of selected lines: line decorations for real lines, a class on unified deletion rows. */
function highlights(host: SelectHost, sel: SelView): Extension {
  const side = sel === 'old' ? 'old' : 'new'
  const lineDeco = Decoration.line({ class: 'cm-selLine' })
  const build = (state: EditorState) => {
    const ranges: Range<Decoration>[] = []
    let id = 0 // selection ids run hunk by hunk: deletions, then additions
    for (const h of host.hunks) {
      const dels = h.oldEnd - h.oldStart
      const adds = h.newEnd - h.newStart
      const [from, to, first] = side === 'old' ? [h.oldStart, h.oldEnd, id] : [h.newStart, h.newEnd, id + dels]
      for (let l = from; l < to && l < state.doc.lines; l++) {
        if (host.isSelected(first + l - from)) ranges.push(lineDeco.range(state.doc.line(l + 1).from))
      }
      id += dels + adds
    }
    return Decoration.set(ranges, true)
  }
  return ViewPlugin.fromClass(
    class {
      decorations: DecorationSet
      constructor(readonly view: EditorView) {
        this.decorations = build(view.state)
        this.syncRows()
      }
      update(u: ViewUpdate) {
        if (u.transactions.some((tr) => tr.effects.some((e) => e.is(selectionChanged)))) this.decorations = build(u.state)
        this.syncRows()
      }
      /** Unified view: mark selected rows inside the deletion widgets (their DOM is not decorated by CodeMirror). */
      syncRows() {
        if (sel !== 'unified') return
        this.view.requestMeasure({
          read: (view) => {
            const out: [HTMLElement, boolean][] = []
            for (const dom of view.contentDOM.querySelectorAll<HTMLElement>('.cm-deletedChunk')) {
              let pos: number
              try {
                pos = view.posAtDOM(dom)
              } catch {
                continue
              }
              const rows = deletedRowsAt(view.state, pos)
              if (!rows) continue
              dom.querySelectorAll<HTMLElement>('.cm-deletedLine').forEach((row, i) => {
                const id = i < rows.count ? changeIndex(host.hunks, 'old', rows.first + i) : -1
                out.push([row, id >= 0 && host.isSelected(id)])
              })
            }
            return out
          },
          write: (rows) => {
            for (const [row, on] of rows) row.classList.toggle('cm-selLine', on)
          },
        })
      }
    },
    { decorations: (v) => v.decorations },
  )
}

/** Everything one editor needs for selection: gutter, highlights and hunk headers. */
export function lineSelection(host: SelectHost, sel: SelView): Extension {
  return [selectionGutter(host, sel), highlights(host, sel), headers(host, sel)]
}
