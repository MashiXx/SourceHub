<script lang="ts" module>
  import { EditorState, type Extension } from '@codemirror/state'
  import { EditorView, lineNumbers, highlightSpecialChars, drawSelection } from '@codemirror/view'
  import { HighlightStyle, LanguageDescription, syntaxHighlighting, type LanguageSupport } from '@codemirror/language'
  import { languages } from '@codemirror/language-data'
  import { tags as t } from '@lezer/highlight'

  import { t as tr } from '../i18n/index.svelte'
  import type { FileDiff as FileDiffT } from '../api'
  import type { LineAction } from './line-select'
  export type { DiffMode } from '../diff-mode.svelte'

  /** Hunk/line staging of a Local Changes diff (absent for commit diffs: nothing is selectable). */
  export interface LineStaging {
    /** Repo whose Local Changes diff this is (selection is published for the command registry). */
    repoId: string
    /** Offered actions: unstaged diff → stage, discard; staged diff → unstage. Empty: no selection UI. */
    actions: LineAction[]
    /** Offered but unavailable right now (e.g. discard while the status is refreshing); changes
     *  without rebuilding the editors. */
    disabled: LineAction[]
    /** A mutation of the repo is running: actions are refused (selection still works). */
    busy: boolean
    /** Apply: `content` is the new full text of the rewritten side, built from `diff`. */
    apply: (r: { action: LineAction; content: string; diff: FileDiffT; count: number }) => Promise<void>
  }

  // Colors come from the global --syn-* tokens in app.css (light/dark switch via data-theme).
  const highlight = HighlightStyle.define([
    { tag: [t.keyword, t.controlKeyword, t.moduleKeyword, t.operatorKeyword, t.definitionKeyword], color: 'var(--syn-keyword)' },
    { tag: [t.string, t.special(t.string), t.regexp, t.character], color: 'var(--syn-string)' },
    { tag: [t.number, t.bool, t.null, t.atom, t.unit], color: 'var(--syn-number)' },
    { tag: [t.comment, t.lineComment, t.blockComment, t.docComment, t.meta], color: 'var(--syn-comment)', fontStyle: 'italic' },
    { tag: [t.function(t.variableName), t.function(t.propertyName), t.macroName], color: 'var(--syn-function)' },
    { tag: [t.typeName, t.className, t.namespace, t.standard(t.typeName)], color: 'var(--syn-type)' },
    { tag: [t.tagName, t.angleBracket], color: 'var(--syn-tag)' },
    { tag: [t.attributeName, t.propertyName, t.labelName], color: 'var(--syn-property)' },
    { tag: [t.definition(t.variableName), t.constant(t.variableName), t.self], color: 'var(--syn-variable)' },
    { tag: [t.operator, t.punctuation, t.separator, t.bracket], color: 'var(--syn-punct)' },
    { tag: [t.heading], color: 'var(--syn-keyword)', fontWeight: '600' },
    { tag: [t.link, t.url], color: 'var(--syn-string)', textDecoration: 'underline' },
    { tag: [t.emphasis], fontStyle: 'italic' },
    { tag: [t.strong], fontWeight: '600' },
    { tag: [t.inserted], color: 'var(--added)' },
    { tag: [t.deleted], color: 'var(--deleted)' },
    { tag: [t.invalid], color: 'var(--deleted)' },
  ])

  const mix = (v: string, pct: number) => `color-mix(in srgb, var(${v}) ${pct}%, transparent)`

  const theme = EditorView.theme({
    '&': {
      height: '100%',
      backgroundColor: 'var(--surface-1)',
      color: 'var(--text)',
      fontSize: '12px',
    },
    '&.cm-focused': { outline: 'none' },
    '&.cm-focused:has(:focus-visible)': { outline: '2px solid var(--focus-ring)', outlineOffset: '-2px' },
    '.cm-scroller': { fontFamily: '"JetBrains Mono", ui-monospace, monospace', lineHeight: '20px' },
    '.cm-content': { padding: '4px 0', caretColor: 'transparent' },
    '.cm-line': { padding: '0 12px 0 8px' },
    '.cm-gutters': {
      backgroundColor: 'var(--diff-gutter)',
      color: 'var(--text-muted)',
      borderRight: '1px solid var(--border)',
    },
    '.cm-lineNumbers .cm-gutterElement': { padding: '0 8px 0 12px', minWidth: '36px' },
    '.cm-selectionBackground, &.cm-focused .cm-selectionBackground, ::selection': {
      backgroundColor: `${mix('--accent', 28)} !important`,
    },
    // Changed lines: old side red-tinted, new side green-tinted.
    '&.cm-merge-a .cm-changedLine, .cm-deletedChunk': { backgroundColor: 'var(--diff-del-line) !important' },
    '&.cm-merge-b .cm-changedLine, .cm-inlineChangedLine': { backgroundColor: 'var(--diff-add-line) !important' },
    '&.cm-merge-a .cm-changedText, .cm-deletedChunk .cm-deletedText': {
      background: 'var(--diff-del-text) !important',
      borderRadius: '2px',
    },
    '&.cm-merge-b .cm-changedText': { background: 'var(--diff-add-text) !important', borderRadius: '2px' },
    '&.cm-merge-b .cm-deletedText': { background: 'var(--diff-del-text) !important' },
    '.cm-deletedChunk': { paddingLeft: '8px !important' },
    // Change gutter markers.
    '.cm-changeGutter': { width: '3px', paddingLeft: '0' },
    '&.cm-merge-a .cm-changedLineGutter, .cm-deletedLineGutter': { background: 'var(--deleted) !important' },
    '&.cm-merge-b .cm-changedLineGutter': { background: 'var(--added) !important' },
    '.cm-inlineChangedLineGutter': { background: 'var(--modified) !important' },
    // Collapsed unchanged regions.
    '.cm-collapsedLines': {
      color: 'var(--text-muted) !important',
      background: 'var(--diff-gutter) !important',
      borderTop: '1px solid var(--border)',
      borderBottom: '1px solid var(--border)',
      fontFamily: 'var(--font-sans, system-ui)',
      fontSize: '12px',
      padding: '4px 12px !important',
    },
    '.cm-collapsedLines:hover': { color: 'var(--text) !important', background: 'var(--surface-2) !important' },
    // Hunk/line selection (Local Changes only; see diff-select.ts).
    '.cm-selGutter .cm-gutterElement': { width: '18px', cursor: 'pointer' },
    '.cm-selBox': {
      boxSizing: 'border-box',
      width: '11px',
      height: '11px',
      margin: '4.5px auto 0',
      border: '1.5px solid var(--text-muted)',
      borderRadius: '3px',
      opacity: '0.45',
      transition: 'opacity var(--dur-fast) var(--ease-out)',
    },
    '.cm-selGutter .cm-gutterElement:hover .cm-selBox, .cm-selRow:hover .cm-selBox': { opacity: '1', borderColor: 'var(--accent)' },
    '.cm-selBox.on': { opacity: '1', background: 'var(--accent)', borderColor: 'var(--accent)', position: 'relative' },
    '.cm-selBox.on::after': {
      content: '""',
      position: 'absolute',
      left: '2.5px',
      top: '0px',
      width: '3px',
      height: '6px',
      border: 'solid var(--button-primary-text)',
      borderWidth: '0 1.5px 1.5px 0',
      transform: 'rotate(45deg)',
    },
    '.cm-selRows': { display: 'flex', flexDirection: 'column' },
    '.cm-selRow': { height: '20px' },
    '.cm-line.cm-selLine, .cm-deletedLine.cm-selLine': {
      backgroundImage: `linear-gradient(${mix('--accent', 22)}, ${mix('--accent', 22)})`,
      boxShadow: 'inset 2px 0 0 var(--accent)',
    },
    '.cm-hunkHeader': {
      boxSizing: 'border-box',
      height: '26px',
      borderTop: '1px solid var(--border)',
      borderBottom: '1px solid var(--border)',
      background: 'var(--diff-gutter)',
      color: 'var(--text-muted)',
      fontFamily: 'var(--font-sans, system-ui)',
      fontSize: '11px',
    },
    '.cm-hunkInner': {
      position: 'sticky',
      left: '0',
      display: 'inline-flex',
      alignItems: 'center',
      gap: '8px',
      height: '24px',
      padding: '0 8px',
    },
    '.cm-hunkRange': { whiteSpace: 'nowrap', fontFamily: 'var(--font-mono)' },
    '.cm-hunkBtn': {
      height: '20px',
      padding: '0 8px',
      border: '1px solid var(--border)',
      borderRadius: '5px',
      background: 'var(--surface-1)',
      color: 'var(--text)',
      font: 'inherit',
      cursor: 'pointer',
      opacity: '0',
      transition: 'opacity var(--dur-fast) var(--ease-out)',
    },
    '.cm-hunkHeader:hover .cm-hunkBtn, .cm-hunkHeader:focus-within .cm-hunkBtn': { opacity: '1' },
    '.cm-hunkBtn:hover': { background: 'var(--surface-2)' },
    '.cm-hunkBtn.danger:hover': { color: 'var(--deleted)' },
    '.cm-hunkBtn:focus-visible': { outline: '2px solid var(--focus-ring)', outlineOffset: '1px' },
  })

  /** Worker time budget for computing the hunks of a selectable diff. */
  const HUNKS_BUDGET_MS = 1000

  /** Above this many characters (old + new) the diff is shown without syntax highlighting. */
  const PLAIN_TEXT_CHARS = 1_000_000

  const langCache = new Map<string, Promise<LanguageSupport | null>>()
  export function loadLanguage(path: string): Promise<LanguageSupport | null> {
    const desc = LanguageDescription.matchFilename(languages, path.split('/').pop() ?? path)
    if (!desc) return Promise.resolve(null)
    let p = langCache.get(desc.name)
    if (!p) {
      p = desc.load().catch(() => null)
      langCache.set(desc.name, p)
    }
    return p
  }

  /** Shared with the merge editor (same look in both themes). */
  export const diffTheme = theme
  export const diffHighlight = highlight

  function baseExtensions(lang: LanguageSupport | null): Extension[] {
    return [
      lineNumbers(),
      highlightSpecialChars(),
      drawSelection(),
      EditorState.readOnly.of(true),
      EditorView.editable.of(false),
      EditorState.tabSize.of(4),
      EditorState.phrases.of({ '$ unchanged lines': tr('diff.unchangedLines'), '$ more lines': tr('diff.moreLines') }),
      theme,
      syntaxHighlighting(highlight),
      lang ?? [],
    ]
  }

  /**
   * Accessible name of an editor's content (side or unified) plus the change summary. The
   * read-only content is a Tab stop, so keyboard users reach each named side (and scroll it with
   * the arrow / Page keys) instead of an anonymous scroll container.
   */
  function ariaExtension(label: string, describedby: string): Extension {
    return EditorView.contentAttributes.of({ 'aria-label': label, 'aria-describedby': describedby, tabindex: '0' })
  }
</script>

<script lang="ts">
  import { untrack } from 'svelte'
  import { MergeView, unifiedMergeView } from '@codemirror/merge'
  import { Columns2, Rows2, FileX2, FileWarning, FileCheck2, MousePointerClick, LoaderCircle, Plus, Minus, Trash2, X } from '@lucide/svelte'
  import type { FileDiff } from '../api'
  import type { Change } from '@codemirror/merge'
  import { cachedOverride, diffAsync, hunksAsync, normalizeEol } from './line-diff-async'
  import { diffMode, setDiffMode } from '../diff-mode.svelte'
  import { i18n, tn } from '../i18n/index.svelte'
  import { lineSelection, selectionChanged, type SelView, type SelectHost } from './diff-select'
  import { lineTargets } from '../line-selection.svelte'
  import { handleScopedShortcut } from '../commands'
  import { applySelection, hunkIds, lineSelectable, rangeIds, type Hunk } from './line-select'
  import { diffStatsText } from '../a11y/labels'
  import { baseName } from '../format'
  import ImageDiff from './ImageDiff.svelte'

  let { diff, loading = false, lines = null }: { diff: FileDiff | null; loading?: boolean; lines?: LineStaging | null } = $props()

  /** Only a change of the offered actions rebuilds the editors (not every new `lines` object). */
  const actionsKey = $derived(lines?.actions.join(',') ?? '')

  // Line selection state. Kept outside Svelte's reactivity (CodeMirror reads it while the editors
  // are built inside the effect below); selCount mirrors its size for the template.
  /** Diff and hunks the current editors were built from (selection ids index into these hunks). */
  let selDiff: FileDiff | null = null
  let selHunks: Hunk[] | null = null
  let selection = new Set<number>()
  let selCount = $state(0)
  /** True while the shown diff offers line selection (hunks computed). */
  let selectable = $state(false)
  /** Line selection was offered but the hunks could not be computed (too large / no worker). */
  let selUnavailable = $state(false)
  let editors: EditorView[] = []
  let anchor = -1
  let dragBase: Set<number> | null = null
  let dragAdd = true

  function setSelection(s: Set<number>) {
    selection = s
    selCount = s.size
    for (const v of editors) v.dispatch({ effects: selectionChanged.of(null) })
  }
  function clearSelection() {
    anchor = -1
    kbdHunk = -1
    if (selection.size) setSelection(new Set())
  }
  function pressLine(id: number, shift: boolean, view: SelView) {
    const hs = selHunks
    if (!hs) return
    if (shift && anchor >= 0) {
      const s = new Set(selection)
      for (const i of rangeIds(hs, anchor, id, view)) s.add(i)
      dragBase = null
      setSelection(s)
      return
    }
    anchor = id
    dragBase = new Set(selection)
    dragAdd = !selection.has(id)
    dragLine(id, view)
  }
  function dragLine(id: number, view: SelView) {
    const hs = selHunks
    if (!hs || !dragBase || anchor < 0) return
    const s = new Set(dragBase)
    for (const i of rangeIds(hs, anchor, id, view)) {
      if (dragAdd) s.add(i)
      else s.delete(i)
    }
    setSelection(s)
  }

  const actionLabel: Record<LineAction, { hunk: string; lines: string; key: string }> = {
    stage: { hunk: 'diff.stageHunk', lines: 'diff.stageLines', key: 'S' },
    unstage: { hunk: 'diff.unstageHunk', lines: 'diff.unstageLines', key: 'U' },
    discard: { hunk: 'diff.discardHunk', lines: 'diff.discardLines', key: 'Delete' },
  }

  /** Build the new content from the editors' diff and hand it to the owner (confirm, backend call). */
  async function applyLines(action: LineAction, ids?: number[]) {
    const l = lines
    const d = selDiff
    const hs = selHunks
    if (!l || !d || !hs || l.busy || !l.actions.includes(action) || l.disabled.includes(action)) return
    const set = ids ? new Set(ids) : selection
    if (!set.size) return
    const content = applySelection(d.old ?? '', d.new ?? '', set, action, hs)
    await l.apply({ action, content, diff: d, count: set.size })
  }

  /** Hunk last selected with ] / [ (keyboard path to the hunk actions). */
  let kbdHunk = -1

  /** Select all lines of the next (dir 1) or previous (dir -1) hunk and scroll it into view. */
  function stepHunk(dir: 1 | -1) {
    const hs = selHunks
    if (!hs?.length) return
    const cur = kbdHunk >= 0 && kbdHunk < hs.length ? kbdHunk : dir === 1 ? -1 : hs.length
    kbdHunk = Math.min(hs.length - 1, Math.max(0, cur + dir))
    anchor = -1
    setSelection(new Set(hunkIds(hs, kbdHunk)))
    const v = editors[editors.length - 1] // right side or the unified editor
    if (v) {
      const h = hs[kbdHunk]
      const pos = v.state.doc.line(Math.min(h.newStart + 1, v.state.doc.lines)).from
      v.dispatch({ effects: EditorView.scrollIntoView(pos, { y: 'center' }) })
    }
  }

  // Publish the selection for the command registry (menus + the scoped S / U / Delete / ] / [
  // shortcuts, gated there by the repo's idle / no-mutation state).
  $effect(() => {
    const l = lines
    const n = selCount
    if (!l || !selectable) return
    const id = l.repoId
    lineTargets[id] = {
      owner: uid,
      count: n,
      hunks: untrack(() => selHunks?.length ?? 0),
      actions: [...l.actions],
      disabled: [...l.disabled],
      run: (a) => void applyLines(a),
      step: stepHunk,
    }
    return () => {
      if (lineTargets[id]?.owner === uid) delete lineTargets[id]
    }
  })

  function onKey(e: KeyboardEvent) {
    if (!lines || !selectable) return
    const el = e.target as HTMLElement | null
    if (el?.closest('input, textarea, select, [contenteditable="true"]')) return
    if (e.key === 'Escape' && selCount && !e.ctrlKey && !e.metaKey && !e.altKey && !e.shiftKey) {
      e.preventDefault()
      clearSelection()
      return
    }
    // S / U / Delete / ] / [ are registry commands scoped to this diff (commands.ts).
    handleScopedShortcut(e, 'diff')
  }

  const mode = $derived(diffMode.value)
  let host: HTMLDivElement | undefined = $state()
  /** True while the line diff is being computed (before the editor is built). */
  let computing = $state(false)
  /** Result summary of the shown diff (null while computing): line counts and whether it is simplified. */
  let summary = $state<{ added: number; deleted: number; coarse: boolean } | null>(null)
  const uid = $props.id()
  const statsId = `${uid}-stats`
  const noticeId = `${uid}-notice`
  const describedBy = $derived(summary?.coarse ? `${statsId} ${noticeId}` : statsId)

  // The View menu switches the layout via a window event.
  function onModeEvent(e: Event) {
    const m = (e as CustomEvent).detail
    if (m === 'split' || m === 'unified') setDiffMode(m)
  }
  $effect(() => {
    window.addEventListener('sh:diff-mode', onModeEvent)
    return () => window.removeEventListener('sh:diff-mode', onModeEvent)
  })

  // Image files (Task 9): before/after pictures instead of text editors. Line selection is never
  // offered for them (no editors are built, so no hunks / lineTargets exist).
  const hasImage = $derived(!!(diff?.oldImage || diff?.newImage))
  /** An SVG is also text: it can be viewed as the image or as the text diff. */
  const canText = $derived(hasImage && !!diff && !diff.binary && !diff.tooLarge)
  let imageView = $state<'image' | 'text'>('image')
  const imageMode = $derived(hasImage && (!canText || imageView === 'image'))

  const empty = $derived.by(() => {
    if (!diff) return { icon: MousePointerClick, key: 'diff.selectFile' }
    if (imageMode) return null
    if (diff.binary) return { icon: FileX2, key: 'diff.binary' }
    if (diff.tooLarge) return { icon: FileWarning, key: 'diff.tooLarge' }
    if ((diff.old ?? '') === (diff.new ?? '')) return { icon: FileCheck2, key: 'diff.noChanges' }
    return null
  })

  // (Re)create the editors whenever the diff or the mode changes.
  $effect(() => {
    const d = diff
    const m = mode
    void imageMode
    void i18n.lang // rebuild so the collapsed-lines label follows the language
    const offered = actionsKey ? (actionsKey.split(',') as LineAction[]) : []
    const el = host
    // A different diff (or none) drops the line selection; a rebuild of the same diff keeps it.
    if (d !== selDiff) {
      selDiff = d
      selHunks = null
      untrack(clearSelection)
    }
    if (!el || !d || empty || imageMode) return
    let destroyed = false
    let view: { destroy(): void } | null = null
    const collapse = { margin: 3, minSize: 8 }
    // CodeMirror normalizes line breaks to "\n"; diff exactly the strings the editor will see.
    const oldDoc = normalizeEol(d.old ?? '')
    const newDoc = normalizeEol(d.new ?? '')
    // The line diff runs in a worker (time-budgeted, coarse fallback); the editor is built
    // once it is done, with an override that returns the precomputed changes.
    let override: ((a: string, b: string) => readonly Change[]) | null = null
    /** Hunks for line selection; null when the diff is not selectable. */
    let hs: Hunk[] | null = null
    const selHost = (hunks: Hunk[]): SelectHost => ({
      hunks,
      isSelected: (id) => selection.has(id),
      press: pressLine,
      dragTo: dragLine,
      release: () => (dragBase = null),
      buttons: (v) =>
        v === 'old'
          ? []
          : offered.map((a) => ({
              action: a,
              label: tr(actionLabel[a].hunk),
              title: tr(actionLabel[a].hunk),
              danger: a === 'discard',
            })),
      isBusy: () => untrack(() => !!lines?.busy),
      isDisabled: (a) => untrack(() => !!lines?.disabled.includes(a)),
      onHunk: (h, a) => void applyLines(a, hunkIds(hunks, h)),
      hunkLabel: (range) => tr('diff.hunkActions', { range }),
      hint: tr('diff.selectHint'),
    })
    const build = (lang: LanguageSupport | null) => {
      if (destroyed || !override) return
      computing = false
      el.replaceChildren()
      const ext = baseExtensions(lang)
      const name = baseName(d.path)
      const desc = summary?.coarse ? `${statsId} ${noticeId}` : statsId
      const side = (key: string) => ariaExtension(tr('diff.sideRegion', { side: tr(key), name }), desc)
      // Keyboard path (announced on the editor content): ] / [ select a hunk, then S / U / Delete.
      const keys = ['[', ']', ...offered.map((a) => actionLabel[a].key), 'Escape'].join(' ')
      const selExt = (v: SelView) =>
        hs ? [lineSelection(selHost(hs), v), v === 'old' ? [] : EditorView.contentAttributes.of({ 'aria-keyshortcuts': keys })] : []
      if (m === 'split') {
        const mv = new MergeView({
          a: { doc: oldDoc, extensions: [ext, side('diff.before'), selExt('old')] },
          b: { doc: newDoc, extensions: [ext, side('diff.after'), selExt('new')] },
          parent: el,
          collapseUnchanged: collapse,
          highlightChanges: true,
          gutter: true,
          diffConfig: { override },
        })
        view = mv
        editors = [mv.a, mv.b]
      } else {
        const uv = new EditorView({
          parent: el,
          state: EditorState.create({
            doc: newDoc,
            extensions: [
              ext,
              ariaExtension(tr('diff.unifiedRegion', { name }), desc),
              selExt('unified'),
              unifiedMergeView({
                original: oldDoc,
                mergeControls: false,
                collapseUnchanged: collapse,
                highlightChanges: true,
                gutter: true,
                diffConfig: { override },
              }),
            ],
          }),
        })
        view = uv
        editors = [uv]
      }
    }
    // Render without syntax if the language is not loaded 30 ms after the diff is ready;
    // upgrade when it arrives.
    let langSettled = false
    let lang: LanguageSupport | null = null
    let langTimedOut = false
    const job = diffAsync(oldDoc, newDoc)
    computing = true
    summary = null
    let hunksJob: { cancel(): void } | null = null
    job.promise.then(async (r) => {
      if (destroyed) return
      summary = { added: r.added, deleted: r.deleted, coarse: r.coarse }
      // Line selection needs the precise line diff the editor shows (not the coarse fallback)
      // and raw text whose lines split like CodeMirror's (no lone "\r").
      const rawOld = d.old ?? ''
      const rawNew = d.new ?? ''
      // Hunks are computed in the worker too (same algorithm and caps as the diff just shown, so
      // it normally succeeds); when it can't, selection is simply not offered and a notice says so.
      // Not for text that is not UTF-8 (lossy in the UI) nor for symlinks / submodules.
      selUnavailable = false
      if (offered.length && !r.coarse && !d.notUtf8 && !d.notRegular && lineSelectable(rawOld) && lineSelectable(rawNew)) {
        const hj = hunksAsync(rawOld, rawNew, HUNKS_BUDGET_MS)
        hunksJob = hj
        hs = await hj.promise
        if (destroyed) return
        selUnavailable = !hs
      }
      override = cachedOverride(oldDoc, newDoc, r)
      selHunks = hs
      selectable = !!hs
      if (!hs) untrack(clearSelection)
      if (langSettled) build(lang)
      else if (langTimedOut) build(null)
    })
    // Near-limit files render without syntax highlighting: CodeMirror's parser costs ~20 ms per
    // editor up front plus long idle-time slices, which would dominate the UI thread.
    const plain = oldDoc.length + newDoc.length > PLAIN_TEXT_CHARS
    ;(plain ? Promise.resolve(null) : loadLanguage(d.path)).then((l) => {
      langSettled = true
      lang = l
      if (destroyed || !override) return
      if (view && !l) return
      view?.destroy()
      build(l)
    })
    setTimeout(() => {
      langTimedOut = true
      if (!langSettled && !view) build(null)
    }, 30)
    return () => {
      destroyed = true
      job.cancel()
      hunksJob?.cancel()
      selUnavailable = false
      computing = false
      summary = null
      selectable = false
      editors = []
      view?.destroy()
      view = null
    }
  })
</script>

<!-- Keys S / U / Delete / Escape act on the line selection while focus is inside the diff. -->
<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="diff-view flex h-full min-h-0 flex-col bg-surface-1" onkeydown={onKey}>
  {#if diff}
    <div class="panel-head pl-3 pr-1.5" role="group" aria-label={diff.path} aria-describedby={summary && !empty && !imageMode ? describedBy : undefined}>
      <span class="min-w-0 flex-1 truncate font-mono text-[12px] text-fg" title={diff.path}>{diff.path}</span>
      {#if summary && !empty && !imageMode}
        <span id={statsId} class="diff-stats" title={diffStatsText(summary.added, summary.deleted)}>
          <span class="add" aria-hidden="true">+{summary.added}</span>
          <span class="del" aria-hidden="true">−{summary.deleted}</span>
          <span class="sr-only">{diffStatsText(summary.added, summary.deleted)}</span>
        </span>
      {/if}
      {#if loading || computing}<LoaderCircle size={14} class="animate-spin text-muted" />{/if}
      {#if canText}
        <div class="seg-track" role="group" aria-label={tr('diff.imageView')}>
          <button type="button" class="seg {imageView === 'image' ? 'on' : ''}" aria-pressed={imageView === 'image'} onclick={() => (imageView = 'image')}>{tr('diff.imageImage')}</button>
          <button type="button" class="seg {imageView === 'text' ? 'on' : ''}" aria-pressed={imageView === 'text'} onclick={() => (imageView = 'text')}>{tr('diff.imageText')}</button>
        </div>
      {/if}
      {#if !imageMode}
      <div class="seg-track" role="group" aria-label={tr('diff.mode')}>
        <button
          type="button"
          class="seg {mode === 'split' ? 'on' : ''}"
          aria-pressed={mode === 'split'}
          onclick={() => setDiffMode('split')}
          title={tr('diff.split')}><Columns2 size={13} />{tr('diff.split')}</button
        >
        <button
          type="button"
          class="seg {mode === 'unified' ? 'on' : ''}"
          aria-pressed={mode === 'unified'}
          onclick={() => setDiffMode('unified')}
          title={tr('diff.unified')}><Rows2 size={13} />{tr('diff.unified')}</button
        >
      </div>
      {/if}
    </div>
  {/if}
  {#if diff && lines && selectable && selCount > 0 && !empty && !imageMode}
    <div class="diff-linebar" role="toolbar" aria-label={tn('diff.selectedLines', selCount)}>
      <span class="count" role="status">{tn('diff.selectedLines', selCount)}</span>
      {#each lines.actions as a (a)}
        <button
          type="button"
          class="linebtn {a === 'discard' ? 'danger' : ''}"
          disabled={lines.busy || lines.disabled.includes(a)}
          title={`${tr(actionLabel[a].lines)} — ${tr('diff.keyHint', { key: actionLabel[a].key })}`}
          aria-keyshortcuts={actionLabel[a].key}
          onclick={() => applyLines(a)}
          >{#if a === 'stage'}<Plus size={13} />{:else if a === 'unstage'}<Minus size={13} />{:else}<Trash2 size={13} />{/if}{tr(
            actionLabel[a].lines,
          )}</button
        >
      {/each}
      <button
        type="button"
        class="linebtn ghost"
        title={`${tr('diff.clearSelection')} — ${tr('diff.keyHint', { key: 'Esc' })}`}
        aria-keyshortcuts="Escape"
        onclick={clearSelection}><X size={13} />{tr('diff.clearSelection')}</button
      >
    </div>
  {/if}
  {#if diff && selUnavailable && !empty && !imageMode}
    <div class="diff-notice" role="note" data-select-unavailable>{tr('diff.selectUnavailable')}</div>
  {/if}
  {#if diff && summary?.coarse && !empty && !imageMode}
    <div id={noticeId} class="diff-notice" role="note">{tr('diff.coarse')}</div>
  {/if}
  {#if diff && !empty && !imageMode && mode === 'split'}
    <div class="diff-sides" aria-hidden="true">
      <span class="diff-side old">{tr('diff.before')}</span>
      <span class="diff-side new">{tr('diff.after')}</span>
    </div>
  {/if}
  {#if empty}
    <div class="flex flex-1 flex-col items-center justify-center gap-2 text-muted">
      {#if loading && !diff}
        <LoaderCircle size={20} class="animate-spin" />
      {:else}
        <empty.icon size={28} strokeWidth={1.5} class="opacity-60" />
        <span class="text-[12px]">{tr(empty.key)}</span>
      {/if}
    </div>
  {:else if imageMode && diff}
    <ImageDiff path={diff.path} oldImage={diff.oldImage} newImage={diff.newImage} />
  {:else}
    <!-- Hunk buttons live in CodeMirror widgets: busy / unavailable actions are dimmed by class. -->
    <div
      bind:this={host}
      class="diff-host min-h-0 flex-1 overflow-hidden"
      class:dim={loading}
      class:lines-busy={!!lines?.busy}
      data-disabled-actions={lines?.disabled.join(' ') ?? ''}
    ></div>
  {/if}
</div>

<style>
  /* Segmented control: 30px surface-3 track, 26px segments; the active one is a raised surface-1 chip. */
  .seg-track {
    display: flex;
    align-items: center;
    height: 30px;
    padding: 2px;
    border-radius: 7px;
    background: var(--surface-3);
  }
  .seg {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    height: 26px;
    padding: 0 10px;
    border-radius: 5px;
    font-size: var(--fs-meta);
    color: var(--text-muted);
  }
  .seg:hover {
    color: var(--text);
  }
  .seg.on {
    background: var(--surface-1);
    color: var(--text);
    box-shadow: 0 0 0 1px var(--border), 0 1px 2px rgb(16 24 40 / 0.08);
  }
  .diff-host :global(.cm-mergeView),
  .diff-host :global(> .cm-editor) {
    height: 100%;
    animation: sh-fade-in var(--dur-fast) var(--ease-out);
  }
  .diff-host :global(.cm-mergeViewEditor + .cm-mergeViewEditor) {
    border-left: 1px solid var(--border);
  }
  .diff-host {
    transition: opacity var(--dur-fast) var(--ease-out);
  }
  /* Side labels above the split view ("Before" | "After"), stats and the simplified-diff notice.
   * Markup/logic live with the diff a11y code; :global so the styles hold while it lands. */
  .diff-view :global(.diff-sides) {
    display: grid;
    grid-template-columns: 1fr 1fr;
    flex-shrink: 0;
    height: 26px;
    border-bottom: 1px solid var(--border);
    background: var(--diff-gutter);
    font-size: var(--fs-meta);
    color: var(--text-muted);
  }
  .diff-view :global(.diff-side) {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    padding: 0 12px;
    font-weight: 600;
  }
  .diff-view :global(.diff-side + .diff-side) {
    border-left: 1px solid var(--border);
  }
  .diff-view :global(.diff-side::before) {
    content: '';
    width: 3px;
    height: 12px;
    border-radius: 2px;
    flex-shrink: 0;
  }
  .diff-view :global(.diff-side.old::before) {
    background: var(--deleted);
  }
  .diff-view :global(.diff-side.new::before) {
    background: var(--added);
  }
  .diff-view :global(.diff-stats) {
    display: inline-flex;
    flex-shrink: 0;
    gap: 6px;
    margin-right: 4px;
    font-family: var(--font-mono);
    font-size: var(--fs-meta);
    font-weight: 600;
    color: var(--text-muted);
    white-space: nowrap;
  }
  .diff-view :global(.diff-stats .add) {
    color: var(--added);
  }
  .diff-view :global(.diff-stats .del) {
    color: var(--deleted);
  }
  .diff-view :global(.diff-notice) {
    display: flex;
    flex-shrink: 0;
    align-items: center;
    gap: 6px;
    padding: 5px 12px;
    border-bottom: 1px solid var(--border);
    background: var(--modified-bg);
    color: var(--text);
    font-size: var(--fs-meta);
  }
  .dim {
    opacity: 0.6;
  }
  .diff-host.lines-busy :global(.cm-hunkBtn),
  .diff-host[data-disabled-actions~='discard'] :global(.cm-hunkBtn[data-action='discard']),
  .diff-host[data-disabled-actions~='stage'] :global(.cm-hunkBtn[data-action='stage']),
  .diff-host[data-disabled-actions~='unstage'] :global(.cm-hunkBtn[data-action='unstage']) {
    pointer-events: none;
    color: var(--text-muted);
    border-style: dashed;
  }
  .diff-linebar {
    display: flex;
    flex-shrink: 0;
    align-items: center;
    gap: 6px;
    height: 34px;
    padding: 0 8px 0 12px;
    border-bottom: 1px solid var(--border);
    background: var(--accent-soft);
    font-size: var(--fs-meta);
    color: var(--text);
    animation: sh-fade-in var(--dur-fast) var(--ease-out);
  }
  .diff-linebar .count {
    flex: 1;
    min-width: 0;
    font-weight: 600;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .linebtn {
    display: inline-flex;
    flex-shrink: 0;
    align-items: center;
    gap: 5px;
    height: 24px;
    padding: 0 9px;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--surface-1);
    color: var(--text);
    font-size: var(--fs-meta);
    font-weight: 500;
  }
  .linebtn:hover {
    background: var(--surface-2);
  }
  .linebtn.danger {
    color: var(--deleted);
  }
  .linebtn.ghost {
    border-color: transparent;
    background: transparent;
    color: var(--text-muted);
  }
  .linebtn.ghost:hover {
    color: var(--text);
    background: var(--hover);
  }
  .linebtn:focus-visible {
    outline: 2px solid var(--focus-ring);
    outline-offset: 1px;
  }
  .linebtn:disabled {
    opacity: 0.5;
    pointer-events: none;
  }
</style>
