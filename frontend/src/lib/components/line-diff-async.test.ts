import { describe, expect, it } from 'vitest'
import { hunksAsync } from './line-diff-async'

describe('hunksAsync', () => {
  it('computes nothing on the UI thread: without a Worker line selection is unavailable (null)', async () => {
    expect(typeof Worker).toBe('undefined')
    const job = hunksAsync('a\nb\n', 'a\nc\n')
    expect(await job.promise).toBeNull()
    job.cancel()
  })
})
