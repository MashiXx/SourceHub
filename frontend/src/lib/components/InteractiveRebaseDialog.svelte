<script lang="ts">
  // Interactive rebase: the commits after the chosen one as a reorderable list (drag the grip, or
  // Alt+↑/↓ on it), an action per row, and a message editor for reword / squash. The rules live
  // in interactive-rebase-logic.ts; running it (and a stop on conflicts) in history-edit.svelte.ts.
  import { tick, untrack } from 'svelte'
  import { ChevronDown, ChevronUp, GripVertical } from '@lucide/svelte'
  import type { RepoInfo } from '../api'
  import { dialogT, fadeT } from '../motion'
  import { focusTrap } from '../a11y/focus-trap'
  import { shortcutKeys } from '../commands'
  import { t, tn } from '../i18n/index.svelte'
  import { currentBranchLabel, startInteractiveRebase, type RebaseDialogRequest } from '../history-edit.svelte'
  import {
    REBASE_ACTIONS,
    isNoop,
    moveRow,
    needsMessage,
    problem,
    rowsFromTodo,
    setAction,
    toItems,
    type RebaseAction,
    type RebaseRow,
  } from '../interactive-rebase-logic'

  let { repo, request, onclose }: { repo: RepoInfo; request: RebaseDialogRequest; onclose: () => void } = $props()

  // The dialog is re-created ({#key}) for every request, so the list is read once.
  const items0 = untrack(() => request.items)
  const originalOrder = items0.map((i) => i.hash)
  let rows = $state<RebaseRow[]>(rowsFromTodo(items0))
  let dragFrom = $state<number | null>(null)
  let dragOver = $state<number | null>(null)
  let live = $state('')
  let listEl = $state<HTMLElement>()

  const branch = $derived(currentBranchLabel(repo.id))
  const keys = `${shortcutKeys('Alt+↑').join('+')} / ${shortcutKeys('Alt+↓').join('+')}`
  const issue = $derived(problem(rows))
  const noop = $derived(isNoop(rows, originalOrder))
  const hasEdit = $derived(rows.some((r) => r.action === 'edit'))
  const short = (h: string) => h.slice(0, 7)
  const issueText = $derived(issue ? t(`rebase.problem.${issue.kind}`, { n: issue.index + 1 }) : '')

  async function move(from: number, to: number, focusGrip = false) {
    const next = moveRow(rows, from, to)
    if (next === rows) return
    const r = rows[from]
    rows = next
    live = t('rebase.moved', { hash: short(r.hash), pos: next.indexOf(r) + 1, count: next.length })
    if (focusGrip) {
      await tick()
      listEl?.querySelector<HTMLElement>(`[data-grip="${r.hash}"]`)?.focus()
    }
  }

  function gripKey(e: KeyboardEvent, i: number) {
    if (!e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return
    if (e.key === 'ArrowUp' || e.key === 'ArrowDown') {
      e.preventDefault()
      e.stopPropagation()
      void move(i, i + (e.key === 'ArrowUp' ? -1 : 1), true)
    }
  }

  function dragStart(e: DragEvent, i: number) {
    dragFrom = i
    if (e.dataTransfer) {
      e.dataTransfer.effectAllowed = 'move'
      e.dataTransfer.setData('text/plain', rows[i].hash) // Firefox needs data to start a drag
      const li = (e.currentTarget as HTMLElement).closest('li')
      if (li) e.dataTransfer.setDragImage(li, 12, 12)
    }
  }
  function dragEnd() {
    dragFrom = null
    dragOver = null
  }
  function dropOn(e: DragEvent, i: number) {
    e.preventDefault()
    const from = dragFrom
    dragEnd()
    if (from !== null) void move(from, i, true)
  }

  function setRowAction(i: number, a: RebaseAction) {
    rows = setAction(rows, i, a)
  }
  function setMessage(i: number, message: string) {
    rows = rows.map((r, j) => (j === i ? { ...r, message } : r))
  }

  function submit(e: SubmitEvent) {
    e.preventDefault()
    if (issue || noop) return
    // Read everything first: closing unmounts this component. Conflicts / an `edit` stop are
    // reported by toasts and the operation banner.
    const r = repo
    const base = request.base
    const items = toItems(rows)
    onclose()
    void startInteractiveRebase(r, base, items)
  }

  function key(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.preventDefault()
      e.stopPropagation()
      onclose()
    }
  }
</script>

<div class="fixed inset-0 z-50 grid place-items-center bg-scrim" in:fadeT|global>
  <div
    in:dialogT|global
    class="flex max-h-[88vh] w-[720px] max-w-[94vw] flex-col rounded-xl border border-line bg-raised p-5 shadow-dialog"
    role="dialog"
    tabindex="-1"
    aria-modal="true"
    aria-labelledby="sh-rebase-title"
    onkeydown={key}
    use:focusTrap
  >
    <h2 id="sh-rebase-title" class="text-[15px] font-semibold">{t('rebase.title')}</h2>
    <p class="mt-1.5 text-[13px] break-words text-muted">{tn('rebase.intro', rows.length, { base: short(request.base), branch, keys })}</p>

    <form class="mt-3 flex min-h-0 flex-1 flex-col gap-3" onsubmit={submit}>
      <ul bind:this={listEl} class="min-h-0 flex-1 overflow-auto rounded-md border border-line" aria-label={t('rebase.list')}>
        {#each rows as r, i (r.hash)}
          <li
            class="row flex flex-col gap-1.5 border-b border-line px-2 py-1.5 last:border-b-0"
            class:dropping={dragOver === i && dragFrom !== null && dragFrom !== i}
            class:dragging={dragFrom === i}
            class:dropped={r.action === 'drop'}
            data-hash={r.hash}
            ondragover={(e) => {
              if (dragFrom === null) return
              e.preventDefault()
              dragOver = i
            }}
            ondrop={(e) => dropOn(e, i)}
          >
            <div class="flex items-center gap-2">
              <button
                type="button"
                class="grip"
                draggable="true"
                data-grip={r.hash}
                data-autofocus={i === 0 || undefined}
                aria-label={t('rebase.row', { hash: short(r.hash), subject: r.subject })}
                aria-keyshortcuts="Alt+ArrowUp Alt+ArrowDown"
                title={t('rebase.grip', { keys })}
                ondragstart={(e) => dragStart(e, i)}
                ondragend={dragEnd}
                onkeydown={(e) => gripKey(e, i)}
              >
                <GripVertical size={16} aria-hidden="true" />
              </button>
              <button type="button" class="mv" aria-label="{t('rebase.moveUp')}: {short(r.hash)}" disabled={i === 0} onclick={() => move(i, i - 1, true)}>
                <ChevronUp size={14} aria-hidden="true" />
              </button>
              <button type="button" class="mv" aria-label="{t('rebase.moveDown')}: {short(r.hash)}" disabled={i === rows.length - 1} onclick={() => move(i, i + 1, true)}>
                <ChevronDown size={14} aria-hidden="true" />
              </button>
              <select
                class="field w-[210px] shrink-0"
                aria-label={t('rebase.action', { hash: short(r.hash) })}
                value={r.action}
                onchange={(e) => setRowAction(i, e.currentTarget.value as RebaseAction)}
              >
                {#each REBASE_ACTIONS as a (a)}<option value={a}>{t(`rebase.action.${a}`)}</option>{/each}
              </select>
              <span class="shrink-0 font-mono text-[12px] text-muted">{short(r.hash)}</span>
              <span class="min-w-0 flex-1 truncate text-[13px]" class:line-through={r.action === 'drop'} title={r.subject}>{r.subject}</span>
            </div>
            {#if needsMessage(r.action)}
              <textarea
                class="msg"
                rows={r.action === 'reword' ? 4 : 2}
                spellcheck="false"
                aria-label={r.action === 'reword' ? t('rebase.message', { hash: short(r.hash) }) : t('rebase.squashMessage')}
                aria-invalid={issue?.kind === 'emptyMessage' && issue.index === i ? 'true' : undefined}
                placeholder={r.action === 'squash' ? t('rebase.squashMessage') : ''}
                value={r.message}
                oninput={(e) => setMessage(i, e.currentTarget.value)}
              ></textarea>
            {/if}
          </li>
        {/each}
      </ul>
      <div class="sr-only" aria-live="polite">{live}</div>

      {#if issueText}
        <div class="rounded-md border border-deleted/40 bg-deleted/10 px-3 py-2 text-[12px] text-fg" role="alert">{issueText}</div>
      {:else if noop}
        <div class="text-[12px] text-muted">{t('rebase.noop')}</div>
      {/if}
      {#if hasEdit}<div class="text-[12px] text-muted">{t('rebase.hint.edit')}</div>{/if}
      <div class="text-[12px] text-muted">{t('rebase.hint.dirty')}</div>

      <div class="flex items-center justify-end gap-2">
        <button type="button" class="btn-secondary" onclick={onclose}>{t('common.cancel')}</button>
        <button type="submit" class="btn-primary" disabled={!!issue || noop}>{t('rebase.start')}</button>
      </div>
    </form>
  </div>
</div>

<style>
  .row.dropping {
    box-shadow: inset 0 2px 0 var(--accent);
  }
  .row.dragging {
    opacity: 0.5;
  }
  .row.dropped {
    background: var(--deleted-bg);
  }
  .grip,
  .mv {
    display: grid;
    place-items: center;
    border-radius: 4px;
    color: var(--text-muted);
  }
  .grip {
    width: 22px;
    height: 26px;
    cursor: grab;
  }
  .mv {
    width: 22px;
    height: 22px;
  }
  .grip:hover,
  .mv:hover:not(:disabled) {
    background: var(--hover);
    color: var(--text);
  }
  .mv:disabled {
    opacity: 0.35;
    cursor: not-allowed;
  }
  .grip:focus-visible,
  .mv:focus-visible {
    outline: 2px solid var(--focus-ring);
    outline-offset: 1px;
  }
  .field {
    height: 28px;
    padding: 0 8px;
    border: 1px solid var(--border-strong);
    border-radius: 6px;
    background: var(--surface-1);
    color: var(--text);
    font-size: 12px;
  }
  .field:focus-visible {
    outline: 2px solid var(--focus-ring);
    outline-offset: 1px;
  }
  .msg {
    margin-left: 28px;
    padding: 6px 8px;
    border: 1px solid var(--border-strong);
    border-radius: 6px;
    background: var(--surface-1);
    color: var(--text);
    font-family: var(--font-mono, monospace);
    font-size: 12px;
    resize: vertical;
  }
  .msg:focus-visible {
    outline: 2px solid var(--focus-ring);
    outline-offset: 1px;
  }
  .msg[aria-invalid='true'] {
    border-color: var(--deleted);
  }
  .btn-secondary {
    height: 32px;
    padding: 0 12px;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--surface-2);
    font-weight: 500;
  }
  .btn-secondary:hover:not(:disabled) {
    background: var(--hover);
  }
  .btn-primary {
    height: 32px;
    padding: 0 16px;
    border-radius: 6px;
    background: var(--button-primary);
    color: var(--button-primary-text);
    font-weight: 500;
  }
  .btn-primary:hover:not(:disabled) {
    background: var(--button-primary-hover);
  }
  .btn-primary:disabled {
    cursor: not-allowed;
    background: var(--surface-3);
    color: var(--text-muted);
  }
</style>
