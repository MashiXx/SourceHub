// Pure helpers for a stopped merge / rebase / cherry-pick / revert (Status.operation):
// the banner's state and the commit box mode. No Svelte or i18n here (unit-tested).

export type OperationKind = 'merge' | 'rebase' | 'cherry-pick' | 'revert'
const KINDS: readonly string[] = ['merge', 'rebase', 'cherry-pick', 'revert']

/** The parts of vcs.Status used here (loose so tests need no Wails models). */
export interface OpStatusLike {
  operation?: string
  operationStep?: string
  unstaged?: { kind: string }[] | null
}

/** The operation in progress, or '' (none, or a value this UI does not know). */
export function operationOf(st: OpStatusLike | undefined | null): OperationKind | '' {
  const op = st?.operation ?? ''
  return KINDS.includes(op) ? (op as OperationKind) : ''
}

/** Number of conflicted (unmerged) files. */
export function conflictCount(st: OpStatusLike | undefined | null): number {
  return (st?.unstaged ?? []).filter((f) => f.kind === 'conflicted').length
}

export interface OperationBannerState {
  op: OperationKind
  /** Rebase position "3/7", else ''. */
  step: string
  conflicts: number
  /** Continue needs every conflict resolved (staged). */
  canContinue: boolean
  /** A merge has nothing to skip. */
  canSkip: boolean
  canAbort: boolean
}

/** Banner state, or null when no operation is in progress. `busy`: a local mutation is running. */
export function operationBanner(st: OpStatusLike | undefined | null, busy = false): OperationBannerState | null {
  const op = operationOf(st)
  if (!op) return null
  const conflicts = conflictCount(st)
  return {
    op,
    step: op === 'rebase' ? (st?.operationStep ?? '') : '',
    conflicts,
    canContinue: !busy && conflicts === 0,
    canSkip: !busy && op !== 'merge',
    canAbort: !busy,
  }
}

/**
 * Commit box behaviour:
 * - 'normal': no operation;
 * - 'commit-or-continue' (merge / cherry-pick / revert): a typed message commits and so
 *   concludes the step with that message; an empty one continues with git's default message;
 * - 'continue' (rebase): every commit keeps its own message, so only Continue is offered.
 */
export function commitBoxMode(st: OpStatusLike | undefined | null): 'normal' | 'commit-or-continue' | 'continue' {
  const op = operationOf(st)
  if (!op) return 'normal'
  return op === 'rebase' ? 'continue' : 'commit-or-continue'
}

/**
 * A commit concluding a stopped cherry-pick / revert needs staged changes: with nothing staged
 * it would be empty (git refuses), so the box points to Skip instead. A merge commit may have
 * nothing staged (e.g. all conflicts resolved as ours). Continue stays allowed: after a stopped
 * commit was committed by hand only the remaining sequence is left, with nothing staged.
 */
export function commitNeedsStaged(st: OpStatusLike | undefined | null): boolean {
  const op = operationOf(st)
  return op === 'cherry-pick' || op === 'revert'
}
