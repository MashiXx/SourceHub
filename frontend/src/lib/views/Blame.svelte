<script lang="ts">
  // Blame: the file's text with, per group of lines, the commit that last changed them (author,
  // date, short id in the gutter). Click a gutter entry — or press Enter on the current line — to
  // jump to that commit in History. Binary / not-UTF-8 files show a message instead of text.
  import { onDestroy, untrack } from 'svelte'
  import { ArrowLeft, FileClock, FileWarning, LoaderCircle, RotateCw, TriangleAlert } from '@lucide/svelte'
  import type { LanguageSupport } from '@codemirror/language'
  import { api, errText, type BlameLine, type RepoInfo } from '../api'
  import { withAuthRetry } from '../auth.svelte'
  import { loadLanguage } from '../components/DiffView.svelte'
  import { closeFileView, fileViews, jumpToCommit, openFileHistory } from '../file-views.svelte'
  import { baseName, fullDate, fullDateTime } from '../format'
  import { errorCode, t, tn, translateError } from '../i18n/index.svelte'
  import { ui } from '../state.svelte'
  import { repoCaps } from '../vcs-ui'
  import { groupAt, groupBlame, shortId, type BlameGroup } from './blame-logic'
  import { createBlame, type BlameEditor, type GroupText } from './blame-cm'

  let { repo }: { repo: RepoInfo } = $props()

  const target = $derived(fileViews.blame[repo.id])
  const path = $derived(target?.path ?? '')

  /** Above this many characters the file is shown without syntax highlighting (as in the diff view). */
  const PLAIN_TEXT_CHARS = 1_000_000

  let lines = $state<BlameLine[]>([])
  let groups = $state<BlameGroup[]>([])
  let loading = $state(false)
  let error = $state('')
  let host = $state<HTMLDivElement>()
  let editor: BlameEditor | null = null
  /** Current line (0-based), -1 = none. */
  let cur = $state(-1)
  let gen = 0
  let shownKey = ''
  let reloadSeq = $state(0)

  const curGroup = $derived(cur >= 0 ? (groups[groupAt(groups, cur)] ?? null) : null)
  const errCode = $derived(error ? errorCode(error) : undefined)
  /** Failures that are a property of the file (not retryable): shown as a notice, not an error. */
  const fileNotice = $derived(errCode === 'blame_binary' || errCode === 'blame_not_utf8' || errCode === 'blame_untracked')

  function who(g: BlameGroup): string {
    return g.uncommitted ? t('blame.uncommitted') : g.author || t('blame.unknownAuthor')
  }
  function describe(g: BlameGroup): GroupText {
    return {
      author: who(g),
      date: g.uncommitted || !g.time ? '' : fullDate(new Date(g.time * 1000)),
      id: shortId(g.hash),
      title: g.uncommitted
        ? t('blame.uncommitted')
        : `${g.author} · ${g.time ? fullDateTime(g.time) : ''}\n${shortId(g.hash)}${g.summary ? ' · ' + g.summary : ''}\n${t('blame.jumpHint')}`,
      uncommitted: g.uncommitted,
    }
  }

  function destroyEditor() {
    editor?.destroy()
    editor = null
  }
  onDestroy(destroyEditor)

  async function load(p: string, rev: string) {
    const g = ++gen
    const id = repo.id
    loading = true
    error = ''
    try {
      const ls = (await withAuthRetry(id, () => api.blame(id, p, rev), { background: true })) ?? []
      if (g !== gen) return
      let lang: LanguageSupport | null = null
      if (ls.reduce((n, l) => n + l.text.length + 1, 0) <= PLAIN_TEXT_CHARS) lang = await loadLanguage(p)
      if (g !== gen) return
      lines = ls
      groups = groupBlame(ls)
      cur = ls.length ? 0 : -1
      build(lang)
    } catch (e) {
      if (g !== gen) return
      destroyEditor()
      lines = []
      groups = []
      cur = -1
      error = errText(e)
    } finally {
      if (g === gen) loading = false
    }
  }

  let pendingLang: LanguageSupport | null = null
  function build(lang: LanguageSupport | null) {
    pendingLang = lang
    mount()
  }
  function mount() {
    destroyEditor()
    if (!host || !lines.length) return
    editor = createBlame(
      host,
      lines.map((l) => l.text),
      {
        groups,
        text: describe,
        onLine: (n) => select(n, false),
        onJump: (g) => jumpToCommit(repo.id, g.hash),
        aria: t('blame.contentAria', { path }),
        describedby: statusId,
        lang: pendingLang,
      },
    )
    editor.show(Math.max(cur, 0), false)
  }
  // The editor's host exists only while there is text to show: (re)build when it appears.
  $effect(() => {
    void host
    if (host && lines.length && !editor) untrack(mount)
  })

  const uid = $props.id()
  const statusId = `${uid}-status`

  function select(n: number, scroll = true) {
    if (n < 0 || n >= lines.length) return
    cur = n
    editor?.show(n, scroll)
  }

  function onKey(e: KeyboardEvent) {
    if (!lines.length || e.ctrlKey || e.metaKey || e.altKey) return
    const page = Math.max(1, Math.floor((host?.clientHeight ?? 400) / 20) - 2)
    const at = cur < 0 ? 0 : cur
    switch (e.key) {
      case 'ArrowDown': select(Math.min(lines.length - 1, at + 1)); break
      case 'ArrowUp': select(Math.max(0, at - 1)); break
      case 'PageDown': select(Math.min(lines.length - 1, at + page)); break
      case 'PageUp': select(Math.max(0, at - page)); break
      case 'Home': select(0); break
      case 'End': select(lines.length - 1); break
      case 'Enter':
        if (curGroup && !curGroup.uncommitted) jumpToCommit(repo.id, curGroup.hash)
        break
      default:
        return
    }
    e.preventDefault()
  }

  // Load for the shown file; reload when refs/history changed or on request.
  $effect(() => {
    const tg = target
    const v = ui.refsVersion[repo.id] ?? 0
    const seq = reloadSeq
    untrack(() => {
      if (!tg) return
      const key = `${tg.path}\0${tg.rev}\0${v}\0${seq}`
      if (key === shownKey) return
      shownKey = key
      void load(tg.path, tg.rev)
    })
  })

  const btn =
    'inline-flex h-[24px] shrink-0 items-center gap-1 rounded-[6px] border border-line bg-surface-1 px-2 text-[12px] font-medium text-fg hover:bg-hover disabled:cursor-not-allowed disabled:opacity-50 focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-[var(--focus-ring)]'

  const statusText = $derived.by(() => {
    if (!curGroup) return ''
    const head = t('blame.lineOf', { n: cur + 1, total: lines.length })
    if (curGroup.uncommitted) return `${head} · ${t('blame.uncommitted')}`
    return `${head} · ${curGroup.author} · ${curGroup.time ? fullDateTime(curGroup.time) : ''} · ${shortId(curGroup.hash)}${curGroup.summary ? ' · ' + curGroup.summary : ''}`
  })
</script>

<section class="flex h-full min-h-0 flex-col bg-surface-1" aria-label={t('blame.aria', { path })} data-blame>
  <div class="flex min-h-10 shrink-0 flex-wrap items-center gap-2 border-b border-line px-2 py-1.5">
    <button type="button" class={btn} onclick={() => closeFileView(repo.id)} aria-label={t('blame.back')} title={t('blame.back')}>
      <ArrowLeft size={14} aria-hidden="true" />
    </button>
    <div class="min-w-0 flex-1">
      <div class="truncate text-[13px] font-semibold text-fg" title={path}>{baseName(path) || t('blame.title')}</div>
      <div class="truncate text-[12px] text-muted">
        {path}{#if target?.rev}<span class="ml-1">@ {shortId(target.rev)}</span>{/if}
      </div>
    </div>
    {#if lines.length}
      <span class="text-[12px] text-muted">{tn('blame.lines', lines.length)}</span>
    {/if}
    <button type="button" class={btn} disabled={loading} onclick={() => reloadSeq++} title={t('blame.reload')} aria-label={t('blame.reload')}>
      <RotateCw size={14} aria-hidden="true" />
    </button>
    {#if repoCaps(repo).fileHistory}
      <button type="button" class={btn} onclick={() => openFileHistory(repo, path)}>
        <FileClock size={14} aria-hidden="true" />{t('blame.history')}
      </button>
    {/if}
  </div>

  {#if error}
    <div class="flex min-h-0 flex-1 items-center justify-center p-6">
      <div class="w-full max-w-[520px] rounded-lg border border-line bg-surface-2 p-4 shadow-card" role={fileNotice ? 'status' : 'alert'} data-blame-notice={fileNotice ? errCode : undefined}>
        <div class="flex items-start gap-2.5">
          {#if fileNotice}
            <FileWarning size={16} class="mt-0.5 shrink-0 text-muted" aria-hidden="true" />
          {:else}
            <TriangleAlert size={16} class="mt-0.5 shrink-0 text-deleted" aria-hidden="true" />
          {/if}
          <div class="min-w-0 flex-1">
            <div class="text-[12px] break-words text-fg select-text">{translateError(error)}</div>
            {#if !fileNotice}
              <button type="button" class="{btn} mt-3" disabled={loading} onclick={() => reloadSeq++}>{t('history.retry')}</button>
            {/if}
          </div>
        </div>
      </div>
    </div>
  {:else if loading && !lines.length}
    <div class="flex min-h-0 flex-1 items-center justify-center gap-2 text-muted" role="status">
      <LoaderCircle size={16} class="animate-spin" aria-hidden="true" />{t('blame.loading')}
    </div>
  {:else if !lines.length}
    <div class="flex min-h-0 flex-1 items-center justify-center text-muted">{t('blame.empty')}</div>
  {:else}
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
    <div class="blame-host min-h-0 flex-1" bind:this={host} onkeydown={onKey} role="group" aria-label={t('blame.contentAria', { path })}></div>
  {/if}
  <div id={statusId} class="h-7 shrink-0 truncate border-t border-line bg-surface-2 px-3 text-[12px] leading-7 text-muted" role="status" aria-live="polite">
    {statusText}
  </div>
</section>

<style>
  .blame-host :global(.cm-editor) {
    height: 100%;
  }
</style>
