// Background detection of incoming changes (SmartGit's green arrow): every few minutes, and when
// the window regains focus, ask each open Git tab's upstream remote (ls-remote, no fetch) whether
// its branch has a commit the tracking ref lacks. Quiet by design: failures (offline, auth) are
// ignored, no toasts and no prompts. Fetch/Pull (and Synchronize) clear the mark.
import { api } from './api'
import { keyedLimiter } from './limiter'
import { ui } from './state.svelte'

export const POLL_MS = 5 * 60_000
export const FOCUS_GAP_MS = 60_000
/** ls-remote processes at once: many open tabs are asked a couple at a time, not all together. */
export const MAX_POLLS = 2

/** repoId → the upstream has commits that were not fetched yet. */
export const incoming = $state<Record<string, boolean>>({})

const lastPoll = new Map<string, number>()
const lastKey = new Map<string, string>()
const epoch = new Map<string, number>()
const seenOp = new Map<string, unknown>()
const limiter = keyedLimiter(MAX_POLLS)

/** Pollable: a Git tab on a branch with an upstream, and no remote op running on it. */
function eligible(id: string): boolean {
  const tab = ui.tabs.find((t) => t.id === id)
  const s = ui.status[id]
  return !!tab && tab.kind !== 'svn' && !!s && !s.detached && !!s.upstream && !ui.ops[id]
}

function clear(id: string) {
  epoch.set(id, (epoch.get(id) ?? 0) + 1) // an answer still in flight is stale now
  delete incoming[id]
}

/** Queues a check of the tab (no-op when it is not pollable or already queued / being asked). */
function poll(id: string) {
  if (eligible(id)) limiter.run(id, () => ask(id))
}

async function ask(id: string) {
  if (!eligible(id)) return // closed or busy while it waited in the queue
  lastPoll.set(id, Date.now())
  const ep = epoch.get(id) ?? 0
  try {
    const h = await api.remoteHeads(id)
    if ((epoch.get(id) ?? 0) !== ep || !eligible(id)) return
    if (h?.remote && h?.tracking && h.remote !== h.tracking) incoming[id] = true
    else if (incoming[id]) delete incoming[id]
  } catch {
    /* offline, auth needed, timeout: background detection never nags */
  }
}

function pollAll(minGapMs: number) {
  const now = Date.now()
  for (const id of Object.keys(incoming)) if (!ui.tabs.some((t) => t.id === id)) delete incoming[id]
  for (const id of [...lastPoll.keys()]) if (!ui.tabs.some((t) => t.id === id)) forget(id)
  for (const t of ui.tabs) if (now - (lastPoll.get(t.id) ?? 0) >= minGapMs) poll(t.id)
}

function forget(id: string) {
  limiter.drop(id)
  lastPoll.delete(id)
  lastKey.delete(id)
  epoch.delete(id)
  seenOp.delete(id)
  delete incoming[id]
}

/** Starts the timers; returns the cleanup (stop polling, drop the effects and listeners). */
export function startRemoteWatch(): () => void {
  const timer = setInterval(() => pollAll(0), POLL_MS)
  const onFocus = () => pollAll(FOCUS_GAP_MS)
  window.addEventListener('focus', onFocus)
  const stopEffects = $effect.root(() => {
    // A tab that opened (or got its upstream) is checked right away.
    $effect(() => {
      for (const t of ui.tabs) {
        const key = `${ui.status[t.id]?.upstream ?? ''}|${ui.status[t.id]?.detached ?? ''}`
        if (lastKey.get(t.id) === key) continue
        lastKey.set(t.id, key)
        poll(t.id)
      }
    })
    // A finished fetch or pull brought the commits in.
    $effect(() => {
      for (const t of ui.tabs) {
        const op = ui.lastOp[t.id]
        if (op === seenOp.get(t.id)) continue
        seenOp.set(t.id, op)
        if (op && op.outcome === 'ok' && (op.kind === 'fetch' || op.kind === 'pull')) clear(t.id)
      }
    })
  })
  return () => {
    clearInterval(timer)
    window.removeEventListener('focus', onFocus)
    stopEffects()
  }
}
