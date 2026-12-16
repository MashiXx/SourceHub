// Status-driven diff reloads must not re-transfer an unchanged image (up to ~27 MB of base64).
// The backend hashes the image bytes (FileDiff.imageKey); the request carries the key we hold and
// the reply says imageUnchanged (without the data URLs) when it still matches.
import type { FileDiff } from './api'

/** Key to send for `path`: the held diff's image key, only when it is that file's image diff. */
export function imageKeyFor(held: FileDiff | null, path: string): string {
  return held && held.path === path && held.imageKey && (held.oldImage || held.newImage) ? held.imageKey : ''
}

/** The reply with the held image data URLs filled in when the backend reported them unchanged. */
export function reuseImages(reply: FileDiff, held: FileDiff | null): FileDiff {
  if (!reply.imageUnchanged) return reply
  // Unchanged but nothing held (a race): cannot be shown — the caller's key was empty so this
  // does not happen; fall back to the reply as is.
  if (!held || held.path !== reply.path || held.imageKey !== reply.imageKey) return reply
  return { ...reply, oldImage: held.oldImage, newImage: held.newImage, imageUnchanged: false } as FileDiff
}
