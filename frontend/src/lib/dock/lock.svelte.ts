// Layout lock: while locked the dock's panels can still be resized (the sashes), but not dragged to
// another place, and their tabs have no ✕ (nor Delete) to close them. Loading a preset or a saved
// layout and View ▸ Panels stay available: they are explicit picks, not slips of the mouse.
// Kept per machine in localStorage, like the zoom level.

const KEY = 'sh.dock.locked'

function stored(): boolean {
  try {
    return typeof localStorage !== 'undefined' && localStorage.getItem(KEY) === '1'
  } catch {
    return false
  }
}

export const dockLock = $state({ on: stored() })

export function setDockLocked(on: boolean) {
  dockLock.on = on
  try {
    localStorage.setItem(KEY, on ? '1' : '0')
  } catch {
    // Storage unavailable: the lock still holds for this session.
  }
}

export function toggleDockLock() {
  setDockLocked(!dockLock.on)
}
