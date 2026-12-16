import * as Runtime from '../../wailsjs/runtime/runtime'

/** Copy text via the Wails clipboard, falling back to the browser clipboard (dev mock / tests). */
export async function copyText(s: string): Promise<void> {
  try {
    if ((window as any).runtime?.ClipboardSetText && (await Runtime.ClipboardSetText(s))) return
  } catch {
    /* fall through */
  }
  await navigator.clipboard.writeText(s)
}
