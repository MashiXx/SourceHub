<script lang="ts">
  // Pre-commit review: the files that will be committed (Git: staged; SVN: "Will commit" rows) with
  // their diffs (loaded lazily, one file at a time) and the message. The Commit button calls the
  // commit box's own commit action — there is no second commit path.
  import { untrack } from 'svelte'
  import { X, LoaderCircle, GitCommitHorizontal } from '@lucide/svelte'
  import { dialogT, fadeT } from '../motion'
  import { api, errText, type FileChange, type FileDiff, type RepoInfo } from '../api'
  import { focusTrap } from '../a11y/focus-trap'
  import { portal } from '../a11y/portal'
  import { fileAccessibleName } from '../a11y/labels'
  import { changeColor, changeLetter } from '../format'
  import { t, tn } from '../i18n/index.svelte'
  import DiffView from './DiffView.svelte'
  import DiffError from './DiffError.svelte'

  let {
    repo,
    files,
    message,
    amendHash = null,
    amend = false,
    canCommit,
    generation = 0,
    stale = false,
    onCommit,
    onclose,
  }: {
    repo: RepoInfo
    /** The staged files (Git) / "Will commit" rows (SVN). */
    files: FileChange[]
    message: string
    /** Short hash of the commit being amended (null when unknown). */
    amendHash?: string | null
    amend?: boolean
    canCommit: boolean
    /** Changes whenever a new status (index) snapshot arrives: the shown diffs are reloaded. */
    generation?: number
    /** True while the status shown may be outdated (reload pending or failed). */
    stale?: boolean
    onCommit: () => void
    onclose: () => void
  } = $props()

  const uid = $props.id()
  const titleId = `${uid}-title`

  type Item = { key: string; group: 'staged' | 'head'; f: FileChange }
  // Amend: the commit's own changes (HEAD) are part of the result as well as what is staged now.
  let headFiles = $state<FileChange[] | null>(null)
  let headError = $state<string | null>(null)
  /** Generation the HEAD list was loaded for (amend: Commit waits until it matches the current one). */
  let headGen = $state(-1)
  let headSeq = 0
  $effect(() => {
    if (!amend) {
      headFiles = null
      headError = null
      headGen = -1
      return
    }
    const gen = generation
    const my = ++headSeq
    api
      .commitFiles(repo.id, 'HEAD')
      .then((r) => {
        if (my === headSeq) {
          headFiles = r ?? []
          headError = null
          headGen = gen
        }
      })
      .catch((e) => {
        if (my === headSeq) headError = errText(e)
      })
  })
  const items = $derived<Item[]>([
    ...files.map((f) => ({ key: `staged:${f.path}`, group: 'staged' as const, f })),
    ...(amend ? (headFiles ?? []).map((f) => ({ key: `head:${f.path}`, group: 'head' as const, f })) : []),
  ])

  /** Files in the resulting commit: staged + (amend) the commit's own, a path in both counted once. */
  const commitCount = $derived(new Set(items.map((i) => i.f.path)).size)

  let selected = $state<string | null>(untrack(() => files[0] && `staged:${files[0].path}`))
  // The selected file may leave the list (status refresh while open): fall back to the first.
  $effect(() => {
    if (selected && !items.some((i) => i.key === selected)) selected = items[0]?.key ?? null
    else if (!selected && items.length) selected = items[0].key
  })
  const selItem = $derived(items.find((i) => i.key === selected) ?? null)

  let diff = $state<FileDiff | null>(null)
  let loading = $state(false)
  let error = $state<string | null>(null)
  let retry = $state(0)
  /** Generation the shown diff (or error) was loaded for. */
  let diffGen = $state(-1)
  let seq = 0
  // Lazy: only the selected file's diff is requested; it reloads when the index changes.
  $effect(() => {
    const it = selItem
    void retry
    const gen = generation
    const my = ++seq
    if (!it) {
      diff = null
      error = null
      loading = false
      diffGen = gen
      return
    }
    loading = true
    error = null
    const req = it.group === 'head' ? { path: it.f.path, oldPath: it.f.oldPath || undefined, commit: 'HEAD' } : { path: it.f.path, oldPath: it.f.oldPath || undefined, staged: true }
    api
      .fileDiff(repo.id, req)
      .then((d) => {
        if (my === seq) {
          diff = d
          diffGen = gen
        }
      })
      .catch((e) => {
        if (my !== seq) return
        diff = null
        error = errText(e)
      })
      .finally(() => {
        if (my === seq) loading = false
      })
  })
  /** The review shows the current index: Commit waits until it does. */
  const fresh = $derived(!stale && !loading && !error && !headError && diffGen === generation && (!amend || (headFiles !== null && headGen === generation)))

  function key(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.preventDefault()
      e.stopPropagation()
      onclose()
    } else if ((e.key === 'ArrowDown' || e.key === 'ArrowUp') && (e.target as HTMLElement | null)?.closest('[data-review-files]')) {
      e.preventDefault()
      const i = items.findIndex((x) => x.key === selected)
      const n = items.length
      if (n) selected = items[(i + (e.key === 'ArrowDown' ? 1 : -1) + n) % n].key
      requestAnimationFrame(() => document.querySelector<HTMLElement>(`[data-review-files] [aria-selected="true"]`)?.focus())
    }
  }

  const dir = (p: string) => (p.includes('/') ? p.slice(0, p.lastIndexOf('/') + 1) : '')
  const base = (p: string) => p.slice(p.lastIndexOf('/') + 1)
</script>

<svelte:window onkeydown={key} />

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div use:portal class="fixed inset-0 z-50 grid place-items-center bg-scrim" in:fadeT|global onclick={onclose} data-commit-review>
  <div
    in:dialogT|global
    class="flex h-[min(680px,88vh)] w-[min(1040px,94vw)] flex-col overflow-hidden rounded-xl border border-line bg-raised shadow-dialog"
    onclick={(e) => e.stopPropagation()}
    role="dialog"
    tabindex="-1"
    aria-modal="true"
    aria-labelledby={titleId}
    use:focusTrap
  >
    <div class="flex h-11 shrink-0 items-center gap-2 border-b border-line pr-2 pl-4">
      <h2 id={titleId} class="flex-1 text-[14px] font-semibold">{t('review.title')}</h2>
      <button
        type="button"
        class="grid size-7 place-items-center rounded-md text-muted hover:bg-hover hover:text-fg"
        title={t('review.close')}
        aria-label={t('review.close')}
        onclick={onclose}><X size={16} /></button
      >
    </div>

    <div class="shrink-0 border-b border-line bg-surface-2 px-4 py-2.5">
      {#if amend}
        <div class="mb-1 flex items-center gap-1.5 text-[12px] font-medium text-modified" data-review-amend>
          <GitCommitHorizontal size={13} aria-hidden="true" />{amendHash ? t('review.amending', { hash: amendHash }) : t('review.amendingNoHash')}
        </div>
      {/if}
      <div class="section-header pb-1">{t('review.message')}</div>
      <pre class="max-h-24 overflow-auto font-sans text-[13px] leading-[18px] whitespace-pre-wrap {message.trim() ? 'text-fg' : 'text-muted'}" data-review-message>{message.trim() ? message : t('review.noMessage')}</pre>
    </div>

    <div class="flex min-h-0 flex-1">
      <div class="flex w-[300px] shrink-0 flex-col border-r border-line">
        <div class="section-header px-3 pt-2 pb-1">{t('review.files')} · {items.length}</div>
        {#if items.length}
          <ul class="min-h-0 flex-1 overflow-y-auto px-1.5 pb-1.5" role="listbox" aria-label={t('review.fileList')} data-review-files>
            {#each items as it, i (it.key)}
              {#if amend && (i === 0 || items[i - 1].group !== it.group)}
                <li role="presentation" class="section-header px-1.5 pt-2 pb-1" data-review-group={it.group}>
                  {it.group === 'staged' ? t('review.groupStaged') : amendHash ? t('review.groupHead', { hash: amendHash }) : t('review.groupHeadNoHash')}
                </li>
              {/if}
              <!-- svelte-ignore a11y_click_events_have_key_events -->
              <li
                role="option"
                aria-selected={it.key === selected}
                tabindex={it.key === selected ? 0 : -1}
                aria-label={(amend ? (it.group === 'staged' ? t('review.groupStaged') : t('review.groupHeadShort')) + ', ' : '') + fileAccessibleName(it.f)}
                class="flex h-7 cursor-pointer items-center gap-2 rounded-md px-1.5 {it.key === selected ? 'bg-selection text-selection-fg' : 'hover:bg-hover'}"
                title={it.f.path}
                onclick={() => (selected = it.key)}
              >
                <span class="w-3.5 shrink-0 text-center font-mono text-[11px] font-semibold" style:color={changeColor(it.f.kind)} aria-hidden="true">{changeLetter(it.f.kind)}</span>
                <span class="min-w-0 flex-1 truncate"><span class="text-muted">{dir(it.f.path)}</span>{base(it.f.path)}</span>
              </li>
            {/each}
          </ul>
        {:else}
          <div class="px-3 py-4 text-[12px] text-muted" role="status">{headError ? headError : t('review.noFiles')}</div>
        {/if}
      </div>
      <div class="min-w-0 flex-1">
        {#if error && selItem}
          <DiffError path={selItem.f.path} {error} retrying={loading} onretry={() => retry++} />
        {:else if items.length}
          <DiffView {diff} {loading} />
        {:else}
          <div class="flex h-full items-center justify-center text-muted">{t('review.selectFile')}</div>
        {/if}
      </div>
    </div>

    <div class="flex h-12 shrink-0 items-center gap-2 border-t border-line px-4">
      <span class="min-w-0 flex-1 truncate text-[12px] text-muted">{tn('review.count', commitCount)}{#if !fresh && !error} · {t('review.refreshing')}{/if}{#if !canCommit && !message.trim()} · {t('review.needMessage')}{/if}</span>
      {#if loading}<LoaderCircle size={14} class="animate-spin text-muted" aria-hidden="true" />{/if}
      <button type="button" class="h-8 rounded-md border border-line bg-surface-2 px-3 font-medium hover:bg-hover" onclick={onclose}>{t('review.cancel')}</button>
      <button
        type="button"
        data-autofocus
        class="h-8 rounded-md bg-primary px-4 font-medium text-on-primary hover:bg-primary-hover disabled:cursor-not-allowed disabled:bg-surface-3 disabled:text-muted"
        disabled={!canCommit || !fresh}
        onclick={onCommit}>{t('review.commit')}</button
      >
    </div>
  </div>
</div>
