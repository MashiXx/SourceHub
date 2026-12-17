<script lang="ts">
  // The diff of the file selected in the changes list (its own dock panel): loads the diff of the
  // shared per-repo selection and applies hunk/line staging. The list (LocalChanges) owns the
  // selection, the menus and discard of whole files.
  import { untrack } from 'svelte'
  import DiffView, { type LineStaging } from '../components/DiffView.svelte'
  import type { LineAction } from '../components/line-select'
  import DiffError from '../components/DiffError.svelte'
  import { api, errText, type FileDiff, type RepoInfo } from '../api'
  import { isCurrent, runMutation, statusUnsure, tabGeneration, ui } from '../state.svelte'
  import type { MutationKind } from '../mutation'
  import { confirm } from '../dialogs.svelte'
  import { toast } from '../toast.svelte'
  import { imageKeyFor, reuseImages } from '../image-cache'
  import { savedSelection } from './changes-store.svelte'
  import { t, tn } from '../i18n/index.svelte'
  import { repoCaps, repoKind, vcsLabels } from '../vcs-ui'
  import { openConflict, takeSide } from '../merge-editor.svelte'

  let { repo }: { repo: RepoInfo } = $props()

  const status = $derived(ui.status[repo.id])
  const L = $derived(vcsLabels(repo))
  const unstaged = $derived(status?.unstaged ?? [])
  const staged = $derived(status?.staged ?? [])
  /** Freshness unknown (reload pending, failed or not loaded): discard is off. */
  const unsure = $derived(statusUnsure(repo.id))
  const sel = $derived(savedSelection(repo.id))
  const mutation = $derived(ui.mutation[repo.id])
  const busy = $derived(!!mutation || !!ui.ops[repo.id])

  let diff = $state<FileDiff | null>(null)
  let diffLoading = $state(false)
  /** Diff load failure of the selected file (persistent inline panel with Retry). */
  let diffError = $state<{ key: string; error: string } | null>(null)
  /** Bumped by Retry to reload the diff. */
  let diffRetry = $state(0)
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

  /** Runs a local mutation under the repo's single reservation; failures of a still-current tab are shown. */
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

  /** The selected row, when it is an unstaged conflicted file: shows the quick-action bar. */
  const conflicted = $derived.by(() => {
    const s = sel
    if (!s || s.staged) return null
    const f = unstaged.find((x) => x.path === s.path)
    return f?.kind === 'conflicted' ? f.path : null
  })
  const isSvn = $derived(repoKind(repo) === 'svn')
  const canMerge3 = $derived(repoCaps(repo).conflicts3)

  async function take(path: string, side: 'ours' | 'theirs') {
    const id = repo.id
    const gen = tabGeneration(id)
    let sides
    try {
      sides = await api.conflictSides(id, path)
    } catch (e) {
      if (isCurrent(id, gen)) toast('error', t('merge.err.resolve', { path }), errText(e))
      return
    }
    if (!isCurrent(id, gen)) return
    const label = t(isSvn ? (side === 'ours' ? 'merge.role.mine' : 'merge.role.repository') : side === 'ours' ? 'merge.role.current' : 'merge.role.incoming')
    // A side without the file deletes it: same wording as the merge editor.
    const deletes = side === 'ours' ? !sides.hasOurs : !sides.hasTheirs
    const ok = await confirm({
      title: t(deletes ? 'merge.deleteTitle' : 'merge.useSideTitle'),
      message: t(deletes ? 'merge.deleteMessage' : 'merge.useSideMessage', { path, side: label }),
      okLabel: t(deletes ? 'merge.deleteOk' : 'merge.useSideOk'),
      danger: deletes,
    })
    if (!ok || !isCurrent(id, gen)) return
    const done = await run('resolving', t('merge.err.resolve', { path }), () => takeSide(repo, path, side, sides))
    if (done && isCurrent(id, gen)) toast('success', t('merge.resolved', { path }))
  }

  /** SVN: svn resolve. Git: staging the file marks it resolved. */
  async function markResolved(path: string) {
    const id = repo.id
    const gen = tabGeneration(id)
    const done = isSvn
      ? await run('resolving', t('changes.resolveFailed'), () => api.resolve(id, [path]))
      : await run('staging', t(L.stageFailed), () => api.stage(id, [path]))
    if (done && isCurrent(id, gen)) toast('success', tn('changes.resolved', 1))
  }

  const barBtn =
    'inline-flex h-6 shrink-0 items-center rounded-[6px] border border-line bg-surface-1 px-2 text-[12px] font-medium text-fg hover:bg-hover disabled:cursor-not-allowed disabled:opacity-50 focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-[var(--focus-ring)]'
</script>

<div class="flex h-full min-h-0 w-full flex-col">
{#if conflicted}
  <div role="toolbar" aria-label={t('conflict.bar')} class="flex shrink-0 flex-wrap items-center gap-1.5 border-b border-line bg-surface-2 px-2 py-1">
    {#if canMerge3}
      <button type="button" class={barBtn} onclick={() => void openConflict(repo, conflicted)}>{t('conflict.openEditor')}</button>
    {/if}
    {#if canMerge3}
      <button type="button" class={barBtn} disabled={busy} onclick={() => void take(conflicted, 'ours')}>{t(isSvn ? 'conflict.takeMine' : 'conflict.takeOurs')}</button>
      <button type="button" class={barBtn} disabled={busy} onclick={() => void take(conflicted, 'theirs')}>{t(isSvn ? 'conflict.takeRepository' : 'conflict.takeTheirs')}</button>
    {/if}
    <button type="button" class={barBtn} disabled={busy} onclick={() => void markResolved(conflicted)}>{t('conflict.markResolved')}</button>
  </div>
{/if}
<div class="min-h-0 flex-1">
  {#if diffError && sel}
    <DiffError path={sel.path} error={diffError.error} retrying={diffLoading} onretry={() => diffRetry++} />
  {:else}
    <DiffView {diff} loading={diffLoading} lines={lineStaging} />
  {/if}
</div>
</div>
