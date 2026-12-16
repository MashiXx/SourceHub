<script lang="ts">
  import { untrack } from 'svelte'
  import SplitPane from '../components/SplitPane.svelte'
  import FileList from '../components/FileList.svelte'
  import DiffView, { type LineStaging } from '../components/DiffView.svelte'
  import type { LineAction } from '../components/line-select'
  import DiffError from '../components/DiffError.svelte'
  import CommitBox from './CommitBox.svelte'
  import { api, errText, type FileChange, type FileDiff, type RepoInfo } from '../api'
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
  import { imageKeyFor, reuseImages } from '../image-cache'
  import { discardPaths, nextSelection, pathSummary, revalidateDiscard } from './changes-logic'
  import { saveSelection, savedSelection } from './changes-store'
  import { errorCode, errorParams, t, tn, translateError } from '../i18n/index.svelte'
  import { EyeOff, Lock, LoaderCircle, TriangleAlert } from '@lucide/svelte'
  import { repoCaps, resolvablePaths, vcsLabels } from '../vcs-ui'
  import { openConflict } from '../merge-editor.svelte'
  import { fileOpsItems } from '../file-ops.svelte'
  import { unlockFiles } from '../svn-ops.svelte'
  import { baseName, dirName } from '../format'
  import { orderByChangelist } from '../svn-ops-logic'
  import { changesJump } from '../file-views.svelte'

  let { repo }: { repo: RepoInfo } = $props()

  type Sel = { path: string; staged: boolean }

  const status = $derived(ui.status[repo.id])
  /** "Stage"/"Unstage" vs "Mark for commit"/"Unmark" (SVN's virtual staging). */
  const L = $derived(vcsLabels(repo))
  const unstaged = $derived(status?.unstaged ?? [])
  const staged = $derived(status?.staged ?? [])
  /** SVN: unstaged files ordered by changelist, so the list can show one header per changelist. */
  const unstagedShown = $derived(repoCaps(repo).changelists ? orderByChangelist(unstaged) : unstaged)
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
  let sel = $state<Sel | null>(savedSelection(untrack(() => repo.id)))
  $effect(() => saveSelection(repo.id, sel))
  let diff = $state<FileDiff | null>(null)
  let diffLoading = $state(false)
  /** Diff load failure of the selected file (persistent inline panel with Retry). */
  let diffError = $state<{ key: string; error: string } | null>(null)
  /** Bumped by Retry to reload the diff. */
  let diffRetry = $state(0)
  /** The repo's running local mutation (shared with menus/shortcuts; see mutation.ts). */
  const mutation = $derived(ui.mutation[repo.id])
  const busy = $derived(!!mutation)

  // A request from another view (the project explorer): select a file, maybe start its discard.
  $effect(() => {
    const j = changesJump[repo.id]
    if (!j || !status) return
    untrack(() => {
      delete changesJump[repo.id]
      sel = { path: j.path, staged: j.staged }
      if (j.discard?.length) {
        const want = new Set(j.discard)
        const fs = unstaged.filter((f) => want.has(f.path))
        if (fs.length) void discard(fs)
      }
    })
  })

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
    void diffRetry
    const my = ++seq
    if (!s) {
      diff = null
      diffError = null
      diffLoading = false
      return
    }
    const f = (s.staged ? staged : unstaged).find((x) => x.path === s.path)
    if (!f) {
      diffLoading = false
      return
    }
    const key = `${s.staged}:${f.path}`
    // An error panel for another file goes away; for this file it stays while retrying.
    if (untrack(() => diffError?.key) !== key) diffError = null
    diffLoading = true
    // A status refresh of the same image file: tell the backend which images we hold so it does not resend them.
    const knownKey = untrack(() => imageKeyFor(diff, f.path))
    api
      .fileDiff(repo.id, { path: f.path, oldPath: f.oldPath || undefined, staged: s.staged, knownImageKey: knownKey })
      .then((d0) => {
        if (my !== seq) return
        const d = reuseImages(d0, untrack(() => diff))
        diffError = null
        // Keep the same object when nothing changed so the editor (and its scroll) is not rebuilt.
        const cur = untrack(() => diff)
        if (cur && cur.path === d.path && cur.old === d.old && cur.new === d.new && cur.binary === d.binary && cur.tooLarge === d.tooLarge && cur.oldImage === d.oldImage && cur.newImage === d.newImage)
          return
        diff = d
      })
      .catch((e) => {
        if (my !== seq) return
        // Keep the selection; show the failure in place of the diff (with Retry), not "Select a file".
        diff = null
        diffError = { key, error: errText(e) }
      })
      .finally(() => {
        if (my === seq) diffLoading = false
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
    if (p) untrack(() => (sel = { path: p, staged: true }))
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
        if (e.key === 'Escape') void api.fingerprintsCancel(token).catch(() => {})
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

  /**
   * Hunk/line staging of the selected file's diff (Git only). Unstaged diff: stage + discard
   * (discard only while the status is known to be fresh); staged diff: unstage. Not for
   * conflicted or type-changed files. The backend refuses (content_changed) if the side being
   * rewritten no longer holds what this diff showed.
   */
  const lineStaging = $derived.by((): LineStaging | null => {
    const s = sel
    if (!s || !repoCaps(repo).lineStaging) return null
    const f = (s.staged ? staged : unstaged).find((x) => x.path === s.path)
    if (!f || f.kind === 'conflicted' || f.kind === 'typechange') return null
    // `actions` stays stable per file (a change rebuilds the diff editors); `unsure` flips on every
    // status reload, so it only disables discard.
    const actions: LineAction[] = s.staged ? ['unstage'] : ['stage', 'discard']
    const disabled: LineAction[] = !s.staged && unsure ? ['discard'] : []
    return { repoId: repo.id, actions, disabled, busy, apply: applyLines }
  })

  async function applyLines(r: { action: LineAction; content: string; diff: FileDiff; count: number }) {
    const id = repo.id
    const gen = tabGeneration(id)
    const path = r.diff.path
    if (r.action === 'discard') {
      if (unsure) return
      const ok = await confirm({
        title: t('changes.discardLinesTitle'),
        message: tn('changes.discardLinesMessage', r.count, { path }),
        okLabel: t('changes.discardLinesOk'),
        danger: true,
      })
      if (!ok || !isCurrent(id, gen)) return
    }
    // The side being rewritten must still hold exactly what the diff showed.
    const title = r.action === 'stage' ? t(L.stageFailed) : r.action === 'unstage' ? t(L.unstageFailed) : t('changes.discardFailed')
    await run('lines', title, () =>
      r.action === 'discard'
        ? api.discardLines(id, path, r.diff.new ?? '', r.content)
        : api.stageLines(id, path, r.action === 'stage' ? (r.diff.old ?? '') : (r.diff.new ?? ''), r.content),
    )
  }

  // Discard is offered only while the shown status is known to be fresh; nothing while busy.
  const unstagedMenu = (fs: FileChange[]) => [
    ...mergeItems(fs),
    ...(busy ? [] : [{ label: t(L.stage), run: () => stage(fs) }]),
    ...(busy ? [] : resolveItems(fs)),
    ...(busy ? [] : fileOpsItems(repo, fs)),
    ...(unsure || busy ? [] : [{ label: t('changes.discardMenu'), danger: true, run: () => discard(fs) }]),
  ]
  const stagedMenu = (fs: FileChange[]) => [
    ...(busy ? [] : [{ label: t(L.unstage), run: () => unstage(fs) }, ...resolveItems(fs), ...fileOpsItems(repo, fs)]),
  ]
</script>

{#snippet header(title: string, n: number, action: string, onclick: () => void, showWatch = false)}
  <div class="panel-head pl-3 pr-1.5">
    <span class="section-header min-w-0 flex-1 truncate text-fg">{title} <span class="font-normal text-muted tabular-nums">{n}</span></span>
    {#if showWatch && mutation}
      <!-- One per-repo busy state (stage/unstage/discard/commit/…): every entry point waits for it. -->
      <span class="flex shrink-0 items-center gap-1 text-[12px] text-muted" role="status" data-mutation={mutation}>
        <LoaderCircle size={12} class="animate-spin motion-reduce:animate-none" aria-hidden="true" />{mutationLabel(repo.id, mutation)}
      </span>
    {/if}
    {#if showWatch && watchIssue}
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
    <button
      type="button"
      class="h-[22px] shrink-0 rounded-[6px] px-2 text-[12px] font-medium text-accent hover:bg-hover disabled:pointer-events-none disabled:text-muted disabled:opacity-60"
      disabled={n === 0 || busy}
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
                      {repo}
                      files={unstagedShown}
                      groups={repoCaps(repo).changelists}
                      onGroup={stage}
                      label={t(L.unstagedList)}
                      selected={sel && !sel.staged ? sel.path : null}
                      onSelect={(f) => (sel = { path: f.path, staged: false })}
                      onPrimary={stage}
                      onOpen={openRow}
                      primaryLabel={t(L.stage)}
                      primaryDisabled={busy}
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
                  <p class="selection-hint shrink-0 border-b border-line bg-surface-2 px-3 py-1.5 text-[12px] leading-snug text-muted">
                    {t('changes.svn.selectionHint')}
                  </p>
                {/if}
                <div class="min-h-0 flex-1">
                  {#if status && staged.length === 0}
                    {@render emptyNote(t(L.noStaged))}
                  {:else}
                    <FileList
                      {repo}
                      files={staged}
                      label={t(L.stagedList)}
                      selected={sel && sel.staged ? sel.path : null}
                      onSelect={(f) => (sel = { path: f.path, staged: true })}
                      onPrimary={unstage}
                      primaryLabel={t(L.unstage)}
                      primaryDisabled={busy}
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
      {#if diffError && sel}
        <DiffError path={sel.path} error={diffError.error} retrying={diffLoading} onretry={() => diffRetry++} />
      {:else}
        <DiffView {diff} loading={diffLoading} lines={lineStaging} />
      {/if}
    {/snippet}
  </SplitPane>
</div>
