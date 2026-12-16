import { describe, expect, it } from 'vitest'
import type { FileDiff } from './api'
import { imageKeyFor, reuseImages } from './image-cache'

const d = (o: Partial<FileDiff>) => ({ path: 'a.png', old: '', new: '', binary: true, tooLarge: false, notUtf8: false, notRegular: false, oldImage: '', newImage: '', imageKey: '', imageUnchanged: false, ...o }) as FileDiff

describe('image diff cache', () => {
  const held = d({ oldImage: 'data:o', newImage: 'data:n', imageKey: 'k1' })
  it('sends the held key only for the same file with images', () => {
    expect(imageKeyFor(held, 'a.png')).toBe('k1')
    expect(imageKeyFor(held, 'b.png')).toBe('')
    expect(imageKeyFor(null, 'a.png')).toBe('')
    expect(imageKeyFor(d({ imageKey: 'k' }), 'a.png')).toBe('')
  })
  it('refills unchanged replies from the held diff', () => {
    const r = reuseImages(d({ imageKey: 'k1', imageUnchanged: true }), held)
    expect(r.oldImage).toBe('data:o')
    expect(r.newImage).toBe('data:n')
    expect(r.imageUnchanged).toBe(false)
  })
  it('a changed image (new key, data URLs present) is taken as is', () => {
    const reply = d({ imageKey: 'k2', oldImage: 'x', newImage: 'y' })
    expect(reuseImages(reply, held)).toBe(reply)
  })
})
