<script lang="ts">
  // Bottom status bar of the active repo: the running remote operation (or the last one's outcome) on
  // the left, the branch / revision on the right. Replaces the progress row that used to push the dock
  // down while an operation ran.
  import { ArrowDown, ArrowUp, CircleAlert, CircleCheck, CircleSlash, GitBranch, LoaderCircle, Lock, LockOpen, X } from '@lucide/svelte'
  import { errText, type RepoInfo } from '../api'
  import { cancelOp, mutationLabel, opName, setConsoleOpen, ui } from '../state.svelte'
  import { lastProgress } from '../ops'
  import { toast } from '../toast.svelte'
  import { t, tn } from '../i18n/index.svelte'
  import { repoCaps, repoKind, vcsLabels } from '../vcs-ui'
  import { relativeTime } from '../format'
  import { command, shortcutText } from '../commands'
  import { dock } from '../dock/dock.svelte'
  import { dockLock, toggleDockLock } from '../dock/lock.svelte'

  let { repo }: { repo: RepoInfo } = $props()

  const op = $derived(ui.ops[repo.id])
  const progress = $derived(op ? lastProgress(op.line) : null)
  const mutation = $derived(ui.mutation[repo.id])
  const last = $derived(ui.lastOp[repo.id])
  const status = $derived(ui.status[repo.id])
  const caps = $derived(repoCaps(repo))
  const labels = $derived(vcsLabels(repo))
  /** SVN shows the working-copy revision (e.g. r1287) next to the branch. */
  const revision = $derived(repoKind(repo) === 'svn' && status && !status.detached ? status.headShort : '')
  const branch = $derived.by(() => {
    if (!status) return null
    if (status.detached || (!status.branch && !status.noCommits)) return { name: status.headShort || 'HEAD', detached: true }
    return { name: status.branch || 'main', detached: false }
  })
  // Git opens the branch palette; SVN (no branch palette) opens its Switch dialog.
  const switchCmd = $derived(command(caps.branchOps ? 'palette.gotoBranch' : 'repo.svnSwitch'))
  const canSwitch = $derived(switchCmd.enabled ? switchCmd.enabled() : true)

  let canceling = $state(false)
  $effect(() => {
    if (!op) canceling = false
  })

  // "2 minutes ago" has to move on by itself.
  let now = $state(Date.now() / 1000)
  $effect(() => {
    const timer = setInterval(() => (now = Date.now() / 1000), 30_000)
    return () => clearInterval(timer)
  })

  async function cancel() {
    if (!op) return
    canceling = true
    try {
      await cancelOp(repo.id)
    } catch (e) {
      canceling = false
      toast('error', t('ops.cancelFailed'), errText(e))
    }
  }

  /** The console holds the file-by-file log of the operation. */
  function openConsole() {
    if (ui.consoleOpen) dock.show('console')
    else setConsoleOpen(true)
  }

  const lastText = $derived.by(() => {
    if (!last) return ''
    const name = opName(last.kind, repo.id)
    const what = last.outcome === 'ok' ? t('ops.done', { name }) : last.outcome === 'canceled' ? t('ops.canceled', { name }) : t('ops.failed', { name })
    return `${what} · ${relativeTime(last.at, Math.max(now, last.at))}`
  })
</script>

<footer class="statusbar" aria-label={t('statusbar.label')}>
  <div class="flex min-w-0 flex-1 items-center gap-2" role="status">
    {#if op}
      <LoaderCircle size={13} class="shrink-0 animate-spin text-accent" />
      <button class="sb-btn min-w-0 font-medium" title={t('statusbar.openConsole')} onclick={openConsole}>
        <span class="shrink-0">{t(labels.running[op.kind])}</span>
        {#if progress?.phase}<span class="min-w-0 truncate font-normal text-muted" title={progress.phase}>{progress.phase}</span>{/if}
      </button>
      <div class="track h-1 w-24 shrink-0 overflow-hidden rounded-full bg-surface-3" aria-hidden="true">
        {#if !progress || progress.percent === null}
          <div class="indeterminate h-full w-1/3 rounded-full bg-accent"></div>
        {:else}
          <div class="h-full rounded-full bg-accent transition-[width] duration-200" style="width:{progress.percent}%"></div>
        {/if}
      </div>
      {#if progress && progress.percent !== null}
        <span class="shrink-0 font-mono text-muted tabular-nums">{progress.percent}%</span>
      {/if}
      <button
        class="sb-icon"
        title={canceling ? t('ops.canceling') : t('statusbar.cancelOp')}
        aria-label={canceling ? t('ops.canceling') : t('statusbar.cancelOp')}
        disabled={canceling}
        onclick={cancel}
      >
        <X size={13} />
      </button>
    {:else if mutation}
      <LoaderCircle size={13} class="shrink-0 animate-spin text-accent" />
      <span class="truncate">{mutationLabel(repo.id, mutation)}</span>
    {:else if last}
      <button class="sb-btn min-w-0" title={last.error ? `${last.error}\n${t('statusbar.openConsole')}` : t('statusbar.openConsole')} onclick={openConsole}>
        {#if last.outcome === 'ok'}
          <CircleCheck size={13} class="shrink-0 text-added" />
        {:else if last.outcome === 'canceled'}
          <CircleSlash size={13} class="shrink-0 text-muted" />
        {:else}
          <CircleAlert size={13} class="shrink-0 text-deleted" />
        {/if}
        <span class="truncate">{lastText}</span>
      </button>
    {/if}
  </div>

  {#if branch}
    <button
      class="sb-btn shrink-0"
      title={`${status?.upstream ? `${branch.name} → ${status.upstream}` : branch.name}\n${t('statusbar.switchBranch')}${switchCmd.shortcut ? ` (${shortcutText(switchCmd.shortcut)})` : ''}`}
      disabled={!canSwitch}
      onclick={() => switchCmd.run()}
    >
      <GitBranch size={13} class="shrink-0 text-accent" />
      <span class="max-w-[240px] truncate {branch.detached ? 'font-mono' : ''}">{branch.name}</span>
      {#if branch.detached}<span class="text-muted">{t('appbar.detached')}</span>{/if}
      {#if status?.noCommits}<span class="italic text-muted">{t('appbar.noCommits')}</span>{/if}
      {#if revision}<span class="font-mono text-muted" title={t('appbar.revision')}>{revision}</span>{/if}
      <!-- "Ahead" only means something when commits can be pushed (not for SVN). -->
      {#if caps.push && status && status.ahead > 0}
        <span class="flex items-center text-muted tabular-nums" title={tn('appbar.ahead', status.ahead)}><ArrowUp size={11} />{status.ahead}</span>
      {/if}
      {#if status && status.behind > 0}
        <span class="flex items-center text-muted tabular-nums" title={tn(labels.behindChip, status.behind)}><ArrowDown size={11} />{status.behind}</span>
      {/if}
    </button>
  {/if}
  <!-- Layout lock: resize only, no moving or closing panels (also View ▸ Layout ▸ Lock Layout). -->
  <button
    class="sb-btn sb-lock shrink-0"
    class:on={dockLock.on}
    aria-pressed={dockLock.on}
    aria-label={t('cmd.view.layout.lock')}
    title={t(dockLock.on ? 'statusbar.layoutLocked' : 'statusbar.layoutUnlocked')}
    onclick={toggleDockLock}
  >
    {#if dockLock.on}<Lock size={12} /><span>{t('statusbar.locked')}</span>{:else}<LockOpen size={12} />{/if}
  </button>
</footer>

<style>
  .statusbar {
    display: flex;
    flex-shrink: 0;
    align-items: center;
    gap: 12px;
    height: 24px;
    padding: 0 6px;
    border-top: 1px solid var(--border);
    background: var(--surface-1);
    color: var(--text);
    font-size: var(--fs-meta);
    line-height: 1;
  }
  .sb-btn {
    display: flex;
    align-items: center;
    gap: 6px;
    height: 20px;
    padding: 0 6px;
    border-radius: 4px;
    white-space: nowrap;
  }
  .sb-btn:hover:not(:disabled) {
    background: var(--hover);
  }
  .sb-btn:disabled {
    cursor: default;
  }
  .sb-icon {
    display: flex;
    flex-shrink: 0;
    align-items: center;
    justify-content: center;
    width: 20px;
    height: 20px;
    border-radius: 4px;
    color: var(--text-muted);
  }
  .sb-icon:hover:not(:disabled) {
    background: var(--hover);
    color: var(--text);
  }
  .sb-icon:disabled {
    opacity: 0.5;
  }
  .sb-lock {
    color: var(--text-muted);
  }
  .sb-lock:hover,
  .sb-lock.on {
    color: var(--accent);
  }
  .indeterminate {
    animation: sh-indeterminate 1.2s ease-in-out infinite;
  }
  @keyframes sh-indeterminate {
    0% {
      transform: translateX(-100%);
    }
    100% {
      transform: translateX(300%);
    }
  }
</style>
