import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { command, handleScopedShortcut, handleShortcut, menus } from './commands'
import { lineTargets } from './line-selection.svelte'
import { ui } from './state.svelte'

const key = (k: string, code = '') =>
  ({ key: k, code, ctrlKey: false, shiftKey: false, altKey: false, metaKey: false, preventDefault: () => {} }) as unknown as KeyboardEvent

describe('line selection commands', () => {
  let run: ReturnType<typeof vi.fn>
  let step: ReturnType<typeof vi.fn>
  beforeEach(() => {
    run = vi.fn()
    step = vi.fn()
    ui.tabs = [{ id: 'r', name: 'r', root: 'r', kind: 'git', capabilities: {} } as any]
    ui.activeId = 'r'
    ui.view.r = 'changes'
    lineTargets.r = { owner: 't', count: 2, hunks: 3, actions: ['stage', 'discard'], disabled: [], run, step }
  })
  afterEach(() => {
    delete lineTargets.r
    ui.mutation.r = undefined
    ui.ops.r = undefined
    ui.tabs = []
    ui.activeId = null
  })

  it('are listed in the Repository menu with their shortcuts', () => {
    const repo = menus.find((m) => m.id === 'repo')!
    const ids = repo.items({ recent: [], openRecent: () => {} }).flatMap((i) => (i.kind === 'cmd' ? [i.id] : []))
    for (const id of ['diff.stageSelection', 'diff.unstageSelection', 'diff.discardSelection', 'diff.nextHunk', 'diff.prevHunk']) expect(ids).toContain(id)
    expect(command('diff.stageSelection').shortcut).toBe('S')
    expect(command('diff.discardSelection').shortcut).toBe('Delete')
  })

  it('plain keys never fire globally (scoped to the diff)', () => {
    expect(handleShortcut(key('s', 'KeyS'))).toBe(false)
    expect(handleShortcut(key('Delete'))).toBe(false)
    expect(handleShortcut(key(']'))).toBe(false)
    expect(run).not.toHaveBeenCalled()
  })

  it('run inside the diff when offered, enabled and idle', () => {
    expect(handleScopedShortcut(key('s', 'KeyS'), 'diff')).toBe(true)
    expect(run).toHaveBeenCalledWith('stage')
    handleScopedShortcut(key(']'), 'diff')
    expect(step).toHaveBeenCalledWith(1)
    handleScopedShortcut(key('['), 'diff')
    expect(step).toHaveBeenCalledWith(-1)
    // Not offered for an unstaged diff.
    expect(command('diff.unstageSelection').enabled!()).toBe(false)
  })

  it('are disabled with no selection, while a mutation or remote op runs, or when unavailable', () => {
    expect(command('diff.discardSelection').enabled!()).toBe(true)
    ui.mutation.r = 'staging'
    expect(command('diff.stageSelection').enabled!()).toBe(false)
    handleScopedShortcut(key('s', 'KeyS'), 'diff')
    expect(run).not.toHaveBeenCalled()
    ui.mutation.r = undefined
    ui.ops.r = { opId: '', kind: 'fetch' } as any
    expect(command('diff.stageSelection').enabled!()).toBe(false)
    ui.ops.r = undefined
    lineTargets.r = { ...lineTargets.r!, disabled: ['discard'] }
    expect(command('diff.discardSelection').enabled!()).toBe(false)
    lineTargets.r = { ...lineTargets.r!, count: 0 }
    expect(command('diff.stageSelection').enabled!()).toBe(false)
    ui.view.r = 'history'
    expect(command('diff.nextHunk').enabled!()).toBe(false)
  })
})
