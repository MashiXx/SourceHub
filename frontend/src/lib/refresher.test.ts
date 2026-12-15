import { describe, expect, it } from 'vitest'
import { Refresher } from './refresher'

function deferred<T>() {
  let resolve!: (v: T) => void
  let reject!: (e: unknown) => void
  const promise = new Promise<T>((a, b) => {
    resolve = a
    reject = b
  })
  return { promise, resolve, reject }
}

function setup() {
  const calls: ReturnType<typeof deferred<number>>[] = []
  const log: string[] = []
  const r = new Refresher<number>(
    () => {
      const d = deferred<number>()
      calls.push(d)
      return d.promise
    },
    {
      start: (k) => log.push(`start ${k}`),
      ok: (k, v, final) => log.push(`ok ${k} ${v} ${final}`),
      error: (k, e, final) => log.push(`err ${k} ${e} ${final}`),
    },
  )
  return { r, calls, log }
}

const flush = () => new Promise((r) => setTimeout(r, 0))

describe('Refresher', () => {
  it('loads once when idle', async () => {
    const { r, calls, log } = setup()
    const p = r.request('a')
    expect(calls).toHaveLength(1)
    calls[0].resolve(1)
    await p
    expect(log).toEqual(['start a', 'ok a 1 true'])
    expect(r.busy('a')).toBe(false)
  })

  it('a request during a load runs exactly one more load after it', async () => {
    const { r, calls, log } = setup()
    const p1 = r.request('a')
    const p2 = r.request('a')
    const p3 = r.request('a')
    expect(calls).toHaveLength(1)
    calls[0].resolve(1)
    await flush()
    expect(calls).toHaveLength(2)
    calls[1].resolve(2)
    await Promise.all([p1, p2, p3])
    expect(calls).toHaveLength(2)
    expect(log).toEqual(['start a', 'ok a 1 false', 'ok a 2 true'])
  })

  it('reports errors and still runs the queued reload', async () => {
    const { r, calls, log } = setup()
    const p = r.request('a')
    r.request('a')
    calls[0].reject('boom')
    await flush()
    calls[1].resolve(5)
    await p
    expect(log).toEqual(['start a', 'err a boom false', 'ok a 5 true'])
  })

  it('final error is reported as final', async () => {
    const { r, calls, log } = setup()
    const p = r.request('a')
    calls[0].reject('x')
    await p
    expect(log).toEqual(['start a', 'err a x true'])
  })

  it('keys are independent', async () => {
    const { r, calls } = setup()
    r.request('a')
    r.request('b')
    expect(calls).toHaveLength(2)
  })

  it('forget drops in-flight results', async () => {
    const { r, calls, log } = setup()
    const p = r.request('a')
    r.forget('a')
    calls[0].resolve(1)
    await p
    expect(log).toEqual(['start a'])
    // A new chain can start afterwards.
    r.request('a')
    expect(calls).toHaveLength(2)
  })
})
