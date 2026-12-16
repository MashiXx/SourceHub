<script lang="ts">
  // Revision graph (SVN): one column per trunk / branch / tag, one row per revision that matters
  // (a branch or tag was created, something was merged, a branch was removed, or a lane's newest
  // revision). Built by the backend from the newest revisions of the whole repository.
  // Click a node (or press Enter on it) to open that revision in History.
  import { untrack } from 'svelte'
  import { GitFork, LoaderCircle, RotateCw, TriangleAlert } from '@lucide/svelte'
  import type { RepoInfo } from '../api'
  import { showRevisionInfo } from '../rev-info.svelte'
  import { fullDateTime } from '../format'
  import { t, tn, translateError } from '../i18n/index.svelte'
  import { cancelGraph, graphs, GRAPH_LIMITS, loadGraph, nextLimit } from '../rev-graph.svelte'
  import { ui } from '../state.svelte'
  import { laneColor, layoutGraph, ROW_H, type NodeLayout } from './rev-graph-logic'

  let { repo }: { repo: RepoInfo } = $props()
  const uid = $props.id()
  const limitId = `${uid}-graph-limit`

  const st = $derived(graphs[repo.id])
  const layout = $derived(layoutGraph(st?.graph ?? null))
  const more = $derived(st?.graph?.truncated && st ? nextLimit(st.limit) : null)
  const summary = $derived.by(() => {
    const g = st?.graph
    if (!g) return ''
    const base = tn('graph.scanned', g.scanned, { oldest: g.oldest })
    return g.truncated ? `${base} · ${t('graph.truncated')}` : base
  })
  const laneIndex = $derived(new Map(layout.lanes.map((l, i) => [l.id, i])))

  // Reload after commits / copies, but only while the view is shown: a hidden view just goes stale.
  const active = $derived((ui.view[repo.id] ?? 'changes') === 'revGraph')
  $effect(() => {
    const v = ui.refsVersion[repo.id] ?? 0
    const on = active
    untrack(() => {
      const s = graphs[repo.id]
      if (s && s.version === v && !s.stale) return
      if (!on) {
        if (s) s.stale = true
        return
      }
      void loadGraph(repo, undefined, v)
    })
  })
  $effect(() => {
    const id = repo.id
    return () => untrack(() => cancelGraph(id))
  })

  const btn =
    'inline-flex h-[24px] shrink-0 items-center gap-1 rounded-[6px] border border-line bg-surface-1 px-2 text-[12px] font-medium text-fg hover:bg-hover disabled:cursor-not-allowed disabled:opacity-50 focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-[var(--focus-ring)]'

  const KIND_KEY: Record<string, string> = { create: 'graph.kind.create', copy: 'graph.kind.copy', merge: 'graph.kind.merge', delete: 'graph.kind.delete', head: 'graph.kind.head' }

  function describe(n: NodeLayout): string {
    const lane = layout.lanes.find((l) => l.id === n.lane)?.label ?? n.lane
    const from = layout.lanes.find((l) => l.id === n.from)?.label ?? n.from
    const parts = [`r${n.rev}`, t(KIND_KEY[n.kind] ?? 'graph.kind.head'), lane]
    if (n.from) parts.push(t('graph.from', { from, rev: n.fromRev ? `@r${n.fromRev}` : n.revs ? ` (r${n.revs})` : '' }))
    if (n.message) parts.push(n.message)
    if (n.author) parts.push(`${n.author}${n.time ? ' · ' + fullDateTime(n.time) : ''}`)
    return parts.join(' — ')
  }

  const open = (n: NodeLayout) => showRevisionInfo(repo.id, '^' + n.lane, String(n.rev))
  function onNodeKey(e: KeyboardEvent, n: NodeLayout) {
    if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault()
      open(n)
    }
  }
  const color = (laneId: string) => laneColor(laneIndex.get(laneId) ?? 0)
</script>

<section class="flex h-full min-h-0 flex-col bg-surface-1" aria-label={t('graph.aria')} data-rev-graph>
  <div class="flex min-h-10 shrink-0 flex-wrap items-center gap-2 border-b border-line px-3 py-1.5">
    <GitFork size={15} class="shrink-0 text-accent" aria-hidden="true" />
    <div class="min-w-0 flex-1">
      <div class="truncate text-[13px] font-semibold text-fg">{t('graph.title')}</div>
      {#if st?.graph}
        <div class="truncate text-[12px] text-muted" data-graph-summary>
          {summary}
        </div>
        {#if st.graph.mergesPartial}<div class="truncate text-[12px] text-modified" role="status" data-graph-partial>{t('graph.mergesPartial')}</div>{/if}
      {/if}
    </div>
    <label class="text-[12px] text-muted" for={limitId}>{t('graph.limit')}</label>
    <select id={limitId} class="field h-[24px] w-[84px]" value={st?.limit ?? GRAPH_LIMITS[0]} disabled={st?.loading} onchange={(e) => void loadGraph(repo, Number(e.currentTarget.value))}>
      {#each GRAPH_LIMITS as l (l)}<option value={l}>{l}</option>{/each}
    </select>
    {#if more}
      <button type="button" class={btn} disabled={st?.loading} onclick={() => void loadGraph(repo, more)}>{t('graph.loadMore')}</button>
    {/if}
    <button type="button" class={btn} disabled={st?.loading} onclick={() => void loadGraph(repo)} title={t('graph.reload')} aria-label={t('graph.reload')}>
      <RotateCw size={14} aria-hidden="true" />
    </button>
  </div>

  {#if st?.error}
    <div class="flex min-h-0 flex-1 items-center justify-center p-6">
      <div class="w-full max-w-[520px] rounded-lg border border-line bg-surface-2 p-4 shadow-card" role="alert" data-graph-error>
        <div class="flex items-start gap-2.5">
          <TriangleAlert size={16} class="mt-0.5 shrink-0 text-deleted" aria-hidden="true" />
          <div class="min-w-0 flex-1">
            <div class="text-[12px] break-words text-fg select-text">{translateError(st.error)}</div>
            <button type="button" class="{btn} mt-3" disabled={st.loading} onclick={() => void loadGraph(repo)}>{t('history.retry')}</button>
          </div>
        </div>
      </div>
    </div>
  {:else if !st?.graph}
    <div class="flex min-h-0 flex-1 items-center justify-center gap-2 text-muted" role="status">
      <LoaderCircle size={16} class="animate-spin" aria-hidden="true" />{t('graph.loading')}
    </div>
  {:else if !layout.lanes.length}
    <div class="flex min-h-0 flex-1 items-center justify-center p-6 text-center text-muted">{t('graph.empty')}</div>
  {:else}
    <div class="relative min-h-0 flex-1 overflow-auto" class:dim={st.loading} data-graph-scroll>
      {#if st.loading}
        <div class="absolute right-3 top-2 z-10 flex items-center gap-1.5 text-[12px] text-muted" role="status"><LoaderCircle size={13} class="animate-spin" aria-hidden="true" />{t('graph.loading')}</div>
      {/if}
      <svg width={layout.width} height={layout.height} role="group" aria-label={t('graph.svgAria')} class="block">
        {#each layout.lanes as l, i (l.id)}
          <text x={l.x} y={20} text-anchor="middle" class="lane-label" fill={laneColor(i)}>
            <title>{l.id}</title>{l.label.length > 18 ? l.label.slice(0, 17) + '…' : l.label}
          </text>
          <text x={l.x} y={36} text-anchor="middle" class="lane-kind">{t(`graph.lane.${l.kind}`)}</text>
          {#if l.y1 !== null && l.y2 !== null}
            <line x1={l.x} x2={l.x} y1={l.y1} y2={l.y2} stroke={laneColor(i)} stroke-width="2" stroke-opacity="0.55" stroke-dasharray={l.kind === 'tag' ? '3 3' : undefined} />
          {/if}
        {/each}
        {#each layout.edges as e (e.key)}
          <path
            d="M {e.x1} {e.y} C {(e.x1 + e.x2) / 2} {e.y - ROW_H * 0.35}, {(e.x1 + e.x2) / 2} {e.y - ROW_H * 0.35}, {e.x2} {e.y}"
            fill="none"
            stroke={color(e.kind === 'merge' ? e.fromLane : e.toLane)}
            stroke-width="1.5"
            stroke-dasharray={e.kind === 'merge' ? '5 3' : undefined}
            data-edge={e.kind}
          />
        {/each}
        {#each layout.nodes as n (n.key)}
          <!-- svelte-ignore a11y_no_static_element_interactions -->
          <g
            class="node"
            role="button"
            tabindex="0"
            aria-label={describe(n)}
            data-rev={n.rev}
            data-kind={n.kind}
            data-lane={n.lane}
            onclick={() => open(n)}
            onkeydown={(e) => onNodeKey(e, n)}
          >
            <title>{describe(n)}</title>
            <circle cx={n.x} cy={n.y} r={n.kind === 'merge' ? 7 : 6} fill={n.kind === 'delete' ? 'var(--surface-1)' : color(n.lane)} stroke={color(n.lane)} stroke-width="2" />
            {#if n.kind === 'merge'}<circle cx={n.x} cy={n.y} r="2.5" fill="var(--surface-1)" />{/if}
            {#if n.kind === 'delete'}<path d="M {n.x - 3} {n.y - 3} L {n.x + 3} {n.y + 3} M {n.x + 3} {n.y - 3} L {n.x - 3} {n.y + 3}" stroke={color(n.lane)} stroke-width="1.5" />{/if}
            <text x={n.x + 12} y={n.y + 4} class="node-label">r{n.rev}{n.head ? ' ●' : ''}</text>
          </g>
        {/each}
      </svg>
    </div>
  {/if}
  <div class="shrink-0 border-t border-line bg-surface-2 px-3 py-1 text-[11px] text-muted" data-graph-note>{t('graph.mergeNote')}</div>
  <div class="flex h-7 shrink-0 items-center gap-4 border-t border-line bg-surface-2 px-3 text-[12px] text-muted" aria-hidden="true">
    <span>● {t('graph.kind.head')}</span><span>◎ {t('graph.kind.merge')}</span><span>── {t('graph.kind.copy')}</span><span>╌╌ {t('graph.kind.merge')}</span>
  </div>
</section>

<style>
  .dim {
    opacity: 0.6;
  }
  .lane-label {
    font-size: 12px;
    font-weight: 600;
  }
  .lane-kind {
    font-size: 10px;
    fill: var(--text-muted);
  }
  .node-label {
    font-size: 11px;
    fill: var(--text-muted);
    font-family: 'JetBrains Mono', ui-monospace, monospace;
  }
  .node {
    cursor: pointer;
    outline: none;
  }
  .node:hover .node-label,
  .node:focus-visible .node-label {
    fill: var(--text);
    font-weight: 600;
  }
  .node:focus-visible circle:first-of-type {
    stroke: var(--focus-ring);
    stroke-width: 3;
  }
</style>
