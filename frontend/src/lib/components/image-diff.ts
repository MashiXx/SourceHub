// Pure helpers for the image diff (unit-tested).

/** Decoded byte length of a base64 data URL ("data:image/png;base64,…"); 0 when it isn't one. */
export function dataUrlBytes(url: string): number {
  const i = url.indexOf(',')
  if (i < 0 || !url.slice(0, i).endsWith(';base64')) return 0
  const b64 = url.slice(i + 1)
  const pad = b64.endsWith('==') ? 2 : b64.endsWith('=') ? 1 : 0
  return Math.max(0, Math.floor((b64.length * 3) / 4) - pad)
}

/** "512 B", "1.5 KB", "2.3 MB". */
export function formatBytes(n: number): string {
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  return `${(n / (1024 * 1024)).toFixed(1)} MB`
}

export type ImageCompare = 'side' | 'swipe' | 'onion'

/** Swipe and onion skin need both sides; with one absent only side-by-side makes sense. */
export function availableCompares(hasOld: boolean, hasNew: boolean): ImageCompare[] {
  return hasOld && hasNew ? ['side', 'swipe', 'onion'] : ['side']
}

/** The compare mode to show: the wanted one when available, else side-by-side. */
export function effectiveCompare(want: ImageCompare, hasOld: boolean, hasNew: boolean): ImageCompare {
  return availableCompares(hasOld, hasNew).includes(want) ? want : 'side'
}
