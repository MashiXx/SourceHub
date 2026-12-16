import { describe, expect, it } from 'vitest'
import { cloneUrlFor, filterRepos } from './github-repos'
import type { GitHubRepo } from './api'

const r = (fullName: string, description = ''): GitHubRepo =>
  ({ fullName, name: fullName.split('/')[1], owner: fullName.split('/')[0], description, cloneUrl: `https://github.com/${fullName}.git`, sshUrl: `git@github.com:${fullName}.git` }) as GitHubRepo

const repos = [r('Acme/Rocket', 'Launch Control'), r('acme/web'), r('bob/dotfiles', 'my config')]

describe('filterRepos', () => {
  it('returns everything for an empty query', () => expect(filterRepos(repos, '  ')).toHaveLength(3))
  it('matches name, owner and description case-insensitively', () => {
    expect(filterRepos(repos, 'ROCKET').map((x) => x.fullName)).toEqual(['Acme/Rocket'])
    expect(filterRepos(repos, 'acme').map((x) => x.fullName)).toEqual(['Acme/Rocket', 'acme/web'])
    expect(filterRepos(repos, 'config').map((x) => x.fullName)).toEqual(['bob/dotfiles'])
  })
  it('requires every word', () => {
    expect(filterRepos(repos, 'acme launch').map((x) => x.fullName)).toEqual(['Acme/Rocket'])
    expect(filterRepos(repos, 'acme zzz')).toEqual([])
  })
})

describe('cloneUrlFor', () => {
  it('picks https or ssh', () => {
    expect(cloneUrlFor(repos[1], false)).toBe('https://github.com/acme/web.git')
    expect(cloneUrlFor(repos[1], true)).toBe('git@github.com:acme/web.git')
  })
})
