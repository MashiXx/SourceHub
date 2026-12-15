<script lang="ts">
  import { untrack } from 'svelte'
  import { api, errText, type RepoInfo } from '../api'
  import { refresh, ui } from '../state.svelte'
  import { toast } from '../toast.svelte'
  import { firstLineLength } from './changes-logic'

  let { repo }: { repo: RepoInfo } = $props()

  const draftKey = $derived(`sh.commitDraft.${repo.id}`)
  let message = $state(untrack(() => sessionStorage.getItem(`sh.commitDraft.${repo.id}`) ?? ''))
  let amend = $state(false)
  let busy = $state(false)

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
  const stagedCount = $derived(status?.staged?.length ?? 0)
  const noCommits = $derived(!!status?.noCommits)
  const subjectLen = $derived(firstLineLength(message))
  const canCommit = $derived(message.trim() !== '' && (stagedCount > 0 || amend) && !busy)

  $effect(() => {
    if (noCommits && amend) amend = false
  })

  async function toggleAmend(e: Event) {
    amend = (e.currentTarget as HTMLInputElement).checked
    if (amend && message.trim() === '') {
      try {
        const m = await api.headMessage(repo.id)
        if (amend && message.trim() === '') message = m.replace(/\s+$/, '')
      } catch (err) {
        toast('error', 'Không đọc được nội dung commit trước', errText(err))
      }
    }
  }

  async function commit() {
    if (!canCommit) return
    busy = true
    try {
      await api.commit(repo.id, message, amend)
      message = ''
      amend = false
      toast('success', 'Đã commit')
    } catch (err) {
      toast('error', 'Commit thất bại', errText(err))
    } finally {
      busy = false
      refresh(repo.id)
    }
  }

  function key(e: KeyboardEvent) {
    if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
      e.preventDefault()
      commit()
    }
  }
</script>

<div class="flex h-full flex-col gap-2 bg-surface-0 p-2">
  <div class="relative min-h-0 flex-1">
    <textarea
      class="h-full w-full resize-none rounded-[6px] border border-line bg-surface-1 px-2.5 pb-5 pt-2 text-[13px] leading-[18px] text-fg outline-none placeholder:text-muted focus:border-accent"
      placeholder="Nội dung commit"
      spellcheck="false"
      bind:value={message}
      onkeydown={key}
      disabled={busy}
    ></textarea>
    {#if message}
      <span
        class="pointer-events-none absolute bottom-1.5 right-2.5 font-mono text-[11px] {subjectLen > 72
          ? 'text-modified'
          : 'text-muted'}"
        title="Độ dài dòng đầu">{subjectLen}</span
      >
    {/if}
  </div>
  <div class="flex h-7 shrink-0 items-center gap-2">
    <label
      class="flex min-w-0 flex-1 items-center gap-1.5 text-[12px] {noCommits ? 'text-muted opacity-60' : 'text-fg'}"
      title={noCommits ? 'Repo chưa có commit nào' : ''}
    >
      <input type="checkbox" class="accent-[var(--accent)]" checked={amend} disabled={noCommits || busy} onchange={toggleAmend} />
      <span class="truncate">Amend commit trước</span>
    </label>
    <button
      type="button"
      class="h-7 shrink-0 rounded-[6px] bg-accent px-4 text-[13px] font-medium text-white hover:brightness-110 disabled:cursor-not-allowed disabled:opacity-40 disabled:hover:brightness-100"
      disabled={!canCommit}
      onclick={commit}
      title="Ctrl+Enter">{busy ? 'Đang commit…' : 'Commit'}</button
    >
  </div>
</div>
