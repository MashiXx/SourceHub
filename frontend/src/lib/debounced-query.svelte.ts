// Text of a filter box applied after a pause in typing. The box follows the stored value when it
// changes elsewhere (e.g. explorerSelect clears it), but never while the user's own edit is still
// waiting to be applied: that would overwrite what they just typed.
export class DebouncedQuery {
  text = $state('')
  #timer: ReturnType<typeof setTimeout> | null = null
  #apply: (v: string) => void
  #delay: number

  constructor(apply: (v: string) => void, delay = 100) {
    this.#apply = apply
    this.#delay = delay
  }

  /** The user typed `v`. */
  input(v: string) {
    this.text = v
    if (this.#timer) clearTimeout(this.#timer)
    this.#timer = setTimeout(() => {
      this.#timer = null
      this.#apply(v)
    }, this.#delay)
  }

  /** The stored value is `v` (ignored while an edit is pending). */
  sync(v: string) {
    if (!this.#timer) this.text = v
  }

  get pending() {
    return this.#timer !== null
  }

  dispose() {
    if (this.#timer) clearTimeout(this.#timer)
    this.#timer = null
  }
}
