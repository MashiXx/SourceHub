// GitHub connection state shared by the account dialog and the Clone dialog's GitHub tab.
// The token stays in the backend; the UI only sees the account and the repository list.
import { api, errText, type GitHubRepo, type GitHubState } from './api'

export const gh = $state({
  status: { connected: false, account: { login: '', name: '', avatarUrl: '' }, savedLogin: '' } as GitHubState,
  statusLoaded: false,
  connecting: false,
  repos: [] as GitHubRepo[],
  capped: false,
  loading: false,
  reposLoaded: false,
  /** Raw error text of the last failed action ("" = none); show with translateError. */
  error: '',
})

let silentTried = false

export async function loadStatus(): Promise<void> {
  try {
    gh.status = await api.githubStatus()
    // A remembered account: try the helper's cached token without opening any window.
    if (!gh.status.connected && gh.status.savedLogin && !silentTried) {
      silentTried = true
      gh.status = await api.githubReconnect()
    }
  } catch (e) {
    gh.error = errText(e)
  } finally {
    gh.statusLoaded = true
  }
}

function resetRepos() {
  gh.repos = []
  gh.capped = false
  gh.reposLoaded = false
}

export async function connect(): Promise<boolean> {
  if (gh.connecting) return false
  gh.connecting = true
  gh.error = ''
  try {
    await api.githubConnect()
    gh.status = await api.githubStatus()
    resetRepos()
    return true
  } catch (e) {
    const msg = errText(e)
    if (!msg.includes('"canceled"')) gh.error = msg
    return false
  } finally {
    gh.connecting = false
  }
}

export function cancelConnect() {
  void api.githubCancelConnect().catch(() => {})
}

export async function connectPAT(token: string): Promise<boolean> {
  gh.error = ''
  gh.connecting = true
  try {
    await api.githubPATConnect(token)
    gh.status = await api.githubStatus()
    resetRepos()
    return true
  } catch (e) {
    gh.error = errText(e)
    return false
  } finally {
    gh.connecting = false
  }
}

export async function disconnect(): Promise<void> {
  await api.githubDisconnect()
  gh.status = await api.githubStatus()
  resetRepos()
  gh.error = ''
}

export async function loadRepos(refresh = false): Promise<void> {
  if (gh.loading || (gh.reposLoaded && !refresh)) return
  gh.loading = true
  gh.error = ''
  try {
    const l = await api.githubRepos(refresh)
    gh.repos = l.repos ?? []
    gh.capped = l.capped
    gh.reposLoaded = true
  } catch (e) {
    gh.error = errText(e)
    // A rejected token drops the connection in the backend: show the Reconnect state.
    gh.status = await api.githubStatus().catch(() => gh.status)
  } finally {
    gh.loading = false
  }
}
