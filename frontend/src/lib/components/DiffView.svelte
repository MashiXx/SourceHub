<script lang="ts" module>
  import { EditorState, type Extension } from '@codemirror/state'
  import { EditorView, lineNumbers, highlightSpecialChars, drawSelection } from '@codemirror/view'
  import { HighlightStyle, LanguageDescription, syntaxHighlighting, type LanguageSupport } from '@codemirror/language'
  import { languages } from '@codemirror/language-data'
  import { tags as t } from '@lezer/highlight'

  import { t as tr } from '../i18n/index.svelte'
  export type { DiffMode } from '../diff-mode.svelte'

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
  })

  /** Above this many characters (old + new) the diff is shown without syntax highlighting. */
  const PLAIN_TEXT_CHARS = 1_000_000

  const langCache = new Map<string, Promise<LanguageSupport | null>>()
  function loadLanguage(path: string): Promise<LanguageSupport | null> {
    const desc = LanguageDescription.matchFilename(languages, path.split('/').pop() ?? path)
    if (!desc) return Promise.resolve(null)
    let p = langCache.get(desc.name)
    if (!p) {
      p = desc.load().catch(() => null)
      langCache.set(desc.name, p)
    }
    return p
  }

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
  import { MergeView, unifiedMergeView } from '@codemirror/merge'
  import { Columns2, Rows2, FileX2, FileWarning, FileCheck2, MousePointerClick, LoaderCircle } from '@lucide/svelte'
  import type { FileDiff } from '../api'
  import type { Change } from '@codemirror/merge'
  import { cachedOverride, diffAsync, normalizeEol } from './line-diff-async'
  import { diffMode, setDiffMode } from '../diff-mode.svelte'
  import { i18n } from '../i18n/index.svelte'
  import { diffStatsText } from '../a11y/labels'
  import { baseName } from '../format'

  let { diff, loading = false }: { diff: FileDiff | null; loading?: boolean } = $props()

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

  const empty = $derived.by(() => {
    if (!diff) return { icon: MousePointerClick, key: 'diff.selectFile' }
    if (diff.binary) return { icon: FileX2, key: 'diff.binary' }
    if (diff.tooLarge) return { icon: FileWarning, key: 'diff.tooLarge' }
    if ((diff.old ?? '') === (diff.new ?? '')) return { icon: FileCheck2, key: 'diff.noChanges' }
    return null
  })

  // (Re)create the editors whenever the diff or the mode changes.
  $effect(() => {
    const d = diff
    const m = mode
    void i18n.lang // rebuild so the collapsed-lines label follows the language
    const el = host
    if (!el || !d || empty) return
    let destroyed = false
    let view: { destroy(): void } | null = null
    const collapse = { margin: 3, minSize: 8 }
    // CodeMirror normalizes line breaks to "\n"; diff exactly the strings the editor will see.
    const oldDoc = normalizeEol(d.old ?? '')
    const newDoc = normalizeEol(d.new ?? '')
    // The line diff runs in a worker (time-budgeted, coarse fallback); the editor is built
    // once it is done, with an override that returns the precomputed changes.
    let override: ((a: string, b: string) => readonly Change[]) | null = null
    const build = (lang: LanguageSupport | null) => {
      if (destroyed || !override) return
      computing = false
      el.replaceChildren()
      const ext = baseExtensions(lang)
      const name = baseName(d.path)
      const desc = summary?.coarse ? `${statsId} ${noticeId}` : statsId
      const side = (key: string) => ariaExtension(tr('diff.sideRegion', { side: tr(key), name }), desc)
      if (m === 'split') {
        view = new MergeView({
          a: { doc: oldDoc, extensions: [ext, side('diff.before')] },
          b: { doc: newDoc, extensions: [ext, side('diff.after')] },
          parent: el,
          collapseUnchanged: collapse,
          highlightChanges: true,
          gutter: true,
          diffConfig: { override },
        })
      } else {
        view = new EditorView({
          parent: el,
          state: EditorState.create({
            doc: newDoc,
            extensions: [
              ext,
              ariaExtension(tr('diff.unifiedRegion', { name }), desc),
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
    job.promise.then((r) => {
      if (destroyed) return
      summary = { added: r.added, deleted: r.deleted, coarse: r.coarse }
      override = cachedOverride(oldDoc, newDoc, r)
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
      computing = false
      summary = null
      view?.destroy()
      view = null
    }
  })
</script>

<div class="diff-view flex h-full min-h-0 flex-col bg-surface-1">
  {#if diff}
    <div class="panel-head pl-3 pr-1.5" role="group" aria-label={diff.path} aria-describedby={summary && !empty ? describedBy : undefined}>
      <span class="min-w-0 flex-1 truncate font-mono text-[12px] text-fg" title={diff.path}>{diff.path}</span>
      {#if summary && !empty}
        <span id={statsId} class="diff-stats" title={diffStatsText(summary.added, summary.deleted)}>
          <span class="add" aria-hidden="true">+{summary.added}</span>
          <span class="del" aria-hidden="true">−{summary.deleted}</span>
          <span class="sr-only">{diffStatsText(summary.added, summary.deleted)}</span>
        </span>
      {/if}
      {#if loading || computing}<LoaderCircle size={14} class="animate-spin text-muted" />{/if}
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
    </div>
  {/if}
  {#if diff && summary?.coarse && !empty}
    <div id={noticeId} class="diff-notice" role="note">{tr('diff.coarse')}</div>
  {/if}
  {#if diff && !empty && mode === 'split'}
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
  {:else}
    <div bind:this={host} class="diff-host min-h-0 flex-1 overflow-hidden" class:dim={loading}></div>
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
</style>
