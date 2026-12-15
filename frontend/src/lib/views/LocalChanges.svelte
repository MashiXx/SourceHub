<script lang="ts">
  import { untrack } from 'svelte'
  import SplitPane from '../components/SplitPane.svelte'
  import FileList from '../components/FileList.svelte'
  import DiffView from '../components/DiffView.svelte'
  import CommitBox from './CommitBox.svelte'
  import { api, errText, type FileChange, type FileDiff, type RepoInfo } from '../api'
  import { refresh, statusUnsure, ui } from '../state.svelte'
  import { confirm } from '../dialogs.svelte'
  import { toast } from '../toast.svelte'
  import { nextSelection } from './changes-logic'
  import { saveSelection, savedSelection } from './changes-store'
  import { t, tn, translateError } from '../i18n/index.svelte'
  import { EyeOff, TriangleAlert } from '@lucide/svelte'
  import { repoCaps, resolvablePaths, vcsLabels } from '../vcs-ui'

  let { repo }: { repo: RepoInfo } = $props()

  type Sel = { path: string; staged: boolean }

  const status = $derived(ui.status[repo.id])
  /** "Stage"/"Unstage" vs "Mark for commit"/"Unmark" (SVN's virtual staging). */
  const L = $derived(vcsLabels(repo))
  const unstaged = $derived(status?.unstaged ?? [])
  const staged = $derived(status?.staged ?? [])
  const statusError = $derived(ui.statusError[repo.id] ?? '')
  const watchError = $derived(ui.watchError[repo.id] ?? '')
  /** Freshness unknown (reload pending, failed or not loaded): destructive actions are off. */
  const unsure = $derived(statusUnsure(repo.id))
  let retrying = $state(false)

  async function retry() {
    retrying = true
    try {
      await refresh(repo.id)
    } finally {
      retrying = false
    }
  }

  // Restored from / saved to the per-repo store so a remount keeps the selected file.
  let sel = $state<Sel | null>(savedSelection(untrack(() => repo.id)))
  $effect(() => saveSelection(repo.id, sel))
  let diff = $state<FileDiff | null>(null)
  let diffLoading = $state(false)
  let busy = $state(false)

  // Previous lists, to pick a neighbour when the selected file disappears.
  let prev = { unstaged: [] as FileChange[], staged: [] as FileChange[] }

  $effect(() => {
    const lists = { unstaged, staged }
    untrack(() => {
      const s = sel
      if (s) {
        const now = s.staged ? lists.staged : lists.unstaged
        if (!now.some((f) => f.path === s.path)) {
          const before = s.staged ? prev.staged : prev.unstaged
          const present = new Set(now.map((f) => f.path))
          const removed = before.filter((f) => !present.has(f.path)).map((f) => f.path)
          const next = nextSelection(before, removed, s.path)
          sel = next ? { path: next, staged: s.staged } : null
        }
      }
      prev = lists
    })
  })

  // Load the diff for the selection; also reload whenever status refreshes (the file may have changed).
  // `seq` is bumped on EVERY run (incl. clearing the selection), so any in-flight response
  // for an older selection is dropped.
  let seq = 0
  $effect(() => {
    const s = sel
    void status
    const my = ++seq
    if (!s) {
      diff = null
      diffLoading = false
      return
    }
    const f = (s.staged ? staged : unstaged).find((x) => x.path === s.path)
    if (!f) {
      diffLoading = false
      return
    }
    diffLoading = true
    api
      .fileDiff(repo.id, { path: f.path, oldPath: f.oldPath || undefined, staged: s.staged })
      .then((d) => {
        if (my !== seq) return
        // Keep the same object when nothing changed so the editor (and its scroll) is not rebuilt.
        const cur = untrack(() => diff)
        if (cur && cur.path === d.path && cur.old === d.old && cur.new === d.new && cur.binary === d.binary && cur.tooLarge === d.tooLarge)
          return
        diff = d
      })
      .catch((e) => {
        if (my !== seq) return
        diff = null
        toast('error', t('diff.loadFailed'), errText(e))
      })
      .finally(() => {
        if (my === seq) diffLoading = false
      })
  })

  async function run(title: string, fn: () => Promise<unknown>) {
    busy = true
    try {
      await fn()
    } catch (e) {
      toast('error', title, errText(e))
    } finally {
      busy = false
      await refresh(repo.id)
    }
  }

  const paths = (fs: FileChange[]) => fs.map((f) => f.path)
  /** A commit is running: mark/unmark (stage/unstage) waits for it (the backend would block). */
  const committing = $derived(!!ui.committing[repo.id])
  /** "Will commit" row the last commit failed on (unsafe / too large folder). */
  const problem = $derived(ui.commitProblem[repo.id] ?? null)
  const stage = (fs: FileChange[]) => !committing && run(t(L.stageFailed), () => api.stage(repo.id, paths(fs)))
  const unstage = (fs: FileChange[]) => !committing && run(t(L.unstageFailed), () => api.unstage(repo.id, paths(fs)))

  // Point at the failing row: select it (scrolls it into view and shows its diff).
  $effect(() => {
    const p = problem
    if (p) untrack(() => (sel = { path: p, staged: true }))
  })

  /** SVN: mark conflicted files as resolved (after the user fixed them). */
  async function resolve(ps: string[]) {
    let ok = false
    await run(t('changes.resolveFailed'), async () => {
      await api.resolve(repo.id, ps)
      ok = true
    })
    if (ok) toast('success', tn('changes.resolved', ps.length))
  }
  const resolveItems = (fs: FileChange[]) => {
    const ps = resolvablePaths(repo, fs)
    return ps.length ? [{ label: t('changes.resolve'), run: () => resolve(ps) }] : []
  }

  async function discard(fs: FileChange[]) {
    if (unsure) return
    const n = fs.length
    const untracked = fs.filter((f) => f.kind === 'untracked').length
    const ok = await confirm({
      title: t('changes.discardTitle'),
      message: tn('changes.discardMessage', n),
      okLabel: t('changes.discardOk'),
      danger: true,
      items: fs.map((f) => (f.oldPath ? `${f.oldPath} → ${f.path}` : f.path)),
      warning: untracked ? tn('changes.discardUntracked', untracked) : undefined,
    })
    if (ok) await run(t('changes.discardFailed'), () => api.discard(repo.id, fs))
  }

  // Discard is offered only while the shown status is known to be fresh.
  const unstagedMenu = (fs: FileChange[]) => [
    ...(committing ? [] : [{ label: t(L.stage), run: () => stage(fs) }]),
    ...resolveItems(fs),
    ...(unsure ? [] : [{ label: t('changes.discardMenu'), danger: true, run: () => discard(fs) }]),
  ]
  const stagedMenu = (fs: FileChange[]) => [...(committing ? [] : [{ label: t(L.unstage), run: () => unstage(fs) }]), ...resolveItems(fs)]
</script>

{#snippet header(title: string, n: number, action: string, onclick: () => void, showWatch = false)}
  <div class="panel-head pl-3 pr-1.5">
    <span class="section-header min-w-0 flex-1 truncate text-fg">{title} <span class="font-normal text-muted tabular-nums">{n}</span></span>
    {#if showWatch && watchError}
      <span
        class="flex shrink-0 items-center gap-1 text-[11px] text-modified"
        role="status"
        title={t('watch.offHint', { error: translateError(watchError) })}
      >
        <EyeOff size={12} aria-hidden="true" />{t('watch.off')}
      </span>
    {/if}
    <button
      type="button"
      class="h-[22px] shrink-0 rounded-[6px] px-2 text-[12px] font-medium text-accent hover:bg-hover disabled:pointer-events-none disabled:text-muted disabled:opacity-60"
      disabled={n === 0 || busy || committing}
      {onclick}>{action}</button
    >
  </div>
{/snippet}

{#snippet emptyNote(text: string)}
  <div class="flex h-full items-center justify-center px-4 text-center text-[12px] text-muted">{text}</div>
{/snippet}

<div class="h-full min-h-0 bg-surface-1">
  <SplitPane name="changes" direction="h" initial={360} min={240}>
    {#snippet a()}
      <div class="flex h-full min-h-0 flex-col bg-surface-1">
        {#if statusError}
          <div class="flex shrink-0 items-start gap-2 border-b border-line bg-surface-2 px-3 py-2 text-[12px]" role="alert">
            <TriangleAlert size={14} class="mt-px shrink-0 text-deleted" aria-hidden="true" />
            <div class="min-w-0 flex-1">
              <div class="font-medium text-fg">{t('changes.statusFailed')}</div>
              <div class="mt-0.5 line-clamp-3 break-words text-muted select-text" title={translateError(statusError)}>{translateError(statusError)}</div>
              {#if status}<div class="mt-0.5 text-muted">{t('changes.statusStale')}</div>{/if}
            </div>
            <button
              type="button"
              class="h-[22px] shrink-0 rounded-[6px] border border-line px-2 text-[12px] text-fg hover:bg-surface-3 disabled:opacity-40"
              disabled={retrying}
              onclick={retry}>{t('changes.retry')}</button
            >
          </div>
        {/if}
        <div class="min-h-0 flex-1">
          <SplitPane name="changes-left" direction="v" initial={260} min={84}>
            {#snippet a()}
              <div class="flex h-full min-h-0 flex-col">
                {@render header(t(L.unstagedHeader), unstaged.length, t(L.stageAll), () => stage(unstaged), true)}
                <div class="min-h-0 flex-1">
                  {#if !status}
                    {@render emptyNote(statusError ? t('changes.statusFailed') : t('common.loading'))}
                  {:else if unstaged.length === 0}
                    {@render emptyNote(t(L.noUnstaged))}
                  {:else}
                    <FileList
                      files={unstaged}
                      label={t(L.unstagedList)}
                      selected={sel && !sel.staged ? sel.path : null}
                      onSelect={(f) => (sel = { path: f.path, staged: false })}
                      onPrimary={stage}
                      primaryLabel={t(L.stage)}
                      primaryDisabled={committing}
                      contextItems={unstagedMenu}
                    />
                  {/if}
                </div>
              </div>
            {/snippet}
            {#snippet b()}
              <div class="flex h-full min-h-0 flex-col">
                {@render header(t(L.stagedHeader), staged.length, t(L.unstageAll), () => unstage(staged))}
                {#if repoCaps(repo).virtualStaging}
                  <!-- SVN has no index: the "will commit" selection lives only in this session. -->
                  <p class="selection-hint shrink-0 border-b border-line px-3 py-1 text-[11px] leading-snug text-muted">
                    {t('changes.svn.selectionHint')}
                  </p>
                {/if}
                <div class="min-h-0 flex-1">
                  {#if status && staged.length === 0}
                    {@render emptyNote(t(L.noStaged))}
                  {:else}
                    <FileList
                      files={staged}
                      label={t(L.stagedList)}
                      selected={sel && sel.staged ? sel.path : null}
                      onSelect={(f) => (sel = { path: f.path, staged: true })}
                      onPrimary={unstage}
                      primaryLabel={t(L.unstage)}
                      primaryDisabled={committing}
                      flagged={problem}
                      contextItems={stagedMenu}
                    />
                  {/if}
                </div>
              </div>
            {/snippet}
          </SplitPane>
        </div>
        <div class="h-[148px] shrink-0 border-t border-line">
          <CommitBox {repo} />
        </div>
      </div>
    {/snippet}
    {#snippet b()}
      <DiffView {diff} loading={diffLoading} />
    {/snippet}
  </SplitPane>
</div>
