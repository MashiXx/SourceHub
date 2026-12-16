<script lang="ts">
  import { onMount, untrack } from 'svelte'
  import { mruTouch, tabDomIds } from './lib/tabs'
  import { startApp, ui } from './lib/state.svelte'
  import { applyStoredZoom, handleShortcut, host } from './lib/commands'
  import TitleBar from './lib/components/TitleBar.svelte'
  import TabBar from './lib/components/TabBar.svelte'
  import Welcome from './lib/components/Welcome.svelte'
  import RepoView from './lib/components/RepoView.svelte'
  import Dialogs from './lib/components/Dialogs.svelte'
  import Toasts from './lib/components/Toasts.svelte'
  import ShortcutsDialog from './lib/components/ShortcutsDialog.svelte'
  import AboutDialog from './lib/components/AboutDialog.svelte'
  import CheckoutDialog from './lib/components/CheckoutDialog.svelte'
  import CloneDialog from './lib/components/CloneDialog.svelte'
  import GitHubAccountDialog from './lib/components/GitHubAccountDialog.svelte'
  import SignInDialog from './lib/components/SignInDialog.svelte'
  import BranchDialog from './lib/components/BranchDialog.svelte'
  import FileOpsDialog from './lib/components/FileOpsDialog.svelte'
  import { fileDialog } from './lib/file-ops.svelte'
  import SvnDialog from './lib/components/SvnDialog.svelte'
  import PropsDialog from './lib/components/PropsDialog.svelte'
  import { svnDialog } from './lib/svn-ops.svelte'
  import RevisionInfoDialog from './lib/components/RevisionInfoDialog.svelte'
  import { revInfoDialog } from './lib/rev-info.svelte'
  import { refDialog } from './lib/ref-actions.svelte'
  import StashDialog from './lib/components/StashDialog.svelte'
  import GitExtrasDialog from './lib/components/GitExtrasDialog.svelte'
  import { extras } from './lib/git-extras.svelte'
  import { stashState } from './lib/stash.svelte'
  import HistoryDialog from './lib/components/HistoryDialog.svelte'
  import { historyDialog, rebaseDialog } from './lib/history-edit.svelte'
  import InteractiveRebaseDialog from './lib/components/InteractiveRebaseDialog.svelte'
  import CommandPalette from './lib/components/CommandPalette.svelte'
  import ActivityLog from './lib/components/ActivityLog.svelte'
  import { signIn } from './lib/auth.svelte'
  import { commitReview } from './lib/commit-review.svelte'
  import SplitPane from './lib/components/SplitPane.svelte'
  import ProjectsPanel from './lib/components/ProjectsPanel.svelte'
  import { loadProjects, projects, touchMru } from './lib/projects.svelte'
  import { wireConsoleToExplorer } from './lib/console-explorer'

  let ready = $state(false)

  // Only the most recently visited repo tabs keep their views mounted (diff editors, history
  // lists); others are unmounted and rebuilt from the per-repo stores when shown again.
  const KEEP_MOUNTED = 3
  let recent = $state<string[]>([])
  $effect(() => {
    const id = ui.activeId
    if (id) untrack(() => ((recent = mruTouch(recent, id, KEEP_MOUNTED)), touchMru(id)))
  })
  /** List navigation: the Projects panel replaces the tab bar (ui.tabs stays the open-repo truth). */
  const listNav = $derived(projects.nav === 'list')
  const mounted = $derived(new Set(recent))
  let modal = $state<'shortcuts' | 'about' | 'checkout' | 'clone' | 'github' | 'activity' | null>(null)

  host.showShortcuts = () => (modal = 'shortcuts')
  host.showAbout = () => (modal = 'about')
  let checkoutUrl = $state('')
  host.showCheckout = (url = '') => ((checkoutUrl = url), (modal = 'checkout'))
  let cloneSource = $state('url')
  host.showClone = (source = 'url') => ((cloneSource = source), (modal = 'clone'))
  host.showGitHubAccount = () => (modal = 'github')
  host.showActivity = () => (modal = 'activity')
  let paletteMode = $state<'commands' | 'branches' | 'projects' | null>(null)
  host.showPalette = (m = 'commands') => (paletteMode = m)
  // One list of every dialog store: a dialog missing here would let global shortcuts and Alt menus fire
  // underneath it. Add new dialog stores here (and nowhere else).
  const openDialogs: Array<() => unknown> = [
    () => modal,
    () => paletteMode,
    () => commitReview.repoId,
    () => signIn.current,
    () => refDialog.current,
    () => svnDialog.current,
    () => stashState.dialog,
    () => historyDialog.current,
    () => rebaseDialog.current,
    () => fileDialog.current,
    () => extras.dialog,
    () => revInfoDialog.current,
  ]
  host.modalOpen = () => openDialogs.some((d) => d() != null)

  wireConsoleToExplorer()
  applyStoredZoom()

  onMount(() => {
    void loadProjects()
    startApp().finally(() => (ready = true))
  })

  // All app shortcuts live in lib/commands.ts (shared with the menu bar).
  function onKey(e: KeyboardEvent) {
    handleShortcut(e)
  }
</script>

<svelte:window onkeydown={onKey} />

<div class="flex h-full flex-col bg-surface-0 text-fg">
  <TitleBar />
  {#if !listNav}<TabBar />{/if}
  {#if listNav}
    <!-- Temporary host of the Projects panel until the dock layout owns it. -->
    <div class="min-h-0 flex-1 border-t border-line">
      <SplitPane name="projects" initial={260} min={180}>
        {#snippet a()}<ProjectsPanel />{/snippet}
        {#snippet b()}{@render workspace()}{/snippet}
      </SplitPane>
    </div>
  {:else}
    {@render workspace()}
  {/if}
</div>

{#snippet workspace()}
  <div class="relative h-full min-h-0 flex-1">
    {#if ui.tabs.length === 0}
      {#if ready}<Welcome />{/if}
    {:else}
      {#each ui.tabs as repo (repo.id)}
        {@const ids = tabDomIds(repo.id)}
        <div
          class="absolute inset-0 {repo.id === ui.activeId ? '' : 'hidden'}"
          role="tabpanel"
          id={ids.panel}
          aria-labelledby={listNav ? undefined : ids.tab}
          aria-label={listNav ? repo.name : undefined}
          hidden={repo.id !== ui.activeId}
        >
          {#if repo.id === ui.activeId || mounted.has(repo.id)}
            <RepoView {repo} />
          {/if}
        </div>
      {/each}
    {/if}
  </div>
{/snippet}

{#if modal === 'shortcuts'}<ShortcutsDialog onclose={() => (modal = null)} />{/if}
{#if modal === 'about'}<AboutDialog onclose={() => (modal = null)} />{/if}
{#if modal === 'checkout'}<CheckoutDialog initialUrl={checkoutUrl} onclose={() => (modal = null)} />{/if}
{#if modal === 'clone'}<CloneDialog initialSource={cloneSource} onclose={() => (modal = null)} />{/if}
{#if modal === 'github'}<GitHubAccountDialog onclose={() => (modal = null)} />{/if}
{#if paletteMode}<CommandPalette mode={paletteMode} onclose={() => (paletteMode = null)} />{/if}
{#if modal === 'activity'}<ActivityLog onclose={() => (modal = null)} />{/if}
{#if refDialog.current}
  {#key refDialog.current}<BranchDialog request={refDialog.current} onclose={() => (refDialog.current = null)} />{/key}
{/if}
{#if fileDialog.current}
  {@const fr = ui.tabs.find((r) => r.id === fileDialog.current?.repoId)}
  {#if fr}{#key fileDialog.current}<FileOpsDialog repo={fr} request={fileDialog.current} onclose={() => (fileDialog.current = null)} />{/key}{/if}
{/if}
{#if svnDialog.current}
  {@const vr = ui.tabs.find((r) => r.id === svnDialog.current?.repoId)}
  {#if vr}{#key svnDialog.current}{#if svnDialog.current.mode === 'props'}<PropsDialog repo={vr} request={svnDialog.current} onclose={() => (svnDialog.current = null)} />{:else}<SvnDialog repo={vr} request={svnDialog.current} onclose={() => (svnDialog.current = null)} />{/if}{/key}{/if}
{/if}
{#if revInfoDialog.current}
  {@const rv = ui.tabs.find((r) => r.id === revInfoDialog.current?.repoId)}
  {#if rv}{#key revInfoDialog.current}<RevisionInfoDialog repo={rv} request={revInfoDialog.current} onclose={() => (revInfoDialog.current = null)} />{/key}{/if}
{/if}
{#if historyDialog.current}
  {@const hr = ui.tabs.find((r) => r.id === historyDialog.current?.repoId)}
  {#if hr}{#key historyDialog.current}<HistoryDialog repo={hr} request={historyDialog.current} onclose={() => (historyDialog.current = null)} />{/key}{/if}
{/if}
{#if rebaseDialog.current}
  {@const rr = ui.tabs.find((r) => r.id === rebaseDialog.current?.repoId)}
  {#if rr}{#key rebaseDialog.current}<InteractiveRebaseDialog repo={rr} request={rebaseDialog.current} onclose={() => (rebaseDialog.current = null)} />{/key}{/if}
{/if}
{#if stashState.dialog}
  {@const sr = ui.tabs.find((r) => r.id === stashState.dialog?.repoId)}
  {#if sr}{#key stashState.dialog}<StashDialog repo={sr} onclose={() => (stashState.dialog = null)} />{/key}{/if}
{/if}
{#if extras.dialog}
  {@const xr = ui.tabs.find((r) => r.id === extras.dialog?.repoId)}
  {#if xr}{#key extras.dialog}<GitExtrasDialog repo={xr} request={extras.dialog} onclose={() => (extras.dialog = null)} />{/key}{/if}
{/if}
{#if signIn.current}
  {#key signIn.current}<SignInDialog request={signIn.current} />{/key}
{/if}
<Dialogs />
<Toasts />
