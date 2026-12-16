import { describe, expect, it } from 'vitest'
import { FILE_GROUPS, fileExt, fileGroup, fileIcon } from './filetypes'

describe('fileGroup', () => {
  it.each([
    ['src/Main.java', 'code'],
    ['a/b/app.ts', 'code'],
    ['x.go', 'code'],
    ['x.cpp', 'code'],
    ['x.cs', 'code'],
    ['x.py', 'code'],
    ['App.svelte', 'web'],
    ['index.html', 'web'],
    ['style.css', 'web'],
    ['package.json', 'data'],
    ['pom.xml', 'data'],
    ['ci.yml', 'data'],
    ['README.md', 'doc'],
    ['spec.pdf', 'doc'],
    ['report.docx', 'doc'],
    ['logo.png', 'image'],
    ['icon.svg', 'image'],
    ['dist.zip', 'binary'],
    ['setup.exe', 'binary'],
    ['lib.dll', 'binary'],
    ['app.jar', 'binary'],
    ['Makefile', 'code'],
    ['sub/Dockerfile', 'code'],
    ['noext', 'other'],
    ['LOGO.PNG', 'image'],
    ['Main.JAVA', 'code'],
    ['.gitignore', 'data'],
  ])('%s → %s', (p, g) => {
    expect(fileGroup(p)).toBe(g)
  })

  it('reads the extension of the last segment only, lower-cased', () => {
    expect(fileExt('a.b/c')).toBe('')
    expect(fileExt('x/Y.TS')).toBe('ts')
    expect(fileExt('archive.tar.gz')).toBe('gz')
    expect(fileExt('.env')).toBe('')
  })
})

describe('fileIcon', () => {
  it('gives every group an icon and a colour var, and folders their own', () => {
    const seen = new Set<unknown>()
    for (const g of FILE_GROUPS) {
      const sample = { code: 'a.ts', web: 'a.html', data: 'a.json', doc: 'a.md', image: 'a.png', binary: 'a.zip', other: 'a' }[g]
      const ic = fileIcon(sample, false)
      expect(ic.icon).toBeTruthy()
      expect(ic.colorVar).toMatch(/^var\(--/)
      seen.add(ic.icon)
    }
    expect(seen.size).toBe(FILE_GROUPS.length)
    const dir = fileIcon('src', true)
    expect(seen.has(dir.icon)).toBe(false)
  })
})
