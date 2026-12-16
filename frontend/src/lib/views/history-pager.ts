// The repo's history pager with its page fetcher, shared by the history panel (the list) and the
// commit-detail panel (the selected commit), which are separate dock panels.
import { api, type Commit, type RepoInfo } from '../api'
import { withAuthRetry } from '../auth.svelte'
import { historyPager, type HistoryPager } from './history-store.svelte'

export function repoHistory(repo: RepoInfo): HistoryPager<Commit> {
  return historyPager<Commit>(repo.id, (skip, limit, q) => {
    const id = repo.id
    // all: every branch/tag/remote, so the graph shows the whole repository (SVN ignores it).
    return withAuthRetry(id, () => api.log(id, skip, limit, { all: true, search: q.search, searchKind: q.kind }), { background: true })
  })
}
