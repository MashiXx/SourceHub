/**
 * Runs at most `max` tasks at a time; the others wait in order. `run(key, task)` ignores a key that
 * is already running or waiting (returns false), so callers can ask again freely.
 */
export function keyedLimiter(max: number) {
  const queue: { key: string; task: () => Promise<unknown> }[] = []
  const active = new Set<string>()
  const pump = () => {
    while (active.size < max && queue.length) {
      const { key, task } = queue.shift()!
      active.add(key)
      void Promise.resolve()
        .then(task)
        .catch(() => {})
        .finally(() => {
          active.delete(key)
          pump()
        })
    }
  }
  return {
    run(key: string, task: () => Promise<unknown>): boolean {
      if (active.has(key) || queue.some((q) => q.key === key)) return false
      queue.push({ key, task })
      pump()
      return true
    },
    /** Drops a waiting task (a running one finishes). */
    drop(key: string) {
      const i = queue.findIndex((q) => q.key === key)
      if (i >= 0) queue.splice(i, 1)
    },
    get running() {
      return active.size
    },
  }
}
