import { describe, expect, it } from 'vitest'
import { commitBoxMode, commitNeedsStaged, conflictCount, operationBanner, operationOf } from './operation'

const f = (kind: string) => ({ path: kind + '.txt', kind })

describe('operation state', () => {
  it('reports nothing without an operation', () => {
    expect(operationOf(undefined)).toBe('')
    expect(operationOf({ operation: '' })).toBe('')
    expect(operationBanner({ operation: '', unstaged: [f('conflicted')] })).toBeNull()
    // Unknown values from a newer backend are not shown as a half-working banner.
    expect(operationOf({ operation: 'bisect' })).toBe('')
  })

  it('counts conflicted files only', () => {
    expect(conflictCount({ unstaged: [f('conflicted'), f('modified'), f('conflicted'), f('untracked')] })).toBe(2)
    expect(conflictCount({ unstaged: null })).toBe(0)
  })

  it('merge with conflicts: continue disabled, no skip', () => {
    const b = operationBanner({ operation: 'merge', unstaged: [f('conflicted')] })!
    expect(b).toMatchObject({ op: 'merge', step: '', conflicts: 1, canContinue: false, canSkip: false, canAbort: true })
  })

  it('rebase step and resolved conflicts: continue enabled, skip offered', () => {
    const b = operationBanner({ operation: 'rebase', operationStep: '3/7', unstaged: [f('modified')] })!
    expect(b).toMatchObject({ op: 'rebase', step: '3/7', conflicts: 0, canContinue: true, canSkip: true, canAbort: true })
  })

  it('cherry-pick and revert can be skipped', () => {
    expect(operationBanner({ operation: 'cherry-pick' })!.canSkip).toBe(true)
    expect(operationBanner({ operation: 'revert' })!.canSkip).toBe(true)
  })

  it('a running mutation disables every action', () => {
    const b = operationBanner({ operation: 'rebase', unstaged: [] }, true)!
    expect(b).toMatchObject({ canContinue: false, canSkip: false, canAbort: false })
  })

  it('commit box mode', () => {
    expect(commitBoxMode(undefined)).toBe('normal')
    expect(commitBoxMode({ operation: '' })).toBe('normal')
    // merge / cherry-pick / revert: a typed message commits (concludes), an empty one continues
    expect(commitBoxMode({ operation: 'merge' })).toBe('commit-or-continue')
    expect(commitBoxMode({ operation: 'cherry-pick' })).toBe('commit-or-continue')
    // rebase keeps each commit's own message: continue only
    expect(commitBoxMode({ operation: 'rebase' })).toBe('continue')
  })

  it('a cherry-pick / revert commit needs staged changes (else it would be empty: Skip instead)', () => {
    expect(commitNeedsStaged({ operation: 'cherry-pick' })).toBe(true)
    expect(commitNeedsStaged({ operation: 'revert' })).toBe(true)
    // A merge commit with nothing staged is fine (e.g. keeping ours); no operation: normal rules.
    expect(commitNeedsStaged({ operation: 'merge' })).toBe(false)
    expect(commitNeedsStaged({ operation: '' })).toBe(false)
  })
})
