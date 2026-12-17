import { describe, expect, it } from 'vitest'
import { keyedLimiter } from './limiter'

const tick = () => new Promise((r) => setTimeout(r, 0))

describe('keyedLimiter', () => {
  it('runs at most max tasks at once, the rest in order', async () => {
    const l = keyedLimiter(2)
    const started: string[] = []
    const finish: Record<string, () => void> = {}
    const task = (k: string) => () => new Promise<void>((res) => (started.push(k), (finish[k] = res)))
    for (const k of ['a', 'b', 'c', 'd']) l.run(k, task(k))
    await tick()
    expect(started).toEqual(['a', 'b'])
    expect(l.running).toBe(2)
    finish.a()
    await tick()
    expect(started).toEqual(['a', 'b', 'c'])
    finish.b()
    finish.c()
    await tick()
    expect(started).toEqual(['a', 'b', 'c', 'd'])
  })

  it('ignores a key already running or waiting, drops a waiting one, and survives a failing task', async () => {
    const l = keyedLimiter(1)
    const started: string[] = []
    let finishA = () => {}
    expect(l.run('a', () => new Promise<void>((res) => (started.push('a'), (finishA = res))))).toBe(true)
    expect(l.run('a', async () => void started.push('a2'))).toBe(false)
    expect(l.run('b', async () => void started.push('b'))).toBe(true)
    expect(l.run('b', async () => void started.push('b2'))).toBe(false)
    l.drop('b')
    expect(l.run('c', () => Promise.reject(new Error('offline')))).toBe(true)
    expect(l.run('d', async () => void started.push('d'))).toBe(true)
    await tick()
    finishA()
    await tick()
    await tick()
    expect(started).toEqual(['a', 'd'])
    expect(l.running).toBe(0)
  })
})
