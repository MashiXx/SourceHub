// Request state of the SVN revision details dialog (rendered once in App.svelte). The browser and the
// revision graph open it for "this revision, as seen from this repository path": the working copy's
// History cannot show revisions outside its own URL, so these views read the revision itself.
export interface RevInfoRequest {
  repoId: string
  /** Path being viewed: "^/branches/b" or a full URL. */
  url: string
  rev: string
}

export const revInfoDialog = $state<{ current: RevInfoRequest | null }>({ current: null })

export function showRevisionInfo(repoId: string, url: string, rev: string) {
  revInfoDialog.current = { repoId, url, rev }
}
