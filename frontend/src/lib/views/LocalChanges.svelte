<script lang="ts">
  import { untrack } from 'svelte'
  import SplitPane from '../components/SplitPane.svelte'
  import FileList from '../components/FileList.svelte'
  import DiffView from '../components/DiffView.svelte'
  import CommitBox from './CommitBox.svelte'
  import { api, errText, type FileChange, type FileDiff, type RepoInfo } from '../api'
  import { refresh, ui } from '../state.svelte'
  import { confirm } from '../dialogs.svelte'
  import { toast } from '../toast.svelte'
  import { nextSelection } from './changes-logic'
  import { t, tn } from '../i18n/index.svelte'

  let { repo }: { repo: RepoInfo } = $props()

  type Sel = { path: string; staged: boolean }

  const status = $derived(ui.status[repo.id])
  const unstaged = $derived(status?.unstaged ?? [])
  const staged = $derived(status?.staged ?? [])

  let sel = $state<Sel | null>(null)
  let diff = $state<FileDiff | null>(null)
  let diffLoading = $state(false)
  let busy = $state(false)

  // Previous lists, to pick a neighbour when the selected file disappears.
  let prev = { unstaged: [] as FileChange[], staged: [] as FileChange[] }

  $effect(() => {
    const lists = { unstaged, staged }
    untrack(() => {
      const s = sel
      if (s) {
        const now = s.staged ? lists.staged : lists.unstaged
        if (!now.some((f) => f.path === s.path)) {
          const before = s.staged ? prev.staged : prev.unstaged
          const present = new Set(now.map((f) => f.path))
          const removed = before.filter((f) => !present.has(f.path)).map((f) => f.path)
          const next = nextSelection(before, removed, s.path)
          sel = next ? { path: next, staged: s.staged } : null
        }
      }
      prev = lists
    })
  })

  // Load the diff for the selection; also reload whenever status refreshes (the file may have changed).
  let seq = 0
  $effect(() => {
    const s = sel
    void status
    if (!s) {
      diff = null
      diffLoading = false
      return
    }
    const f = (s.staged ? staged : unstaged).find((x) => x.path === s.path)
    if (!f) return
    const my = ++seq
    diffLoading = true
    api
      .fileDiff(repo.id, { path: f.path, oldPath: f.oldPath || undefined, staged: s.staged })
      .then((d) => {
        if (my !== seq) return
        // Keep the same object when nothing changed so the editor (and its scroll) is not rebuilt.
        const cur = untrack(() => diff)
        if (cur && cur.path === d.path && cur.old === d.old && cur.new === d.new && cur.binary === d.binary && cur.tooLarge === d.tooLarge)
          return
        diff = d
      })
      .catch((e) => {
        if (my !== seq) return
        diff = null
        toast('error', t('diff.loadFailed'), errText(e))
      })
      .finally(() => {
        if (my === seq) diffLoading = false
      })
  })

  async function run(title: string, fn: () => Promise<unknown>) {
    busy = true
    try {
      await fn()
    } catch (e) {
      toast('error', title, errText(e))
    } finally {
      busy = false
      await refresh(repo.id)
    }
  }

  const paths = (fs: FileChange[]) => fs.map((f) => f.path)
  const stage = (fs: FileChange[]) => run(t('changes.stageFailed'), () => api.stage(repo.id, paths(fs)))
  const unstage = (fs: FileChange[]) => run(t('changes.unstageFailed'), () => api.unstage(repo.id, paths(fs)))

  async function discard(fs: FileChange[]) {
    const n = fs.length
    const ok = await confirm({
      title: t('changes.discardTitle'),
      message: tn('changes.discardMessage', n),
      okLabel: t('changes.discardOk'),
      danger: true,
    })
    if (ok) await run(t('changes.discardFailed'), () => api.discard(repo.id, fs))
  }

  const unstagedMenu = (fs: FileChange[]) => [
    { label: t('changes.stage'), run: () => stage(fs) },
    { label: t('changes.discardMenu'), danger: true, run: () => discard(fs) },
  ]
  const stagedMenu = (fs: FileChange[]) => [{ label: t('changes.unstage'), run: () => unstage(fs) }]
</script>

{#snippet header(title: string, n: number, action: string, onclick: () => void)}
  <div class="flex h-7 shrink-0 items-center gap-2 border-b border-line bg-surface-0 pl-3 pr-1.5">
    <span class="section-header min-w-0 flex-1 truncate">{title} <span class="tabular-nums">({n})</span></span>
    <button
      type="button"
      class="h-[22px] shrink-0 rounded-[6px] px-2 text-[12px] text-muted hover:bg-surface-3 hover:text-fg disabled:pointer-events-none disabled:opacity-40"
      disabled={n === 0 || busy}
      {onclick}>{action}</button
    >
  </div>
{/snippet}

{#snippet emptyNote(text: string)}
  <div class="flex h-full items-center justify-center px-4 text-center text-[12px] text-muted">{text}</div>
{/snippet}

<div class="h-full min-h-0 bg-surface-1">
  <SplitPane name="changes" direction="h" initial={360} min={240}>
    {#snippet a()}
      <div class="flex h-full min-h-0 flex-col bg-surface-1">
        <div class="min-h-0 flex-1">
          <SplitPane name="changes-left" direction="v" initial={260} min={84}>
            {#snippet a()}
              <div class="flex h-full min-h-0 flex-col">
                {@render header(t('changes.unstaged'), unstaged.length, t('changes.stageAll'), () => stage(unstaged))}
                <div class="min-h-0 flex-1">
                  {#if !status}
                    {@render emptyNote(t('common.loading'))}
                  {:else if unstaged.length === 0}
                    {@render emptyNote(t('changes.noUnstaged'))}
                  {:else}
                    <FileList
                      files={unstaged}
                      selected={sel && !sel.staged ? sel.path : null}
                      onSelect={(f) => (sel = { path: f.path, staged: false })}
                      onPrimary={stage}
                      primaryLabel={t('changes.stage')}
                      contextItems={unstagedMenu}
                    />
                  {/if}
                </div>
              </div>
            {/snippet}
            {#snippet b()}
              <div class="flex h-full min-h-0 flex-col">
                {@render header(t('changes.staged'), staged.length, t('changes.unstageAll'), () => unstage(staged))}
                <div class="min-h-0 flex-1">
                  {#if status && staged.length === 0}
                    {@render emptyNote(t('changes.noStaged'))}
                  {:else}
                    <FileList
                      files={staged}
                      selected={sel && sel.staged ? sel.path : null}
                      onSelect={(f) => (sel = { path: f.path, staged: true })}
                      onPrimary={unstage}
                      primaryLabel={t('changes.unstage')}
                      contextItems={stagedMenu}
                    />
                  {/if}
                </div>
              </div>
            {/snippet}
          </SplitPane>
        </div>
        <div class="h-[148px] shrink-0 border-t border-line">
          <CommitBox {repo} />
        </div>
      </div>
    {/snippet}
    {#snippet b()}
      <DiffView {diff} loading={diffLoading} />
    {/snippet}
  </SplitPane>
</div>
