import { describe, expect, it } from 'vitest'
import { lastProgress, refChip } from './ops'

describe('lastProgress', () => {
  it('parses receiving objects', () => {
    expect(lastProgress('Receiving objects:  45% (450/1000)')).toEqual({ phase: 'Receiving objects', percent: 45 })
  })
  it('parses remote counting with done suffix', () => {
    expect(lastProgress('remote: Counting objects: 100% (5/5), done.')).toEqual({
      phase: 'remote: Counting objects',
      percent: 100,
    })
  })
  it('parses writing objects with throughput', () => {
    expect(lastProgress('Writing objects:   3% (1/30), 1.2 KiB | 1.2 MiB/s')).toEqual({ phase: 'Writing objects', percent: 3 })
  })
  it('returns trimmed text with null percent for other lines', () => {
    expect(lastProgress('  To github.com:me/repo.git  ')).toEqual({ phase: 'To github.com:me/repo.git', percent: null })
    expect(lastProgress('')).toEqual({ phase: '', percent: null })
  })
  it('uses the last carriage-return segment', () => {
    expect(lastProgress('Receiving objects:  10% (1/10)\rReceiving objects:  20% (2/10)')).toEqual({
      phase: 'Receiving objects',
      percent: 20,
    })
  })
})

describe('refChip', () => {
  it('HEAD -> branch is head', () => {
    expect(refChip('HEAD -> main')).toEqual({ label: 'main', kind: 'head' })
  })
  it('detached HEAD', () => {
    expect(refChip('HEAD')).toEqual({ label: 'HEAD', kind: 'head' })
  })
  it('tag', () => {
    expect(refChip('tag: v1.0')).toEqual({ label: 'v1.0', kind: 'tag' })
  })
  it('remote branch', () => {
    expect(refChip('origin/main')).toEqual({ label: 'origin/main', kind: 'remote' })
    expect(refChip('origin/HEAD')).toEqual({ label: 'origin/HEAD', kind: 'remote' })
  })
  it('local branch (incl. slashed names)', () => {
    expect(refChip('main')).toEqual({ label: 'main', kind: 'branch' })
    expect(refChip('feature/login')).toEqual({ label: 'feature/login', kind: 'branch' })
  })
  it('custom remote list', () => {
    expect(refChip('fork/dev', ['fork'])).toEqual({ label: 'fork/dev', kind: 'remote' })
  })
})
