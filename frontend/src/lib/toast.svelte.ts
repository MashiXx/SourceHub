export interface Toast { id: number; kind: 'error' | 'info' | 'success'; title: string; detail?: string }

export const toasts = $state<{ list: Toast[] }>({ list: [] })
let seq = 0

export function toast(kind: Toast['kind'], title: string, detail?: string, ms = kind === 'error' ? 10000 : 3500) {
  const id = ++seq
  toasts.list.push({ id, kind, title, detail })
  setTimeout(() => dismiss(id), ms)
}

export function dismiss(id: number) {
  toasts.list = toasts.list.filter((t) => t.id !== id)
}
