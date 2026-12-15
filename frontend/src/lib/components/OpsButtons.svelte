<script lang="ts">
  import { ArrowDown, ArrowUp, Check, ChevronDown, RefreshCw } from '@lucide/svelte'
  import { errText, type RepoInfo } from '../api'
  import { startOp, ui } from '../state.svelte'
  import { confirm } from '../dialogs.svelte'
  import { toast } from '../toast.svelte'

  let { repo }: { repo: RepoInfo } = $props()

  type PullMode = 'merge' | 'rebase'
  const PULL_KEY = 'sh.pullMode'
  let pullMode = $state<PullMode>(localStorage.getItem(PULL_KEY) === 'rebase' ? 'rebase' : 'merge')
  let menu = $state<'pull' | 'push' | null>(null)

  const op = $derived(ui.ops[repo.id])
  const busy = $derived(!!op)
  const ahead = $derived(ui.status[repo.id]?.ahead ?? 0)
  const behind = $derived(ui.status[repo.id]?.behind ?? 0)

  const names = { fetch: 'Fetch', pull: 'Pull', push: 'Push' } as const

  async function run(kind: 'fetch' | 'pull' | 'push', opts: { rebase?: boolean; force?: boolean } = {}) {
    menu = null
    try {
      await startOp(repo.id, kind, opts)
    } catch (e) {
      toast('error', `${names[kind]} thất bại`, errText(e))
    }
  }

  function setPullMode(m: PullMode) {
    pullMode = m
    localStorage.setItem(PULL_KEY, m)
    run('pull', { rebase: m === 'rebase' })
  }

  async function forcePush() {
    menu = null
    const ok = await confirm({
      title: 'Force push',
      message: 'Ghi đè lịch sử trên remote bằng --force-with-lease? Chỉ dùng khi bạn đã sửa lại lịch sử (amend/rebase).',
      okLabel: 'Force push',
      danger: true,
    })
    if (ok) run('push', { force: true })
  }

  function toggle(m: 'pull' | 'push') {
    menu = menu === m ? null : m
  }

  // Close the dropdown on outside click / Escape.
  $effect(() => {
    if (!menu) return
    const onDown = (e: PointerEvent) => {
      if (!(e.target as Element)?.closest?.('[data-ops-menu]')) menu = null
    }
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') menu = null
    }
    window.addEventListener('pointerdown', onDown, true)
    window.addEventListener('keydown', onKey)
    return () => {
      window.removeEventListener('pointerdown', onDown, true)
      window.removeEventListener('keydown', onKey)
    }
  })
</script>

{#snippet badge(n: number, title: string)}
  {#if n > 0}
    <span
      class="absolute -top-1.5 left-[calc(50%+4px)] grid h-4 min-w-4 place-items-center rounded-full bg-accent px-1 text-[10px] leading-none font-semibold text-white tabular-nums"
      {title}>{n > 99 ? '99+' : n}</span
    >
  {/if}
{/snippet}

{#snippet item(label: string, onclick: () => void, checked = false, danger = false)}
  <button
    class="flex h-7 w-full items-center gap-2 rounded-[4px] px-2 text-left text-[13px] hover:bg-surface-2 {danger ? 'text-deleted' : 'text-fg'}"
    role="menuitem"
    {onclick}
  >
    <span class="grid w-3.5 place-items-center">{#if checked}<Check size={14} class="text-accent" />{/if}</span>
    {label}
  </button>
{/snippet}

<div class="flex items-center gap-1">
  <!-- Fetch -->
  <button
    class="op-btn"
    disabled={busy}
    title="Fetch — tải về thay đổi từ remote (không gộp)"
    onclick={() => run('fetch')}
  >
    <span class="relative"><RefreshCw size={18} class={op?.kind === 'fetch' ? 'animate-spin' : ''} /></span>
    <span class="cap">Fetch</span>
  </button>

  <!-- Pull -->
  <div class="relative flex" data-ops-menu>
    <button
      class="op-btn rounded-r-none"
      disabled={busy}
      title={pullMode === 'rebase' ? 'Pull (rebase) — kéo về và rebase lên upstream' : 'Pull (merge) — kéo về và gộp từ upstream'}
      onclick={() => run('pull', { rebase: pullMode === 'rebase' })}
    >
      <span class="relative">
        <ArrowDown size={18} class={op?.kind === 'pull' ? 'animate-bounce' : ''} />
        {@render badge(behind, `Sau upstream ${behind} commit`)}
      </span>
      <span class="cap">Pull</span>
    </button>
    <button
      class="op-chev"
      disabled={busy}
      title="Chọn kiểu pull"
      aria-haspopup="menu"
      aria-expanded={menu === 'pull'}
      onclick={() => toggle('pull')}
    >
      <ChevronDown size={12} />
    </button>
    {#if menu === 'pull'}
      <div class="op-menu" role="menu">
        {@render item('Pull (merge)', () => setPullMode('merge'), pullMode === 'merge')}
        {@render item('Pull (rebase)', () => setPullMode('rebase'), pullMode === 'rebase')}
      </div>
    {/if}
  </div>

  <!-- Push -->
  <div class="relative flex" data-ops-menu>
    <button class="op-btn rounded-r-none" disabled={busy} title="Push — đẩy commit lên remote" onclick={() => run('push')}>
      <span class="relative">
        <ArrowUp size={18} class={op?.kind === 'push' ? 'animate-bounce' : ''} />
        {@render badge(ahead, `Trước upstream ${ahead} commit`)}
      </span>
      <span class="cap">Push</span>
    </button>
    <button
      class="op-chev"
      disabled={busy}
      title="Tùy chọn push"
      aria-haspopup="menu"
      aria-expanded={menu === 'push'}
      onclick={() => toggle('push')}
    >
      <ChevronDown size={12} />
    </button>
    {#if menu === 'push'}
      <div class="op-menu" role="menu">
        {@render item('Push', () => run('push'))}
        {@render item('Push (force-with-lease)…', forcePush, false, true)}
      </div>
    {/if}
  </div>
</div>

<style>
  .op-btn {
    position: relative;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 3px;
    width: 48px;
    height: 44px;
    border-radius: 6px;
    color: var(--text);
  }
  .op-btn:hover:not(:disabled),
  .op-chev:hover:not(:disabled) {
    background: var(--surface-3);
  }
  .op-btn:disabled,
  .op-chev:disabled {
    opacity: 0.4;
  }
  .op-btn.rounded-r-none {
    border-top-right-radius: 0;
    border-bottom-right-radius: 0;
  }
  .op-btn .cap {
    font-size: 11px;
    line-height: 13px;
    color: var(--text-muted);
  }
  .op-btn:hover:not(:disabled) .cap {
    color: var(--text);
  }
  .op-chev {
    display: grid;
    place-items: center;
    width: 14px;
    height: 44px;
    border-radius: 0 6px 6px 0;
    color: var(--text-muted);
  }
  .op-chev[aria-expanded='true'] {
    background: var(--surface-3);
    color: var(--text);
  }
  .op-menu {
    position: absolute;
    top: calc(100% + 4px);
    left: 0;
    z-index: 50;
    min-width: 210px;
    padding: 4px;
    border: 1px solid var(--border);
    border-radius: 8px;
    background: var(--surface-1);
    box-shadow: var(--shadow-pop);
  }
</style>
