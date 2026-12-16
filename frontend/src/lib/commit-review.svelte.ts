// The pre-commit review dialog: which repo's commit box has it open (only one at a time).
// The commit box renders it and provides the commit action; App reads this for host.modalOpen()
// so global shortcuts stay quiet while it is open.
export const commitReview = $state<{ repoId: string | null }>({ repoId: null })
