<script lang="ts">
  // Three-way merge editor of one conflicted file: ours | result (editable) | theirs. Conflicts
  // are resolved per chunk (take ours / theirs / both) or by editing the result; Save writes the
  // result (only if the file on disk is still what was loaded) and marks the file resolved.
  // Binary / not-UTF-8 files and files one side deleted are resolved by taking a whole side.
  import { onDestroy, tick, untrack } from 'svelte'
  import type { EditorView } from '@codemirror/view'
  import type { LanguageSupport } from '@codemirror/language'
  import { ArrowLeft, ChevronDown, ChevronUp, FileWarning, RotateCw, TriangleAlert } from '@lucide/svelte'
  import { api, errText, type ConflictSide, type ConflictSides, type RepoInfo } from '../api'
  import { loadLanguage } from '../components/DiffView.svelte'
  import { confirm } from '../dialogs.svelte'
  import { errorCode, errorParams, t, tn, translateError } from '../i18n/index.svelte'
  import { isCurrent, runMutation, tabGeneration, ui } from '../state.svelte'
  import { toast } from '../toast.svelte'
  import { baseName } from '../format'
  import { repoKind } from '../vcs-ui'
  import { afterResolved, closeMergeEditor, conflictedFiles, mergeEditor, openConflict } from '../merge-editor.svelte'
  import { mergeTargets } from '../merge-targets.svelte'
  import { chunkText, eolOf, merge3, parseMarkers, renderRanges, sideMarks, type Choice, type Chunk } from './merge3'
  import { createResult, createSide, focusRegion, regionsOf, replaceRegion, resultState, resultText, scrollTo, unresolved, unresolvedCount } from './merge-cm'

  let { repo }: { repo: RepoInfo } = $props()

  const path = $derived(mergeEditor.path[repo.id] ?? '')
  const files = $derived(conflictedFiles(repo.id))
  const busy = $derived(!!ui.mutation[repo.id] || !!ui.ops[repo.id])

  let sides = $state<ConflictSides | null>(null)
  let loadError = $state('')
  let loading = $state(false)
  let reloadSeq = $state(0)

  let oursEl = $state<HTMLDivElement>()
  let resultEl = $state<HTMLDivElement>()
  let theirsEl = $state<HTMLDivElement>()
  let oursView: EditorView | null = null
  let theirsView: EditorView | null = null
  let resultView: EditorView | null = null
  /** The result pane exists (resultView itself is not reactive). */
  let hasResult = $state(false)

  let chunks: Chunk[] = []
  let eol = '\n'
  /** Where each chunk starts in ours / theirs (string offsets), to scroll the side panes. */
  let oursAt: number[] = []
  let theirsAt: number[] = []
  /** The result as first rendered (dirty = it differs now). */
  let initialText = ''
  let regionCount = $state(0)
  let left = $state(0)
  let cur = $state(-1)
  /** The file on disk has no conflict markers left and differs from the rendered merge. */
  let diskDiffers = $state(false)
  /** The result started from the file on disk (it had no readable conflict markers) — see build(). */
  let fromDisk = $state(false)
  /** Reload asked to rebuild the merge from the sides instead of starting from the disk file. */
  let forceGenerated = false

  const textMode = $derived(!!sides && !sides.binary && sides.hasOurs && sides.hasTheirs)

  /** Localized roles of the two sides (rebase swaps them: ours is the upstream). */
  const roles = $derived.by(() => {
    const op = sides?.operation ?? ''
    if (repoKind(repo) === 'svn') return { ours: t('merge.role.mine'), theirs: t(op === 'merge' ? 'merge.role.mergeSource' : 'merge.role.repository') }
    switch (op) {
      case 'rebase':
        return { ours: t('merge.role.upstream'), theirs: t('merge.role.yourCommit') }
      case 'cherry-pick':
        return { ours: t('merge.role.current'), theirs: t('merge.role.picked') }
      case 'revert':
        return { ours: t('merge.role.current'), theirs: t('merge.role.reverted') }
      default:
        return { ours: t('merge.role.current'), theirs: t('merge.role.incoming') }
    }
  })
  const oursTitle = $derived(sides?.oursLabel ? `${roles.ours} — ${sides.oursLabel}` : roles.ours)
  const theirsTitle = $derived(sides?.theirsLabel ? `${roles.theirs} — ${sides.theirsLabel}` : roles.theirs)

  function destroyEditors() {
    oursView?.destroy()
    theirsView?.destroy()
    resultView?.destroy()
    oursView = theirsView = resultView = null
    hasResult = false
    regionCount = 0
    left = 0
    cur = -1
  }

  // Load the sides whenever the file (or Reload) changes. Status refreshes do not reload: the
  // user's edits stay until they save, reload or switch files.
  let seq = 0
  $effect(() => {
    const p = path
    void reloadSeq
    const my = ++seq
    // One-shot: consumed by this load whatever its outcome (error, binary, file switch), so a later
    // reload never inherits "rebuild from the sides".
    const force = forceGenerated
    forceGenerated = false
    untrack(() => {
      destroyEditors()
      sides = null
      loadError = ''
      mergeEditor.dirty[repo.id] = false
    })
    if (!p) return
    loading = true
    api
      .conflictSides(repo.id, p)
      .then(async (s) => {
        if (my !== seq) return
        sides = s
        if (s.binary || !s.hasOurs || !s.hasTheirs) return
        const big = s.base.length + s.ours.length + s.theirs.length > 1_000_000
        const lang = big ? null : await loadLanguage(p)
        if (my !== seq) return
        await tick()
        build(s, lang, force)
      })
      .catch((e) => {
        if (my === seq) loadError = errText(e)
      })
      .finally(() => {
        if (my === seq) loading = false
      })
  })

  function build(s: ConflictSides, lang: LanguageSupport | null, force = false) {
    if (!oursEl || !resultEl || !theirsEl) return
    eol = eolOf(s.working || s.ours || s.theirs)
    // Side panes mark what each side changed against the base (three-way diff of the stages).
    const sideChunks = merge3(s.hasBase ? s.base : '', s.ours, s.theirs)
    // The result starts from the working file whenever it still holds conflict markers, so
    // conflicts already resolved and lines edited elsewhere are kept; each marker block is a
    // conflict. Otherwise (no markers / unbalanced) it is the three-way merge of the stages.
    const parsed = s.hasWorking ? parseMarkers(s.working) : null
    chunks = parsed ?? sideChunks
    // Where each chunk's text sits in the ours / theirs pane (searched forward; parsed chunks
    // need not line up with the stage files).
    oursAt = []
    theirsAt = []
    let o = 0
    let th = 0
    for (const c of chunks) {
      const fo = c.ours ? s.ours.indexOf(c.ours, o) : -1
      const ft = c.theirs ? s.theirs.indexOf(c.theirs, th) : -1
      oursAt.push(fo >= 0 ? fo : o)
      theirsAt.push(ft >= 0 ? ft : th)
      if (fo >= 0) o = fo + c.ours.length
      if (ft >= 0) th = ft + c.theirs.length
    }
    const marker = { ours: s.oursLabel || roles.ours, theirs: s.theirsLabel || roles.theirs, eol }
    let { text, ranges } = renderRanges(chunks, {}, marker)
    // No readable markers on disk (resolved by hand, or unbalanced markers) and the file differs
    // from the generated merge: start from the file on disk so Save cannot replace manual work;
    // the generated merge stays one click away.
    diskDiffers = false
    fromDisk = false
    if (!parsed && s.hasWorking && s.working !== text && !force) {
      text = s.working
      ranges = []
      chunks = []
      fromDisk = true
    } else if (s.hasWorking && s.working !== text) {
      diskDiffers = true
    }
    initialText = text
    oursView = createSide(oursEl, s.ours, sideMarks(sideChunks, 'ours'), oursTitle, lang, eol)
    theirsView = createSide(theirsEl, s.theirs, sideMarks(sideChunks, 'theirs'), theirsTitle, lang, eol)
    const regions = ranges.map((r) => ({ ...r, initial: text.slice(r.from, r.to) }))
    resultView = createResult(resultEl, resultState(text, regions, t('merge.resultAria'), lang, eol, changed))
    hasResult = true
    regionCount = regions.length
    left = regions.length
    if (regions.length) go(0)
  }

  function changed() {
    if (!resultView) return
    left = unresolvedCount(resultView)
    mergeEditor.dirty[repo.id] = resultText(resultView) !== initialText
  }

  /** Make conflict i current and show it in all three panes. */
  function go(i: number) {
    if (!resultView || !regionCount) return
    cur = ((i % regionCount) + regionCount) % regionCount
    focusRegion(resultView, cur)
    const chunk = regionsOf(resultView)[cur]?.chunk ?? -1
    if (chunk >= 0) {
      if (oursView) scrollTo(oursView, oursAt[chunk], eol)
      if (theirsView) scrollTo(theirsView, theirsAt[chunk], eol)
    }
  }

  /** Next/previous conflict, preferring ones still unresolved. */
  function step(dir: 1 | -1) {
    if (!resultView || !regionCount) return
    const rs = regionsOf(resultView)
    for (let k = 1; k <= regionCount; k++) {
      const i = (((cur < 0 ? (dir > 0 ? -1 : 0) : cur) + dir * k) % regionCount + regionCount) % regionCount
      if (unresolved(resultView.state, rs[i])) return go(i)
    }
    go((cur < 0 ? 0 : cur) + dir)
  }

  function take(choice: Choice) {
    if (!resultView || !regionCount) return
    const i = cur < 0 ? 0 : cur
    const r = regionsOf(resultView)[i]
    if (!r) return
    replaceRegion(resultView, i, chunkText(chunks[r.chunk], choice, { eol }))
    go(i)
  }

  /** Replace the result with the file as it is on disk (conflict tracking ends). */
  async function useDisk() {
    if (!sides || !resultEl) return
    if (mergeEditor.dirty[repo.id]) {
      const ok = await confirm({ title: t('merge.dropTitle'), message: t('merge.dropMessage', { path }), okLabel: t('merge.dropOk'), danger: true })
      if (!ok) return
    }
    const lang = await loadLanguage(path)
    resultView?.destroy()
    initialText = sides.working
    resultView = createResult(resultEl, resultState(sides.working, [], t('merge.resultAria'), lang, eol, changed))
    hasResult = true
    regionCount = 0
    left = 0
    cur = -1
    diskDiffers = false
    fromDisk = false
    mergeEditor.dirty[repo.id] = false
  }

  /** Replace the result with the merge generated from the two sides (the file on disk is dropped). */
  async function useGenerated() {
    if (mergeEditor.dirty[repo.id]) {
      const ok = await confirm({ title: t('merge.dropTitle'), message: t('merge.dropMessage', { path }), okLabel: t('merge.dropOk'), danger: true })
      if (!ok) return
    }
    forceGenerated = true
    reloadSeq++
  }

  async function reload() {
    if (mergeEditor.dirty[repo.id]) {
      const ok = await confirm({ title: t('merge.dropTitle'), message: t('merge.dropMessage', { path }), okLabel: t('merge.dropOk'), danger: true })
      if (!ok) return
    }
    reloadSeq++
  }

  /** Run a resolve call; success moves on to the next conflicted file. */
  async function resolveWith(fn: () => Promise<unknown>) {
    const id = repo.id
    const gen = tabGeneration(id)
    const p = path
    let ok = false
    await runMutation(id, 'resolving', async () => {
      try {
        await fn()
        ok = true
      } catch (e) {
        if (!isCurrent(id, gen)) return
        const msg = errText(e)
        toast('error', t('merge.err.resolve', { path: p }), translateError(msg))
        if (errorCode(msg) === 'not_conflicted') afterResolved(repo, p)
      }
    })
    if (!ok || !isCurrent(id, gen)) return
    toast('success', t('merge.resolved', { path: p }))
    afterResolved(repo, p)
  }

  async function save() {
    if (!resultView || !sides || busy) return
    const content = resultText(resultView)
    const markers = /^(<<<<<<<|>>>>>>>)( |\r?$)/m.test(content)
    if (left > 0 || markers) {
      const ok = await confirm({
        title: t('merge.unresolvedTitle'),
        message: left > 0 ? tn('merge.unresolvedMessage', left) : t('merge.markersMessage'),
        okLabel: t('merge.saveAnyway'),
        danger: true,
      })
      if (!ok) return
    }
    const s = sides
    await resolveWith(() => api.resolveConflict(repo.id, s.path, s.working, content))
  }

  async function useSide(side: ConflictSide) {
    if (!sides || busy) return
    const s = sides
    const deletes = side === 'ours' ? !s.hasOurs : !s.hasTheirs
    const ok = await confirm({
      title: t(deletes ? 'merge.deleteTitle' : 'merge.useSideTitle'),
      message: t(deletes ? 'merge.deleteMessage' : 'merge.useSideMessage', { path: s.path, side: side === 'ours' ? oursTitle : theirsTitle }),
      warning: mergeEditor.dirty[repo.id] ? t('merge.useSideDropsEdits') : undefined,
      okLabel: t(deletes ? 'merge.deleteOk' : 'merge.useSideOk'),
      danger: deletes,
    })
    if (!ok) return
    await resolveWith(() => api.resolveConflictSide(repo.id, s.path, side, s.workingHash))
  }

  /** SVN tree conflict: keep mine (svn resolve --accept working) or try theirs-full. */
  async function treeSide(side: ConflictSide) {
    if (busy) return
    const p = path
    const ok = await confirm({
      title: t('merge.tree.confirmTitle'),
      message: t(side === 'ours' ? 'merge.tree.keepMineMessage' : 'merge.tree.theirsMessage', { path: p }),
      okLabel: t(side === 'ours' ? 'merge.tree.keepMine' : 'merge.tree.acceptTheirs'),
    })
    if (!ok) return
    await resolveWith(() => api.resolveConflictSide(repo.id, p, side, ''))
  }

  async function openTerminal() {
    try {
      await api.openInTerminal(repo.id)
    } catch (e) {
      toast('error', t('menu.err.terminal'), errText(e))
    }
  }

  // F7 / Shift+F7 (commands.ts) and the conflict count for the command registry.
  $effect(() => {
    const id = repo.id
    mergeTargets[id] = { step, count: regionCount }
    return () => {
      delete mergeTargets[id]
    }
  })

  onDestroy(destroyEditors)

  // 28px controls; `grp` joins related buttons into one bordered cluster (whole-file vs per-conflict).
  const base =
    'inline-flex h-7 shrink-0 items-center rounded-[6px] border border-line bg-surface-1 text-[12px] font-medium text-fg hover:bg-hover disabled:cursor-not-allowed disabled:opacity-50 focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-[var(--focus-ring)]'
  const btn = `${base} gap-1.5 px-2.5`
  const iconBtn = `${base} w-7 justify-center`
  const loadCode = $derived(loadError ? errorCode(loadError) : '')
  /** SVN: the text conflict comes with a tree/property conflict: only the terminal can split them. */
  const loadMixed = $derived(loadError ? !!errorParams(loadError).mixed : false)
</script>

<section class="merge flex h-full min-h-0 flex-col bg-surface-1" aria-label={t('merge.aria', { path })} data-merge-editor>
  <!-- Header: file + conflicted-file picker on the left; whole-file choices and save on the right. -->
  <div class="flex min-h-12 shrink-0 flex-wrap items-center gap-x-3 gap-y-2 border-b border-line px-3 py-2">
    <div class="flex min-w-[200px] flex-1 items-center gap-2.5">
      <button type="button" class={iconBtn} onclick={() => closeMergeEditor(repo.id)} aria-label={t('merge.back')} title={t('merge.back')}>
        <ArrowLeft size={14} aria-hidden="true" />
      </button>
      <div class="min-w-0 flex-1">
        <div class="truncate text-[13px] font-semibold text-fg" title={path}>{baseName(path) || t('merge.title')}</div>
        <div class="truncate text-[12px] text-muted">{path}</div>
      </div>
    </div>
    {#if files.length > 1}
      <label class="flex shrink-0 items-center gap-2 text-[12px] text-muted">
        <span class="sr-only">{t('merge.fileList')}</span>
        <select
          class="h-7 max-w-[220px] rounded-[6px] border border-line bg-surface-1 px-1.5 text-[12px] text-fg"
          aria-label={t('merge.fileList')}
          value={path}
          onchange={(e) => void openConflict(repo, (e.currentTarget as HTMLSelectElement).value).then((ok) => {
            if (!ok) (e.target as HTMLSelectElement).value = path
          })}
        >
          {#each files as f (f.path)}<option value={f.path}>{f.path}</option>{/each}
        </select>
        <span class="whitespace-nowrap tabular-nums">{tn('merge.filesLeft', files.length)}</span>
      </label>
    {/if}
    <div class="flex shrink-0 flex-wrap items-center gap-2">
      {#if sides}
        <div class="flex items-center gap-1.5" role="group" aria-label={t('merge.wholeFile')}>
          <button type="button" class={btn} disabled={busy} onclick={() => useSide('ours')} aria-label={t('merge.useOursFileAria', { side: oursTitle })}>{t('merge.useOursFile')}</button>
          <button type="button" class={btn} disabled={busy} onclick={() => useSide('theirs')} aria-label={t('merge.useTheirsFileAria', { side: theirsTitle })}>{t('merge.useTheirsFile')}</button>
        </div>
        <span class="h-5 w-px bg-[var(--border)]" aria-hidden="true"></span>
      {/if}
      <button type="button" class={iconBtn} disabled={loading} onclick={reload} aria-label={t('merge.reload')} title={t('merge.reload')}>
        <RotateCw size={13} aria-hidden="true" />
      </button>
      {#if textMode}
        <button type="button" class="{btn} primary" disabled={busy || !hasResult} onclick={save}>{t('merge.save')}</button>
      {/if}
    </div>
  </div>

  {#if textMode}
    <!-- Current conflict: position + navigation, then the per-conflict choices; notices wrap to the right. -->
    <div class="flex min-h-11 shrink-0 flex-wrap items-center gap-x-3 gap-y-1.5 border-b border-line bg-surface-2 px-3 py-1.5 text-[12px]" role="toolbar" aria-label={t('merge.toolbar')}>
      <div class="flex shrink-0 items-center gap-1.5">
        <button type="button" class={iconBtn} disabled={!regionCount} onclick={() => step(-1)} aria-label={t('merge.prev')} title={`${t('merge.prev')} (Shift+F7)`} aria-keyshortcuts="Shift+F7">
          <ChevronUp size={14} aria-hidden="true" />
        </button>
        <button type="button" class={iconBtn} disabled={!regionCount} onclick={() => step(1)} aria-label={t('merge.next')} title={`${t('merge.next')} (F7)`} aria-keyshortcuts="F7">
          <ChevronDown size={14} aria-hidden="true" />
        </button>
        <span class="ml-1 font-medium text-fg tabular-nums" role="status">
          {#if regionCount === 0}
            {t('merge.noConflictChunks')}
          {:else}
            {t('merge.conflictOf', { i: cur + 1, n: regionCount })} <span class="font-normal text-muted">· {tn('merge.left', left)}</span>
          {/if}
        </span>
      </div>
      <span class="h-5 w-px bg-[var(--border)]" aria-hidden="true"></span>
      <div class="flex flex-wrap items-center gap-1.5">
        <button type="button" class={btn} disabled={!regionCount} onclick={() => take('ours')} aria-label={`${t('merge.takeOurs')}: ${oursTitle}`}><span class="dot ours" aria-hidden="true"></span>{t('merge.takeOurs')}</button>
        <button type="button" class={btn} disabled={!regionCount} onclick={() => take('theirs')} aria-label={`${t('merge.takeTheirs')}: ${theirsTitle}`}><span class="dot theirs" aria-hidden="true"></span>{t('merge.takeTheirs')}</button>
        <button type="button" class={btn} disabled={!regionCount} onclick={() => take('ours-theirs')}>{t('merge.bothOursFirst')}</button>
        <button type="button" class={btn} disabled={!regionCount} onclick={() => take('theirs-ours')}>{t('merge.bothTheirsFirst')}</button>
      </div>
      {#if fromDisk}
        <span class="ml-auto flex items-center gap-1.5 text-muted" data-merge-from-disk>
          <TriangleAlert size={13} class="shrink-0 text-modified" aria-hidden="true" />{t('merge.fromDisk')}
          <button type="button" class={btn} onclick={useGenerated}>{t('merge.useGenerated')}</button>
        </span>
      {/if}
      {#if diskDiffers}
        <span class="ml-auto flex items-center gap-1.5 text-muted">
          <TriangleAlert size={13} class="shrink-0 text-modified" aria-hidden="true" />{t('merge.diskDiffers')}
          <button type="button" class={btn} onclick={useDisk}>{t('merge.useDisk')}</button>
        </span>
      {/if}
    </div>
  {/if}

  <div class="relative min-h-0 flex-1">
    {#if loadError}
      <div class="flex h-full items-center justify-center p-6">
        <div class="max-w-[520px] text-[13px]" role="alert">
          <div class="mb-2 flex items-center gap-2 font-semibold text-fg">
            <FileWarning size={16} class="text-conflict" aria-hidden="true" />
            {loadCode === 'tree_conflict' ? t('merge.tree.title') : loadCode === 'property_conflict' ? t('merge.prop.title') : t('merge.err.load')}
          </div>
          <p class="mb-3 text-muted">
            {loadMixed ? t('merge.mixedHint') : loadCode === 'tree_conflict' ? t('merge.tree.hint') : loadCode === 'property_conflict' ? t('merge.prop.hint') : translateError(loadError)}
          </p>
          <div class="flex flex-wrap gap-2">
            {#if loadCode === 'tree_conflict' && !loadMixed}
              <button type="button" class={btn} disabled={busy} onclick={() => treeSide('ours')}>{t('merge.tree.keepMine')}</button>
              <button type="button" class={btn} disabled={busy} onclick={() => treeSide('theirs')}>{t('merge.tree.acceptTheirs')}</button>
            {/if}
            {#if loadCode === 'tree_conflict' || loadCode === 'property_conflict'}
              <button type="button" class={btn} onclick={openTerminal}>{t('merge.openTerminal')}</button>
            {:else}
              <button type="button" class={btn} onclick={() => reloadSeq++}>{t('changes.retry')}</button>
            {/if}
          </div>
        </div>
      </div>
    {:else if sides && !textMode}
      <div class="flex h-full items-center justify-center p-6">
        <div class="max-w-[560px] text-[13px]" role="region" aria-label={t('merge.wholeFile')}>
          <div class="mb-2 flex items-center gap-2 font-semibold text-fg">
            <FileWarning size={16} class="text-conflict" aria-hidden="true" />
            {#if !sides.hasOurs}{t('merge.deletedBy', { side: oursTitle })}{:else if !sides.hasTheirs}{t('merge.deletedBy', { side: theirsTitle })}{:else}{t('merge.binaryTitle')}{/if}
          </div>
          <p class="mb-3 text-muted">{!sides.hasOurs || !sides.hasTheirs ? t('merge.deletedHint') : t('merge.binaryHint')}</p>
          <div class="flex flex-wrap gap-2">
            <button type="button" class={btn} disabled={busy} onclick={() => useSide('ours')}>
              {sides.hasOurs ? t('merge.keepSide', { side: oursTitle }) : t('merge.deleteFile')}
            </button>
            <button type="button" class={btn} disabled={busy} onclick={() => useSide('theirs')}>
              {sides.hasTheirs ? t('merge.keepSide', { side: theirsTitle }) : t('merge.deleteFile')}
            </button>
          </div>
        </div>
      </div>
    {:else}
      <div class="panes grid h-full min-h-0" class:invisible={!sides}>
        <div class="pane">
          <div class="pane-head" title={oursTitle}><span class="dot ours" aria-hidden="true"></span>{oursTitle}</div>
          <div class="pane-body" bind:this={oursEl}></div>
        </div>
        <div class="pane result">
          <div class="pane-head" title={t('merge.result')}><span class="dot res" aria-hidden="true"></span>{t('merge.result')}</div>
          <div class="pane-body" bind:this={resultEl}></div>
        </div>
        <div class="pane">
          <div class="pane-head" title={theirsTitle}><span class="dot theirs" aria-hidden="true"></span>{theirsTitle}</div>
          <div class="pane-body" bind:this={theirsEl}></div>
        </div>
      </div>
      {#if loading}
        <div class="absolute inset-0 flex items-center justify-center text-[12px] text-muted" role="status">{t('common.loading')}</div>
      {/if}
    {/if}
  </div>
</section>

<style>
  .panes {
    grid-template-columns: 1fr 1.2fr 1fr;
  }
  .pane {
    display: flex;
    min-width: 0;
    min-height: 0;
    flex-direction: column;
    border-right: 1px solid var(--border);
  }
  .pane:last-child {
    border-right: 0;
  }
  .pane-head {
    display: flex;
    height: 30px;
    flex-shrink: 0;
    align-items: center;
    gap: 6px;
    overflow: hidden;
    border-bottom: 1px solid var(--border);
    background: var(--surface-1);
    padding: 0 12px;
    font-size: 12px;
    font-weight: 600;
    white-space: nowrap;
    text-overflow: ellipsis;
    color: var(--text);
  }
  .pane-body {
    min-height: 0;
    flex: 1;
    overflow: hidden;
  }
  .pane-body :global(.cm-editor) {
    height: 100%;
  }
  .dot {
    width: 8px;
    height: 8px;
    flex-shrink: 0;
    border-radius: 9999px;
  }
  .dot.ours {
    background: var(--accent);
  }
  .dot.theirs {
    background: var(--renamed);
  }
  .dot.res {
    background: var(--added);
  }
  .primary {
    border-color: transparent;
    background: var(--button-primary);
    color: var(--button-primary-text);
  }
  .primary:hover:not(:disabled) {
    background: var(--button-primary-hover);
  }
</style>
