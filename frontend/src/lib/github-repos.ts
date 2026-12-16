// Pure helpers for the GitHub clone list.
import type { GitHubRepo } from './api'

/** Case-insensitive filter on full name, owner and description; every word must match. */
export function filterRepos(repos: GitHubRepo[], query: string): GitHubRepo[] {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean)
  if (!words.length) return repos
  return repos.filter((r) => {
    const hay = `${r.fullName} ${r.owner} ${r.description ?? ''}`.toLowerCase()
    return words.every((w) => hay.includes(w))
  })
}

/** Clone address of a repo for the chosen protocol. */
export function cloneUrlFor(r: GitHubRepo, ssh: boolean): string {
  return ssh ? r.sshUrl : r.cloneUrl
}
