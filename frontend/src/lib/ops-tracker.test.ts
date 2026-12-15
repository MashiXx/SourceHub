import { beforeEach, describe, expect, it } from 'vitest'
import { OpsTracker, type DoneEvent, type TrackedOp } from './ops-tracker'

let clock = 0
let visible: Record<string, TrackedOp | undefined>
let finished: DoneEvent[]
let tr: OpsTracker

beforeEach(() => {
  clock = 1000
  visible = {}
  finished = []
  tr = new OpsTracker({
    set: (id, op) => (visible[id] = op),
    done: (ev) => finished.push(ev),
    now: () => clock,
    bufferMs: 10_000,
  })
})

describe('OpsTracker', () => {
  it('tracks a normal op: reserve → id → progress → done', () => {
    const r = tr.reserve('r1', 'fetch')!
    expect(visible.r1).toEqual({ opId: '', kind: 'fetch', line: '' })
    expect(tr.resolve(r, 'op1')).toEqual({ status: 'tracked', cancel: false })
    tr.progress({ opId: 'op1', repoId: 'r1', line: '50%' })
    expect(visible.r1?.line).toBe('50%')
    tr.done({ opId: 'op1', repoId: 'r1', kind: 'fetch', error: '' })
    expect(visible.r1).toBeUndefined()
    expect(finished).toHaveLength(1)
  })

  it('done before the id arrives (success) is reconciled', () => {
    const r = tr.reserve('r1', 'pull')!
    tr.progress({ opId: 'op1', repoId: 'r1', line: 'x' })
    tr.done({ opId: 'op1', repoId: 'r1', kind: 'pull', error: '' })
    expect(finished).toHaveLength(0)
    expect(visible.r1?.opId).toBe('') // still pending
    expect(tr.resolve(r, 'op1')).toEqual({ status: 'done' })
    expect(visible.r1).toBeUndefined()
    expect(finished).toEqual([{ opId: 'op1', repoId: 'r1', kind: 'pull', error: '' }])
    expect(tr.buffered).toBe(0)
    // Repo is free again.
    expect(tr.reserve('r1', 'fetch')).not.toBeNull()
  })

  it('done before the id arrives (failure) is reconciled with its error', () => {
    const r = tr.reserve('r1', 'push')!
    tr.done({ opId: 'op9', repoId: 'r1', kind: 'push', error: 'rejected' })
    expect(tr.resolve(r, 'op9')).toEqual({ status: 'done' })
    expect(finished[0].error).toBe('rejected')
    expect(visible.r1).toBeUndefined()
  })

  it('buffered progress is applied when the id arrives', () => {
    const r = tr.reserve('r1', 'fetch')!
    tr.progress({ opId: 'op1', repoId: 'r1', line: 'Receiving 10%' })
    tr.resolve(r, 'op1')
    expect(visible.r1?.line).toBe('Receiving 10%')
  })

  it('buffered events expire after bufferMs', () => {
    const r = tr.reserve('r1', 'fetch')!
    tr.done({ opId: 'op1', repoId: 'r1', kind: 'fetch', error: '' })
    clock += 10_001
    expect(tr.resolve(r, 'op1')).toEqual({ status: 'tracked', cancel: false })
    expect(finished).toHaveLength(0)
  })

  it('double click: the second reservation is refused synchronously', () => {
    const r1 = tr.reserve('r1', 'fetch')
    const r2 = tr.reserve('r1', 'fetch')
    expect(r1).not.toBeNull()
    expect(r2).toBeNull()
    // Other repos are independent.
    expect(tr.reserve('r2', 'fetch')).not.toBeNull()
  })

  it('"" from Start* means busy and releases the reservation', () => {
    const r = tr.reserve('r1', 'pull')!
    expect(tr.resolve(r, '')).toEqual({ status: 'busy' })
    expect(visible.r1).toBeUndefined()
    expect(tr.get('r1')).toBeUndefined()
  })

  it('Start* failure releases the reservation', () => {
    const r = tr.reserve('r1', 'pull')!
    tr.fail(r)
    expect(visible.r1).toBeUndefined()
    expect(tr.reserve('r1', 'pull')).not.toBeNull()
  })

  it('cancel while running returns the op id; while pending it is deferred', () => {
    const r = tr.reserve('r1', 'fetch')!
    expect(tr.requestCancel('r1')).toBeNull()
    expect(tr.resolve(r, 'op1')).toEqual({ status: 'tracked', cancel: true })
    expect(tr.requestCancel('r1')).toBe('op1')
    tr.done({ opId: 'op1', repoId: 'r1', kind: 'fetch', error: 'canceled' })
    expect(finished[0].error).toBe('canceled')
    expect(visible.r1).toBeUndefined()
    expect(tr.requestCancel('r1')).toBeNull()
  })

  it('close then late events from the closed op are ignored', () => {
    const r = tr.reserve('r1', 'fetch')!
    tr.resolve(r, 'op1')
    expect(tr.close('r1')).toBe('op1')
    expect(visible.r1).toBeUndefined()
    tr.progress({ opId: 'op1', repoId: 'r1', line: 'late' })
    tr.done({ opId: 'op1', repoId: 'r1', kind: 'fetch', error: 'canceled' })
    expect(finished).toHaveLength(0)
    expect(visible.r1).toBeUndefined()
    expect(tr.buffered).toBe(0)
  })

  it('close while pending, reopen, then the old Start* result arrives late', () => {
    const old = tr.reserve('r1', 'fetch')!
    expect(tr.close('r1')).toBeNull()
    // Reopened (same repo id) and a new op started.
    const now = tr.reserve('r1', 'pull')!
    expect(tr.resolve(old, 'op1')).toEqual({ status: 'stale' })
    tr.done({ opId: 'op1', repoId: 'r1', kind: 'fetch', error: 'canceled' })
    expect(finished).toHaveLength(0)
    expect(visible.r1).toEqual({ opId: '', kind: 'pull', line: '' })
    expect(tr.resolve(now, 'op2')).toEqual({ status: 'tracked', cancel: false })
    tr.done({ opId: 'op2', repoId: 'r1', kind: 'pull', error: '' })
    expect(finished.map((f) => f.opId)).toEqual(['op2'])
  })

  it('a stale reservation cannot release a newer one', () => {
    const old = tr.reserve('r1', 'fetch')!
    tr.close('r1')
    tr.reserve('r1', 'pull')
    tr.fail(old)
    expect(visible.r1?.kind).toBe('pull')
  })
})
