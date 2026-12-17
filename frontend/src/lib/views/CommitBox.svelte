<script lang="ts">
  import { untrack } from 'svelte'
  import { api, errText, type RepoInfo } from '../api'
  import { isCurrent, refresh, releaseMutation, reserveMutation, runMutation, tabGeneration, ui } from '../state.svelte'
  import { confirm } from '../dialogs.svelte'
  import { toast } from '../toast.svelte'
  import { commitProblemPath, firstLineLength } from './changes-logic'
  import { errorCode, errorParams, t, tn } from '../i18n/index.svelte'
  import { repoCaps } from '../vcs-ui'
  import { shortcutText } from '../commands'
  import { withAuthRetry } from '../auth.svelte'
  import { commitBoxMode, commitNeedsStaged, conflictCount, operationOf } from '../operation'
  import { continueOp, opLabel } from '../history-edit.svelte'
  import { commitReview } from '../commit-review.svelte'
  import CommitReview from '../components/CommitReview.svelte'
  import { ScanSearch } from '@lucide/svelte'

  let { repo }: { repo: RepoInfo } = $props()

  const draftKey = $derived(`sh.commitDraft.${repo.id}`)
  let message = $state(untrack(() => sessionStorage.getItem(`sh.commitDraft.${repo.id}`) ?? ''))
  let amend = $state(false)
  /** The repo's local mutation (commit, or a stage/discard/… that the commit must wait for). */
  const mutation = $derived(ui.mutation[repo.id])
  const busy = $derived(mutation === 'committing')

  // Reload the draft when the component is reused for a different repo.
  let lastRepo = untrack(() => repo.id)
  $effect(() => {
    if (repo.id === lastRepo) return
    lastRepo = repo.id
    message = sessionStorage.getItem(draftKey) ?? ''
    amend = false
  })

  $effect(() => {
    if (message) sessionStorage.setItem(draftKey, message)
    else sessionStorage.removeItem(draftKey)
  })

  const status = $derived(ui.status[repo.id])
  /** Amend is offered only where the VCS supports it (not SVN). */
  const canAmend = $derived(repoCaps(repo).amend)
  const stagedCount = $derived(status?.staged?.length ?? 0)
  const noCommits = $derived(!!status?.noCommits)
  const subjectLen = $derived(firstLineLength(message))
  /** A stopped merge/rebase/cherry-pick/revert changes what the box does (see operation.ts). */
  const mode = $derived(commitBoxMode(status))
  const op = $derived(operationOf(status))
  const opName = $derived(op ? opLabel(op) : '')
  const conflicts = $derived(conflictCount(status))
  /** Continue (keep git's default message) instead of Commit: rebase, or an empty message. */
  const continues = $derived(mode === 'continue' || (mode === 'commit-or-continue' && message.trim() === ''))
  const canContinue = $derived(continues && conflicts === 0 && !mutation)
  // During a merge a commit concludes it, so nothing staged is fine (e.g. "keep ours"); a
  // cherry-pick / revert commit with nothing staged would be empty: Skip is the way then.
  const emptyPick = $derived(commitNeedsStaged(status) && stagedCount === 0)
  const canCommit = $derived(
    !continues && message.trim() !== '' && !mutation && (mode === 'normal' ? stagedCount > 0 || amend : conflicts === 0 && !emptyPick),
  )

  $effect(() => {
    if ((noCommits || !canAmend || mode !== 'normal') && amend) amend = false
  })

  async function toggleAmend(e: Event) {
    amend = (e.currentTarget as HTMLInputElement).checked
    if (amend && message.trim() === '') {
      try {
        const m = await api.headMessage(repo.id)
        if (amend && message.trim() === '') message = m.replace(/\s+$/, '')
      } catch (err) {
        toast('error', t('commit.headFailed'), errText(err))
      }
    }
  }

  async function commit() {
    if (continues) {
      if (canContinue) await continueOp(repo)
      return
    }
    if (!canCommit) return
    const id = repo.id
    const gen = tabGeneration(id)
    const key = draftKey
    // The repo's one mutation slot: stage/unstage/discard (any entry point) wait until the
    // commit and its status refresh are done (the backend would block meanwhile).
    const r = reserveMutation(id, 'committing')
    if (!r) return
    ui.commitProblem[id] = undefined
    const msg = message
    const am = amend && canAmend
    /** svn_commit_needs_children: unselected rows the selection can't be committed without. */
    let needs: { path: string; children: string[] } | null = null
    try {
      // SVN commits talk to the server: a sign-in prompt may appear, then the commit is retried once.
      await withAuthRetry(id, () => api.commit(id, msg, am))
      // The committed draft is gone even if the tab was closed/reopened meanwhile.
      if (sessionStorage.getItem(key) === msg) sessionStorage.removeItem(key)
      if (!isCurrent(id, gen)) return // stale instance: no toast, no state updates
      if (repo.id === id) {
        message = ''
        amend = false
      }
      toast('success', t('commit.done'))
    } catch (err) {
      if (!isCurrent(id, gen)) return
      const emsg = errText(err)
      toast('error', t('commit.failed'), emsg)
      // A folder that can't be committed safely: point at its row so the user can unmark it.
      const bad = commitProblemPath(errorCode(emsg), errorParams(emsg), ui.status[id]?.staged ?? [])
      if (bad) ui.commitProblem[id] = bad
      if (errorCode(emsg) === 'svn_commit_needs_children') {
        const p = errorParams(emsg)
        const children = Array.isArray(p.children) ? p.children.map(String) : []
        if (children.length) needs = { path: String(p.path ?? ''), children }
      }
    } finally {
      try {
        if (isCurrent(id, gen)) await refresh(id)
      } finally {
        releaseMutation(r)
      }
    }
    if (needs && isCurrent(id, gen)) await offerChildren(id, gen, needs)
  }

  /**
   * SVN refused to commit exactly the selection: offer to also mark the rows it needs
   * (listed in full), then the user reviews and commits again. Nothing was committed.
   */
  async function offerChildren(id: string, gen: number | undefined, needs: { path: string; children: string[] }) {
    const n = needs.children.length
    const ok = await confirm({
      title: t('commit.needsChildrenTitle'),
      message: t('commit.needsChildrenMessage', { path: needs.path, count: n }),
      okLabel: tn('commit.selectChildren', n),
      items: needs.children,
    })
    if (!ok || !isCurrent(id, gen)) return
    let staged = false
    await runMutation(id, 'staging', async () => {
      try {
        await api.stage(id, needs.children)
        staged = true
      } catch (e) {
        if (isCurrent(id, gen)) toast('error', t('changes.svn.stageFailed'), errText(e))
      }
    })
    if (staged && isCurrent(id, gen)) toast('info', tn('commit.childrenSelected', n))
  }

  // Pre-commit review: lists exactly what commit() will commit (the staged / "Will commit" rows).
  // Generation of the status snapshot: the review reloads its diffs whenever the index may have changed.
  const statusGens = new WeakMap<object, number>()
  let nextStatusGen = 0
  const statusGen = $derived.by(() => {
    const s = status
    if (!s) return 0
    let g = statusGens.get(s)
    if (g === undefined) statusGens.set(s, (g = ++nextStatusGen))
    return g
  })
  const reviewing = $derived(commitReview.repoId === repo.id)
  const canReview = $derived(!continues && mode !== 'continue' && !mutation && (stagedCount > 0 || amend))
  $effect(() => {
    // The review closes when it can no longer be offered (commit started, mode changed, repo reused).
    if (reviewing && !canReview) commitReview.repoId = null
  })
  $effect(() => () => {
    if (untrack(() => commitReview.repoId) === repo.id) commitReview.repoId = null
  })
  /** Commit from the review dialog: the same commit() as the commit box's own button. */
  function commitFromReview() {
    commitReview.repoId = null
    void commit()
  }

  function key(e: KeyboardEvent) {
    if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
      e.preventDefault()
      commit()
    }
  }
</script>

<div class="flex h-full flex-col gap-2 bg-surface-2 p-2">
  <div class="relative min-h-0 flex-1">
    <textarea
      class="h-full w-full resize-none rounded-[6px] border border-line bg-surface-1 px-2.5 pb-5 pt-2 text-[13px] leading-[18px] text-fg shadow-[inset_0_-1px_0_var(--border-strong)] placeholder:text-muted focus:shadow-none"
      placeholder={mode === 'continue' ? t('commit.rebasePlaceholder') : mode === 'commit-or-continue' ? t('commit.opPlaceholder', { op: opName }) : t('commit.placeholder')}
      aria-label={t('commit.placeholder')}
      data-commit-message
      spellcheck="false"
      bind:value={message}
      onkeydown={key}
      disabled={busy || mode === 'continue'}
    ></textarea>
    {#if message}
      <span
        class="pointer-events-none absolute bottom-1.5 right-2.5 font-mono text-[12px] {subjectLen > 72
          ? 'text-modified'
          : 'text-muted'}"
        title={t('commit.subjectLength')}>{subjectLen}</span
      >
    {/if}
  </div>
  <div class="flex h-7 shrink-0 items-center gap-2">
    {#if canAmend && mode === 'normal'}
      <label
        class="flex min-w-0 flex-1 items-center gap-1.5 text-[12px] {noCommits ? 'text-muted opacity-60' : 'text-fg'}"
        title={noCommits ? t('commit.noCommitsYet') : ''}
      >
        <input type="checkbox" class="accent-[var(--button-primary)]" checked={amend} disabled={noCommits || busy} onchange={toggleAmend} />
        <span class="truncate">{t('commit.amend')}</span>
      </label>
    {:else if !continues && emptyPick && conflicts === 0}
      <span class="min-w-0 flex-1 truncate text-[12px] text-muted" role="status" title={t('commit.emptyPickTip', { op: opName })}>{t('commit.emptyPick')}</span>
    {:else}
      <div class="flex-1"></div>
    {/if}
    <button
      type="button"
      class="flex h-7 shrink-0 items-center gap-1.5 rounded-[6px] border border-line bg-surface-1 px-2.5 text-[13px] text-fg hover:bg-hover disabled:cursor-not-allowed disabled:opacity-50"
      disabled={!canReview}
      onclick={() => (commitReview.repoId = repo.id)}
      title={t('review.buttonTip')}
      data-commit-review-btn><ScanSearch size={14} aria-hidden="true" />{t('review.button')}</button
    >
    <button
      type="button"
      class="h-7 shrink-0 rounded-[6px] bg-primary px-4 text-[13px] font-medium text-on-primary hover:bg-primary-hover disabled:cursor-not-allowed disabled:bg-surface-3 disabled:text-muted"
      disabled={continues ? !canContinue : !canCommit}
      onclick={commit}
      title={continues && conflicts > 0 ? t('op.continueTip') : !continues && emptyPick && conflicts === 0 ? t('commit.emptyPickTip', { op: opName }) : shortcutText('Ctrl+Enter')}
      >{busy
        ? t('commit.committing')
        : continues
          ? t('commit.continueOp', { op: opName })
          : mode === 'normal'
            ? stagedCount > 0
              ? tn('commit.commitN', stagedCount)
              : t('commit.commit')
            : t('commit.commitOp', { op: opName })}</button
    >
  </div>
</div>

{#if reviewing}
  <CommitReview
    {repo}
    files={status?.staged ?? []}
    {message}
    {amend}
    amendHash={amend ? (status?.headShort || null) : null}
    {canCommit}
    generation={statusGen}
    stale={!!ui.statusStale[repo.id] || !!ui.statusError[repo.id]}
    onCommit={commitFromReview}
    onclose={() => (commitReview.repoId = null)}
  />
{/if}
