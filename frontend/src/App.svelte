<script lang="ts">
  import { onMount, untrack } from 'svelte'
  import { tabDomIds } from './lib/tabs'
  import { startRemoteWatch } from './lib/remote-watch.svelte'
  import { setConsoleOpen, startApp, ui } from './lib/state.svelte'
  import { applyStoredZoom, handleShortcut, host, type PaletteMode } from './lib/commands'
  import TitleBar from './lib/components/TitleBar.svelte'
  import TabBar from './lib/components/TabBar.svelte'
  import Welcome from './lib/components/Welcome.svelte'
  import AppBar from './lib/components/AppBar.svelte'
  import StatusBar from './lib/components/StatusBar.svelte'
  import OperationBanner from './lib/components/OperationBanner.svelte'
  import DockHost from './lib/dock/DockHost.svelte'
  import { keptRepos, touchKept } from './lib/dock/keep.svelte'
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
  import LayoutDialog from './lib/components/LayoutDialog.svelte'
  import { closeLayoutDialog, layoutStore } from './lib/dock/saved-layouts.svelte'
  import type { PanelId } from './lib/dock/layouts'
  import ActivityLog from './lib/components/ActivityLog.svelte'
  import { signIn } from './lib/auth.svelte'
  import { commitReview } from './lib/commit-review.svelte'
  import SplitPane from './lib/components/SplitPane.svelte'
  import ProjectsPanel from './lib/components/ProjectsPanel.svelte'
  import { loadProjects, projects, touchMru } from './lib/projects.svelte'
  import { wireConsoleToExplorer } from './lib/console-explorer'
  import ConsolePanel from './lib/components/ConsolePanel.svelte'
  import { t } from './lib/i18n/index.svelte'

  let ready = $state(false)

  // Only the most recently visited repos keep their views mounted (see dock/keep.svelte.ts).
  $effect(() => {
    const id = ui.activeId
    if (id) untrack(() => (touchKept(id), touchMru(id)))
  })
  /** List navigation: the Projects panel replaces the tab bar (ui.tabs stays the open-repo truth). */
  const listNav = $derived(projects.nav === 'list')
  const active = $derived(ui.tabs.find((r) => r.id === ui.activeId))
  const activeIds = $derived(active ? tabDomIds(active.id) : null)
  let modal = $state<'shortcuts' | 'about' | 'checkout' | 'clone' | 'github' | 'activity' | null>(null)

  host.showShortcuts = () => (modal = 'shortcuts')
  host.showAbout = () => (modal = 'about')
  let checkoutUrl = $state('')
  host.showCheckout = (url = '') => ((checkoutUrl = url), (modal = 'checkout'))
  let cloneSource = $state('url')
  host.showClone = (source = 'url') => ((cloneSource = source), (modal = 'clone'))
  host.showGitHubAccount = () => (modal = 'github')
  host.showActivity = () => (modal = 'activity')
  let paletteMode = $state<PaletteMode | null>(null)
  let palettePanel = $state<PanelId | undefined>(undefined)
  host.showPalette = (m = 'commands', panel) => ((palettePanel = panel), (paletteMode = m))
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
    () => layoutStore.dialog,
  ]
  host.modalOpen = () => openDialogs.some((d) => d() != null)

  wireConsoleToExplorer()
  applyStoredZoom()

  onMount(() => {
    void loadProjects()
    startApp().finally(() => (ready = true))
    return startRemoteWatch()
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
  <div class="relative min-h-0 flex-1">
    <!-- The workspace: the active repo's toolbar, then the app-wide dock (spec §5.4). It stays mounted
         (and sized) while no repo is open; the welcome screen covers it then. -->
    <div
      class="absolute inset-0 flex flex-col {active ? '' : 'invisible'}"
      role="tabpanel"
      id={activeIds?.panel}
      aria-labelledby={active && !listNav ? activeIds?.tab : undefined}
      aria-label={active && listNav ? active.name : undefined}
      inert={!active}
      aria-hidden={active ? undefined : 'true'}
    >
      {#each keptRepos() as repo (repo.id)}
        <div class="fade-in shrink-0 {repo.id === ui.activeId ? '' : 'hidden'}" hidden={repo.id !== ui.activeId}>
          <AppBar {repo} />
          <OperationBanner {repo} />
        </div>
      {/each}
      <div class="min-h-0 flex-1 border-t border-line">
        <DockHost />
      </div>
      {#if active}<StatusBar repo={active} />{/if}
    </div>
    {#if !active}
      <!-- No repo open: the dock is hidden, so View ▸ Console (Ctrl+Shift+Y) shows the console under the
           welcome screen instead (clone / checkout output arrives before their repo is open). -->
      <div class="absolute inset-0 bg-surface-0" data-welcome-area>
        <SplitPane name="welcome-console" direction="v" sized="b" initial={220} min={120} solo={!ui.consoleOpen} label={t('split.console-height')}>
          {#snippet a()}
            {#if listNav}
              <div class="h-full border-t border-line">
                <SplitPane name="projects" initial={260} min={180}>
                  {#snippet a()}<ProjectsPanel />{/snippet}
                  {#snippet b()}{#if ready}<Welcome />{/if}{/snippet}
                </SplitPane>
              </div>
            {:else if ready}
              <Welcome />
            {/if}
          {/snippet}
          {#snippet b()}<ConsolePanel onclose={() => setConsoleOpen(false)} />{/snippet}
        </SplitPane>
      </div>
    {/if}
  </div>
</div>

{#if modal === 'shortcuts'}<ShortcutsDialog onclose={() => (modal = null)} />{/if}
{#if modal === 'about'}<AboutDialog onclose={() => (modal = null)} />{/if}
{#if modal === 'checkout'}<CheckoutDialog initialUrl={checkoutUrl} onclose={() => (modal = null)} />{/if}
{#if modal === 'clone'}<CloneDialog initialSource={cloneSource} onclose={() => (modal = null)} />{/if}
{#if modal === 'github'}<GitHubAccountDialog onclose={() => (modal = null)} />{/if}
{#if paletteMode}<CommandPalette mode={paletteMode} panel={palettePanel} onclose={() => (paletteMode = null)} />{/if}
{#if layoutStore.dialog}{#key layoutStore.dialog}<LayoutDialog mode={layoutStore.dialog.mode} onclose={closeLayoutDialog} />{/key}{/if}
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
