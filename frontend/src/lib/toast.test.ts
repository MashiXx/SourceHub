import { describe, expect, it } from 'vitest'
import { MAX_TOASTS, dismiss, toast, toastTimeout, toasts } from './toast.svelte'

describe('toasts', () => {
  it('errors with details stay until dismissed', () => {
    expect(toastTimeout('error', true)).toBe(0)
    expect(toastTimeout('error', false)).toBeGreaterThan(0)
    expect(toastTimeout('info', true)).toBeGreaterThan(0)
  })
  it('caps the stack, dropping the oldest transient toast first', () => {
    toasts.list = []
    toast('error', 'sticky', 'detail')
    for (let i = 0; i < MAX_TOASTS + 2; i++) toast('info', `i${i}`)
    expect(toasts.list.length).toBe(MAX_TOASTS)
    expect(toasts.list[0].title).toBe('sticky')
    expect(toasts.list[0].sticky).toBe(true)
    for (const t of [...toasts.list]) dismiss(t.id)
    expect(toasts.list.length).toBe(0)
  })
})
