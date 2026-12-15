export interface Toast {
  id: number
  kind: 'error' | 'info' | 'success'
  title: string
  detail?: string
  /** Stays until dismissed (errors that carry details). */
  sticky: boolean
}

export const toasts = $state<{ list: Toast[] }>({ list: [] })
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
  toasts.list.push({ id, kind, title, detail, sticky: timeout === 0 })
  while (toasts.list.length > MAX_TOASTS) {
    const drop = toasts.list.find((t) => !t.sticky) ?? toasts.list[0]
    dismiss(drop.id)
  }
  if (timeout > 0) timers.set(id, setTimeout(() => dismiss(id), timeout))
}

export function dismiss(id: number) {
  const tm = timers.get(id)
  if (tm) clearTimeout(tm)
  timers.delete(id)
  toasts.list = toasts.list.filter((t) => t.id !== id)
}
