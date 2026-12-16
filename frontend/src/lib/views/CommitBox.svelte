<script lang="ts">
  import { untrack } from 'svelte'
  import { api, errText, type RepoInfo } from '../api'
  import { isCurrent, refresh, releaseMutation, reserveMutation, runMutation, tabGeneration, ui } from '../state.svelte'
  import { confirm } from '../dialogs.svelte'
  import { toast } from '../toast.svelte'
  import { commitProblemPath, firstLineLength } from './changes-logic'
  import { errorCode, errorParams, t, tn } from '../i18n/index.svelte'
  import { repoCaps } from '../vcs-ui'
  import { withAuthRetry } from '../auth.svelte'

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
  const canCommit = $derived(message.trim() !== '' && (stagedCount > 0 || amend) && !mutation)

  $effect(() => {
    if ((noCommits || !canAmend) && amend) amend = false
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
      placeholder={t('commit.placeholder')}
      aria-label={t('commit.placeholder')}
      data-commit-message
      spellcheck="false"
      bind:value={message}
      onkeydown={key}
      disabled={busy}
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
    {#if canAmend}
      <label
        class="flex min-w-0 flex-1 items-center gap-1.5 text-[12px] {noCommits ? 'text-muted opacity-60' : 'text-fg'}"
        title={noCommits ? t('commit.noCommitsYet') : ''}
      >
        <input type="checkbox" class="accent-[var(--button-primary)]" checked={amend} disabled={noCommits || busy} onchange={toggleAmend} />
        <span class="truncate">{t('commit.amend')}</span>
      </label>
    {:else}
      <div class="flex-1"></div>
    {/if}
    <button
      type="button"
      class="h-7 shrink-0 rounded-[6px] bg-primary px-4 text-[13px] font-medium text-on-primary hover:bg-primary-hover disabled:cursor-not-allowed disabled:bg-surface-3 disabled:text-muted"
      disabled={!canCommit}
      onclick={commit}
      title="Ctrl+Enter">{busy ? t('commit.committing') : t('commit.commit')}</button
    >
  </div>
</div>
