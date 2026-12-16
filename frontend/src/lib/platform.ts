// The one place that knows which OS the UI runs on. Source of truth: the Wails runtime's
// Environment() (platform = Go's runtime.GOOS); dev-mock answers it from ?os=darwin so the macOS
// rendering can be exercised in a plain browser. Resolved once in main.ts before the app mounts,
// so every component can read it synchronously.
import * as Runtime from '../../wailsjs/runtime/runtime'

export type OS = 'windows' | 'darwin' | 'linux'

export const platform: { os: OS } = { os: 'windows' }

export const isMac = (os: OS = platform.os) => os === 'darwin'

export async function initPlatform(): Promise<OS> {
  try {
    const env = await Runtime.Environment()
    platform.os = env.platform === 'darwin' ? 'darwin' : env.platform === 'linux' ? 'linux' : 'windows'
  } catch {
    // No runtime (plain browser without the mock): keep the Windows default.
  }
  const root = document.documentElement
  root.dataset.os = platform.os
  return platform.os
}

/** "Ctrl+W" inside a sentence → "⌘W" on macOS (shortcuts mentioned in tooltips/hints). */
export function localizeKeys(text: string, os: OS = platform.os): string {
  if (!isMac(os)) return text
  return text.replace(/\bCtrl\+(Shift\+)?([A-Za-z0-9]|Enter)\b/g, (_m, shift, key) => `${shift ? '⇧' : ''}⌘${key === 'Enter' ? '↩' : key}`)
}
