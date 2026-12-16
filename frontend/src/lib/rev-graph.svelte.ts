// State of the SVN revision graph (one per repo tab): the graph of the newest `limit` revisions.
import { api, errText, type RepoInfo, type RevGraph } from './api'
import { withAuthRetry } from './auth.svelte'
import { errorCode } from './i18n/index.svelte'

export const GRAPH_LIMITS = [500, 1000, 2500, 5000]

export interface GraphState {
  /** Refs changed while the view was hidden: reload when it is shown. */
  stale: boolean
  /** refsVersion the graph was loaded at (-1 = never). */
  version: number
  graph: RevGraph | null
  limit: number
  loading: boolean
  error: string
}

export const graphs = $state<Record<string, GraphState | undefined>>({})
const tokens: Record<string, string | undefined> = {}
let seq = 0

export async function loadGraph(repo: RepoInfo, limit?: number, version?: number) {
  const id = repo.id
  graphs[id] ??= { graph: null, limit: GRAPH_LIMITS[0], loading: false, error: '', stale: false, version: -1 }
  const st = graphs[id]!
  if (limit) st.limit = limit
  st.stale = false
  if (version !== undefined) st.version = version
  const token = `graph-${id}-${++seq}`
  if (tokens[id]) void api.svnBrowseCancel(tokens[id]!).catch(() => {})
  tokens[id] = token
  st.loading = true
  st.error = ''
  const n = st.limit
  try {
    const g = await withAuthRetry(id, () => api.svnRevisionGraph(id, n, token))
    if (graphs[id] !== st || tokens[id] !== token) return
    st.graph = g
  } catch (e) {
    if (graphs[id] !== st || tokens[id] !== token) return
    const m = errText(e)
    if (m !== 'canceled' && errorCode(m) !== 'canceled') st.error = m
  } finally {
    if (graphs[id] === st && tokens[id] === token) {
      st.loading = false
      tokens[id] = undefined
    }
  }
}

/** The next larger limit, or null at the top. */
export function nextLimit(cur: number): number | null {
  return GRAPH_LIMITS.find((l) => l > cur) ?? null
}

export function cancelGraph(repoId: string) {
  if (tokens[repoId]) void api.svnBrowseCancel(tokens[repoId]!).catch(() => {})
}

export function forgetGraph(repoId: string) {
  cancelGraph(repoId)
  delete graphs[repoId]
  delete tokens[repoId]
}
