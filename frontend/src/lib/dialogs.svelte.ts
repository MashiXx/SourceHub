import { t } from './i18n/index.svelte'

// Promise-based confirm/choose dialogs rendered by <Dialogs/> (mounted once in App.svelte).

export interface DialogOption { label: string; value: string; danger?: boolean; primary?: boolean }
export interface DialogState {
  title: string
  message: string
  detail?: string
  /** Affected items (e.g. file paths), shown as a capped list under the message. */
  items?: string[]
  /** Extra emphasized line (e.g. "untracked files will be permanently deleted"). */
  warning?: string
  options: DialogOption[]
  resolve: (v: string | null) => void
}

export interface DialogExtras { detail?: string; items?: string[]; warning?: string }

export const dialog = $state<{ current: DialogState | null }>({ current: null })

/** How many affected items a dialog lists before collapsing the rest into "and N more". */
export const DIALOG_ITEM_LIMIT = 10

/** Splits `items` into the shown part and the hidden count. */
export function cappedItems(items: string[], limit = DIALOG_ITEM_LIMIT): { shown: string[]; more: number } {
  return { shown: items.slice(0, limit), more: Math.max(0, items.length - limit) }
}

/**
 * Option that gets initial focus — always the safe one: if any option is destructive, the first
 * non-destructive option (Cancel); otherwise the primary option, else the last one.
 */
export function initialFocusIndex(options: DialogOption[]): number {
  if (!options.length) return -1
  if (options.some((o) => o.danger)) {
    const safe = options.findIndex((o) => !o.danger)
    return safe
  }
  const p = options.findIndex((o) => o.primary)
  return p >= 0 ? p : options.length - 1
}

export function choose(title: string, message: string, options: DialogOption[], extras?: string | DialogExtras): Promise<string | null> {
  const x: DialogExtras = typeof extras === 'string' ? { detail: extras } : (extras ?? {})
  return new Promise((resolve) => {
    // A dialog replaced by another one resolves as dismissed.
    dialog.current?.resolve(null)
    dialog.current = { title, message, ...x, options, resolve }
  })
}

export async function confirm(opts: {
  title: string
  message: string
  okLabel: string
  danger?: boolean
  detail?: string
  items?: string[]
  warning?: string
}): Promise<boolean> {
  const v = await choose(
    opts.title,
    opts.message,
    [
      { label: t('common.cancel'), value: 'cancel' },
      { label: opts.okLabel, value: 'ok', danger: opts.danger, primary: !opts.danger },
    ],
    { detail: opts.detail, items: opts.items, warning: opts.warning },
  )
  return v === 'ok'
}

export function closeDialog(v: string | null) {
  const d = dialog.current
  dialog.current = null
  d?.resolve(v)
}
