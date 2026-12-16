// Named layouts (View ▸ Layout, spec §5.4): the saved layouts read from layouts.json, applying one,
// "Save current layout as…" and the Manage dialog's rename / delete. The layout JSON strings are
// kept as stored; DockHost fills the store from its LayoutsLoad at startup.
import { api } from '../api'
import { dock } from './dock.svelte'
import { SAVED_NAME_MAX, layoutName } from './layouts'

export type LayoutDialogMode = 'save' | 'manage'

export const layoutStore = $state<{ saved: Record<string, string>; dialog: { mode: LayoutDialogMode } | null }>({ saved: {}, dialog: null })

const SAVED = 'saved:'

/** Saved layout names, sorted for the menu (case-insensitive, then exact). */
export function savedNames(): string[] {
  return Object.keys(layoutStore.saved).sort((a, b) => a.localeCompare(b, undefined, { sensitivity: 'base' }) || (a < b ? -1 : a > b ? 1 : 0))
}

/** The saved layout in use (its name), if the current layout came from one. */
export function activeSaved(): string | null {
  const a = dock.state.active
  return a?.startsWith(SAVED) ? a.slice(SAVED.length) : null
}

export function setSavedLayouts(saved: Record<string, string> | null | undefined) {
  layoutStore.saved = { ...(saved ?? {}) }
}

/** Loads a saved layout (an unusable one falls back to Classic with a notice, like any restore). */
export function applySaved(name: string) {
  const json = layoutStore.saved[name]
  if (json === undefined) return
  dock.restore(json, { name: SAVED + name })
}

/** A saved-layout name the backend would take (see layoutName); else throws its layout_name_invalid error. */
export function checkedName(name: string): string {
  const n = layoutName(name)
  if (!n) throw JSON.stringify({ code: 'layout_name_invalid', params: { max: SAVED_NAME_MAX } })
  return n
}

/** The layout in use as stored under a name: without the "which layout" marker. */
function currentJSON(): string {
  const { name: _name, ...l } = dock.current()
  return JSON.stringify(l)
}

/**
 * Saves the current layout as `name` (trimmed). Rejects with the backend error (layout_exists unless
 * `overwrite`, layout_name_invalid, layout_too_large). The saved layout becomes the one in use.
 */
export async function saveLayoutAs(name: string, overwrite: boolean): Promise<string> {
  const n = checkedName(name)
  const json = currentJSON()
  await api.layoutSaveAs(n, json, overwrite)
  layoutStore.saved = { ...layoutStore.saved, [n]: json }
  dock.setActive(SAVED + n)
  return n
}

export async function renameLayout(oldName: string, newName: string): Promise<string> {
  const n = checkedName(newName)
  await api.layoutRename(oldName, n)
  if (n === oldName) return n
  const next: Record<string, string> = {}
  for (const [k, v] of Object.entries(layoutStore.saved)) next[k === oldName ? n : k] = v
  layoutStore.saved = next
  if (activeSaved() === oldName) dock.setActive(SAVED + n)
  return n
}

export async function deleteLayout(name: string): Promise<void> {
  await api.layoutDelete(name)
  const { [name]: _gone, ...rest } = layoutStore.saved
  layoutStore.saved = rest
  if (activeSaved() === name) dock.setActive(null)
}

export function openLayoutDialog(mode: LayoutDialogMode) {
  layoutStore.dialog = { mode }
}

export function closeLayoutDialog() {
  layoutStore.dialog = null
}
