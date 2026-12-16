export interface Toast {
  id: number
  kind: 'error' | 'info' | 'success'
  title: string
  detail?: string
  /** Stays until dismissed (errors that carry details). */
  sticky: boolean
}

export const toasts = $state<{ list: Toast[]; /** Sticky errors pushed out of a full stack (still in the activity log). */ overflow: number }>({
  list: [],
  overflow: 0,
})

/** One notification in the session's activity log. */
export interface ActivityEntry {
  id: number
  kind: Toast['kind']
  title: string
  detail?: string
  /** Date.now() when it was raised. */
  at: number
}

/** Entries kept in the activity log (oldest dropped first). */
export const MAX_ACTIVITY = 50

/** Every toast of this session (newest last), so failures stay reviewable after they leave the stack. */
export const activity = $state<{ list: ActivityEntry[] }>({ list: [] })

export function clearActivity() {
  activity.list = []
  toasts.overflow = 0
}
let seq = 0
const timers = new Map<number, ReturnType<typeof setTimeout>>()

/** Oldest non-sticky toasts are dropped beyond this many. */
export const MAX_TOASTS = 6

/** Auto-dismiss delay in ms; 0 = stays until dismissed (consequential failures with details). */
export function toastTimeout(kind: Toast['kind'], hasDetail: boolean): number {
  if (kind === 'error') return hasDetail ? 0 : 10000
  return 3500
}

export function toast(kind: Toast['kind'], title: string, detail?: string, ms?: number) {
  const id = ++seq
  const timeout = ms ?? toastTimeout(kind, !!detail)
  const sticky = timeout === 0
  activity.list.push({ id, kind, title, detail, at: Date.now() })
  if (activity.list.length > MAX_ACTIVITY) activity.list.splice(0, activity.list.length - MAX_ACTIVITY)
  // A full stack drops its oldest transient toast. When only sticky errors are left, a
  // transient newcomer is not shown (it is in the activity log) instead of evicting one;
  // a new sticky error replaces the oldest one, which stays in the activity log.
  if (toasts.list.length >= MAX_TOASTS) {
    const transient = toasts.list.find((t) => !t.sticky)
    if (transient) dismiss(transient.id)
    else if (!sticky) return
    else {
      dismiss(toasts.list[0].id)
      toasts.overflow++
    }
  }
  toasts.list.push({ id, kind, title, detail, sticky })
  if (timeout > 0) timers.set(id, setTimeout(() => dismiss(id), timeout))
}

export function dismiss(id: number) {
  const tm = timers.get(id)
  if (tm) clearTimeout(tm)
  timers.delete(id)
  toasts.list = toasts.list.filter((t) => t.id !== id)
}
