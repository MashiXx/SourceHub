<script lang="ts">
  import { untrack } from 'svelte'
  import FileList from '../components/FileList.svelte'
  import CommitBox from './CommitBox.svelte'
  import { api, errText, type FileChange, type RepoInfo } from '../api'
  import {
    isCurrent,
    mutationLabel,
    refresh,
    releaseMutation,
    reserveMutation,
    runMutation,
    statusUnsure,
    tabGeneration,
    ui,
  } from '../state.svelte'
  import type { MutationKind } from '../mutation'
  import { confirm } from '../dialogs.svelte'
  import { toast } from '../toast.svelte'
  import { discardPaths, nextSelection, pathSummary, revalidateDiscard } from './changes-logic'
  import { saveSelection, savedSelection } from './changes-store.svelte'
  import { errorCode, errorParams, t, tn, translateError } from '../i18n/index.svelte'
  import { EyeOff, Lock, LoaderCircle, TriangleAlert } from '@lucide/svelte'
  import { repoCaps, resolvablePaths, vcsLabels } from '../vcs-ui'
  import { openConflict } from '../merge-editor.svelte'
  import { fileOpsItems } from '../file-ops.svelte'
  import { unlockFiles } from '../svn-ops.svelte'
  import { baseName, dirName } from '../format'
  import { changesJump } from '../file-views.svelte'
  import { changeRows, toggleTargets, type ChangeRow } from './changes-rows'

  let { repo }: { repo: RepoInfo } = $props()

  type Sel = { path: string; staged: boolean }

  const status = $derived(ui.status[repo.id])
  /** "Stage"/"Unstage" vs "Mark for commit"/"Unmark" (SVN's virtual staging). */
  const L = $derived(vcsLabels(repo))
  const unstaged = $derived(status?.unstaged ?? [])
  const staged = $derived(status?.staged ?? [])
  /** One row per changed path (staged + unstaged parts merged), grouped: changes, changelists, new files. */
  const rows = $derived(changeRows(unstaged, staged))
  const rowMap = $derived(new Map(rows.map((r) => [r.file.path, r])))
  const rowFiles = $derived(rows.map((r) => r.file))
  const checkedCount = $derived(rows.filter((r) => r.check !== 'off').length)
  const rowsOf = (fs: FileChange[]) => fs.map((f) => rowMap.get(f.path)).filter((r): r is ChangeRow => !!r)
  const groupName = (k: string) => (k === 'new' ? t('changes.group.new') : k === 'changes' ? t('changes.group.changes') : k.slice(3))
  const locks = $derived(status?.locks ?? [])
  let locksOpen = $state(true)
  const statusError = $derived(ui.statusError[repo.id] ?? '')
  const watchError = $derived(ui.watchError[repo.id] ?? '')
  /** Watcher state for the header: off (failed), limited (degraded) or unknown (health check failed). */
  const watchIssue = $derived.by(() => {
    if (watchError) {
      const limited = errorCode(watchError) === 'watch_degraded'
      return { label: t(limited ? 'watch.limited' : 'watch.off'), hint: t(limited ? 'watch.limitedHint' : 'watch.offHint', { error: translateError(watchError) }) }
    }
    const unknown = ui.watchUnknown[repo.id]
    return unknown ? { label: t('watch.unknown'), hint: t('watch.unknownHint', { error: translateError(unknown) }) } : null
  })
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
  // Shared with the diff panel (a separate dock panel) through the per-repo store.
  const sel = $derived(savedSelection(repo.id))
  const select = (s: Sel | null) => saveSelection(repo.id, s)
  /**
   * A row clicked by the user: its diff is shown — when History (or the explorer) has the shared
   * diff/history group in the dock, the repo's view goes back to Changes so the diff tab comes up.
   */
  function pick(s: Sel) {
    select(s)
    const v = ui.view[repo.id] ?? 'changes'
    if (v !== 'changes' && v !== 'merge') ui.view[repo.id] = 'changes'
  }
  /** The repo's running local mutation (shared with menus/shortcuts; see mutation.ts). */
  const mutation = $derived(ui.mutation[repo.id])
  const busy = $derived(!!mutation)

  // A request from another view (the project explorer): select a file, maybe start its discard.
  $effect(() => {
    const j = changesJump[repo.id]
    if (!j || !status) return
    untrack(() => {
      delete changesJump[repo.id]
      select({ path: j.path, staged: j.staged })
      if (j.discard?.length) {
        const want = new Set(j.discard)
        const fs = unstaged.filter((f) => want.has(f.path))
        if (fs.length) void discard(fs)
      }
    })
  })

  // Previous rows, to pick a neighbour when the selected file disappears.
  let prev: FileChange[] = []
  /** The part of a row whose diff is shown: the wanted one when the row has it, else the other. */
  const partOf = (r: ChangeRow, staged: boolean) => (staged ? !!r.staged : !r.unstaged)

  $effect(() => {
    const now = rowFiles
    const map = rowMap
    untrack(() => {
      const s = sel
      if (s) {
        const r = map.get(s.path)
        if (r) {
          // Ticking / unticking moves the file between the index and the working tree: follow it.
          const staged = partOf(r, s.staged)
          if (staged !== s.staged) select({ path: s.path, staged })
        } else {
          const present = new Set(now.map((f) => f.path))
          const removed = prev.filter((f) => !present.has(f.path)).map((f) => f.path)
          const next = nextSelection(prev, removed, s.path)
          const nr = next ? map.get(next) : undefined
          select(nr ? { path: nr.file.path, staged: partOf(nr, false) } : null)
        }
      }
      prev = now
    })
  })

  /**
   * Run a local mutation under the repo's single reservation (refused while another one —
   * from any button, key, menu or shortcut — runs); failures of a still-current tab are shown.
   * Resolves true when it ran and succeeded.
   */
  async function run(kind: MutationKind, title: string, fn: () => Promise<unknown>): Promise<boolean> {
    const id = repo.id
    const gen = tabGeneration(id)
    let ok = false
    await runMutation(id, kind, async () => {
      try {
        await fn()
        ok = true
      } catch (e) {
        if (isCurrent(id, gen)) toast('error', title, errText(e))
      }
    })
    return ok
  }

  const paths = (fs: FileChange[]) => fs.map((f) => f.path)
  /** "Will commit" row the last commit failed on (unsafe / too large folder). */
  const problem = $derived(ui.commitProblem[repo.id] ?? null)
  const stage = (fs: FileChange[]) => run('staging', t(L.stageFailed), () => api.stage(repo.id, paths(fs)))
  const unstage = (fs: FileChange[]) => run('unstaging', t(L.unstageFailed), () => api.unstage(repo.id, paths(fs)))

  // Point at the failing row: select it (scrolls it into view and shows its diff).
  $effect(() => {
    const p = problem
    if (p) untrack(() => select({ path: p, staged: true }))
  })

  /** SVN: mark conflicted files as resolved (after the user fixed them). */
  async function resolve(ps: string[]) {
    const gen = tabGeneration(repo.id)
    const ok = await run('resolving', t('changes.resolveFailed'), () => api.resolve(repo.id, ps))
    if (ok && isCurrent(repo.id, gen)) toast('success', tn('changes.resolved', ps.length))
  }
  const resolveItems = (fs: FileChange[]) => {
    const ps = resolvablePaths(repo, fs)
    return ps.length ? [{ label: t('changes.resolve'), run: () => resolve(ps) }] : []
  }
  /** A conflicted row opens the three-way merge editor (double-click / Enter / menu). */
  const openRow = (f: FileChange) => {
    if (f.kind !== 'conflicted' || !repoCaps(repo).conflicts3) return false
    void openConflict(repo, f.path)
    return true
  }
  const mergeItems = (fs: FileChange[]) =>
    fs.length === 1 && fs[0].kind === 'conflicted' && repoCaps(repo).conflicts3
      ? [{ label: t('changes.openMergeEditor'), run: () => void openConflict(repo, fs[0].path) }]
      : []

  /**
   * Discard with revalidation: (1) reload the status and fingerprint the files (size, mtime,
   * content hash) that the dialog will list; (2) confirm; (3) the backend re-checks the
   * status and fingerprints right before discarding and refuses with changed_since_confirm
   * if anything changed while the dialog was open (nothing is discarded then).
   */
  async function discard(fs: FileChange[]) {
    if (unsure) return
    const id = repo.id
    const gen = tabGeneration(id)
    if (gen === undefined) return
    const r = reserveMutation(id, 'discarding')
    if (!r) return
    let changes: FileChange[]
    let fps: Record<string, string>
    try {
      const st = await api.status(id)
      const v = revalidateDiscard(fs, st.unstaged ?? [])
      if (v.gone.length) {
        if (isCurrent(id, gen)) toast('error', t('changes.discardGone'), t('changes.discardGoneDetail', { paths: pathSummary(v.gone) }))
        await refresh(id)
        return
      }
      changes = v.changes
      // Hashing can take long on big files/folders: show it and let Escape stop it.
      const token = `fp-${id}-${Date.now()}`
      const onEsc = (e: KeyboardEvent) => {
        if (e.key !== 'Escape') return
        e.preventDefault() // used up: it stops the hashing, not also a maximized dock group
        void api.fingerprintsCancel(token).catch(() => {})
      }
      window.addEventListener('keydown', onEsc, true)
      toast('info', t('changes.discardChecking'), t('changes.discardCheckingHint'))
      try {
        fps = await api.fingerprints(id, discardPaths(changes), token)
      } finally {
        window.removeEventListener('keydown', onEsc, true)
      }
    } catch (e) {
      if (isCurrent(id, gen) && errorCode(errText(e)) !== 'canceled') toast('error', t('changes.discardFailed'), errText(e))
      return
    } finally {
      releaseMutation(r)
    }
    if (!isCurrent(id, gen)) return
    const untracked = changes.filter((f) => f.kind === 'untracked').length
    const ok = await confirm({
      title: t('changes.discardTitle'),
      message: tn('changes.discardMessage', changes.length),
      okLabel: t('changes.discardOk'),
      danger: true,
      items: changes.map((f) => (f.oldPath ? `${f.oldPath} → ${f.path}` : f.path)),
      warning: untracked ? tn('changes.discardUntracked', untracked) : undefined,
    })
    if (!ok || !isCurrent(id, gen)) return
    await runMutation(id, 'discarding', async () => {
      try {
        await api.discardChecked(id, gen, changes, fps)
      } catch (e) {
        if (!isCurrent(id, gen)) return
        const msg = errText(e)
        const code = errorCode(msg)
        if (code === 'stale_repo') return
        if (code === 'changed_since_confirm') {
          const ps = errorParams(msg).paths
          const list = Array.isArray(ps) ? ps.map(String) : []
          toast('error', t('changes.discardChanged'), t('changes.discardChangedDetail', { paths: pathSummary(list) }))
        } else toast('error', t('changes.discardFailed'), msg)
      }
    })
  }

  /** The checkbox: tick (stage / mark) the rows, or untick them when all are ticked already. */
  function toggle(fs: FileChange[]) {
    const tg = toggleTargets(rowsOf(fs))
    if (!tg.files.length || busy) return
    void (tg.action === 'stage' ? stage(tg.files) : unstage(tg.files))
  }

  // Discard is offered only while the shown status is known to be fresh; nothing while busy.
  const rowMenu = (fs: FileChange[]) => {
    const rs = rowsOf(fs)
    const un = rs.flatMap((r) => (r.unstaged ? [r.unstaged] : []))
    const st = rs.flatMap((r) => (r.staged ? [r.staged] : []))
    const shownFiles = rs.map((r) => r.file)
    const one = rs.length === 1 && rs[0].check === 'mixed' ? rs[0] : null
    const other = one && sel?.path === one.file.path ? !sel.staged : true
    return [
      ...mergeItems(shownFiles),
      ...(one ? [{ label: t(other ? 'changes.showStaged' : 'changes.showUnstaged'), run: () => pick({ path: one.file.path, staged: other }) }] : []),
      ...(busy
        ? []
        : [
            ...(un.length ? [{ label: t(L.stage), run: () => stage(un) }] : []),
            ...(st.length ? [{ label: t(L.unstage), run: () => unstage(st) }] : []),
            ...resolveItems(shownFiles),
            ...fileOpsItems(repo, un.length === rs.length ? un : shownFiles),
          ]),
      ...(unsure || busy || !un.length ? [] : [{ label: t('changes.discardMenu'), danger: true, run: () => discard(un) }]),
    ]
  }
</script>

{#snippet header()}
  <div class="panel-head pl-3 pr-1.5">
    <span class="section-header min-w-0 flex-1 truncate text-fg"
      >{t('changes.title')} <span class="font-normal text-muted tabular-nums" data-selected-count>{t('changes.selectedOf', { n: checkedCount, m: rows.length })}</span></span
    >
    {#if mutation}
      <!-- One per-repo busy state (stage/unstage/discard/commit/…): every entry point waits for it. -->
      <span class="flex shrink-0 items-center gap-1 text-[12px] text-muted" role="status" data-mutation={mutation}>
        <LoaderCircle size={12} class="animate-spin motion-reduce:animate-none" aria-hidden="true" />{mutationLabel(repo.id, mutation)}
      </span>
    {/if}
    {#if watchIssue}
      <span
        class="flex shrink-0 items-center gap-1 text-[12px] text-modified"
        role="status"
        title={watchIssue.hint}
        aria-label={`${watchIssue.label}. ${watchIssue.hint}`}
        data-watch-issue
      >
        <EyeOff size={12} aria-hidden="true" />{watchIssue.label}
      </span>
    {/if}
  </div>
{/snippet}

{#snippet emptyNote(text: string)}
  <div class="flex h-full items-center justify-center px-4 text-center text-[12px] text-muted">{text}</div>
{/snippet}

<div class="h-full min-h-0 bg-surface-1">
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
    {#if locks.length}
      <div class="shrink-0 border-b border-line bg-surface-2" data-testid="locks-panel">
        <button
          type="button"
          class="flex h-7 w-full items-center gap-2 px-3 text-left text-[12px] font-medium text-fg hover:bg-hover"
          aria-expanded={locksOpen}
          onclick={() => (locksOpen = !locksOpen)}
        >
          <Lock size={13} class="shrink-0 text-muted" aria-hidden="true" />{t('svn.locks.title')}
          <span class="font-normal text-muted tabular-nums">{locks.length}</span>
        </button>
        {#if locksOpen}
          <ul class="max-h-24 overflow-auto pb-1" aria-label={t('svn.locks.listLabel')}>
            {#each locks as l (l.path)}
              <li class="flex h-6 items-center gap-2 pl-6 pr-1.5 text-[12px]" data-lock-path={l.path}>
                <span class="min-w-0 truncate"><span class="text-fg">{baseName(l.path)}</span> <span class="text-muted">{dirName(l.path)}</span></span>
                <span class="ml-auto shrink-0 text-muted">{l.mine ? t('svn.locks.mine') : t('svn.locks.by', { owner: l.owner })}</span>
                {#if repoCaps(repo).locks}
                  <button
                    type="button"
                    class="h-5 shrink-0 rounded-[5px] px-2 text-[12px] font-medium text-accent hover:bg-hover disabled:opacity-50"
                    disabled={busy}
                    aria-label={t('svn.locks.unlockNamed', { path: l.path })}
                    onclick={() => void unlockFiles(repo, [l.path])}>{t('svn.locks.unlock')}</button
                  >
                {/if}
              </li>
            {/each}
          </ul>
          <p class="px-6 pb-1.5 text-[11px] text-muted">{t('svn.locks.hint')}</p>
        {/if}
      </div>
    {/if}
    {@render header()}
    {#if repoCaps(repo).virtualStaging}
      <!-- SVN has no index: the ticked files live only in this session. -->
      <p class="selection-hint shrink-0 border-b border-line bg-surface-2 px-3 py-1.5 text-[12px] leading-snug text-muted">
        {t('changes.svn.selectionHint')}
      </p>
    {/if}
    <div class="min-h-0 flex-1">
      {#if !status}
        {@render emptyNote(statusError ? t('changes.statusFailed') : t('common.loading'))}
      {:else if rows.length === 0}
        {@render emptyNote(t('changes.none'))}
      {:else}
        <FileList
          {repo}
          files={rowFiles}
          groupOf={(f) => rowMap.get(f.path)?.group ?? 'changes'}
          groupLabel={groupName}
          check={(f) => rowMap.get(f.path)?.check ?? 'off'}
          onGroupCheck={toggle}
          label={t('fileList.changes')}
          selected={sel?.path ?? null}
          onSelect={(f) => {
            const r = rowMap.get(f.path)
            pick({ path: f.path, staged: r ? partOf(r, false) : false })
          }}
          onPrimary={toggle}
          onOpen={openRow}
          primaryLabel={t(L.stage)}
          primaryDisabled={busy}
          flagged={problem}
          contextItems={rowMenu}
        />
      {/if}
    </div>
    <div class="h-[148px] shrink-0 border-t border-line">
      <CommitBox {repo} />
    </div>
  </div>
</div>
