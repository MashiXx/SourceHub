import { t } from './i18n/index.svelte'

// Promise-based confirm/choose dialogs rendered by <Dialogs/> (mounted once in App.svelte).

export interface DialogOption { label: string; value: string; danger?: boolean; primary?: boolean }
export interface DialogState {
  title: string
  message: string
  detail?: string
  options: DialogOption[]
  resolve: (v: string | null) => void
}

export const dialog = $state<{ current: DialogState | null }>({ current: null })

export function choose(title: string, message: string, options: DialogOption[], detail?: string): Promise<string | null> {
  return new Promise((resolve) => {
    dialog.current = { title, message, detail, options, resolve }
  })
}

export async function confirm(opts: { title: string; message: string; okLabel: string; danger?: boolean; detail?: string }): Promise<boolean> {
  const v = await choose(opts.title, opts.message, [
    { label: t('common.cancel'), value: 'cancel' },
    { label: opts.okLabel, value: 'ok', danger: opts.danger, primary: !opts.danger },
  ], opts.detail)
  return v === 'ok'
}

export function closeDialog(v: string | null) {
  const d = dialog.current
  dialog.current = null
  d?.resolve(v)
}
