<script lang="ts">
  // Hosts the app-wide dockview (spec §5.4): creates it, mounts each panel's Svelte component,
  // restores the saved layout (layouts.json), saves it again after every change (debounced
  // 500 ms) and keeps the dock in step with the app state: the active repo's view (Changes /
  // History / Explorer… activate their panels), the console toggle and the project navigation.
  import { mount, onMount, unmount, untrack } from 'svelte'
  import { createDockview, type DockviewApi, type IContentRenderer, type ITabRenderer } from 'dockview-core'
  import './dockview-core.css'
  import './dock-theme.css'
  import { api, errText } from '../api'
  import { boot, setConsoleOpen, ui, type View } from '../state.svelte'
  import { projects } from '../projects.svelte'
  import { i18n, t } from '../i18n/index.svelte'
  import { toast } from '../toast.svelte'
  import { dock, type DockApiLike } from './dock.svelte'
  import { isPanelId, type PanelId } from './layouts'
  import { PANELS } from './registry'
  import { isHistoryMode, lastHistoryMode, viewPicks } from './keep.svelte'
  import PanelFrame from './PanelFrame.svelte'
  import { setSavedLayouts } from './saved-layouts.svelte'
  import { dockLock } from './lock.svelte'

  let el: HTMLElement
  let ready = $state(false)
  /** Set while the dock is changed to follow the app state (not a user's tab click). */
  let following = 0

  // ------------------------------------------------------------ saving

  const SAVE_MS = 500
  let saveTimer: ReturnType<typeof setTimeout> | undefined
  let saveWarned = false
  function scheduleSave() {
    if (!ready) return
    clearTimeout(saveTimer)
    saveTimer = setTimeout(saveNow, SAVE_MS)
  }
  function saveNow() {
    clearTimeout(saveTimer)
    saveTimer = undefined
    if (!ready || !dock.attached) return
    api.layoutSaveCurrent(JSON.stringify(dock.current())).catch((e) => {
      console.warn('layout save', e)
      if (!saveWarned) toast('error', t('dock.saveFailed'), errText(e))
      saveWarned = true
    })
  }

  // ------------------------------------------------------------ renderers

  function focusPanel(id: PanelId) {
    const root = el?.querySelector<HTMLElement>(`[data-dock-panel="${id}"]`)
    if (!root) return
    const target = [...root.querySelectorAll<HTMLElement>('button, [href], input, select, textarea, [tabindex]:not([tabindex="-1"])')].find(
      (e) => !(e as HTMLButtonElement).disabled && e.offsetParent !== null && !e.closest('[hidden]'),
    )
    ;(target ?? root).focus()
  }

  function contentRenderer(id: PanelId): IContentRenderer {
    const element = document.createElement('div')
    element.className = 'sh-dock-content'
    element.style.height = '100%'
    let comp: ReturnType<typeof mount> | null = null
    const subs: { dispose(): void }[] = []
    return {
      element,
      init(params) {
        comp = mount(PanelFrame, { target: element, props: { id } })
        subs.push(
          params.api.onDidVisibilityChange((e) => {
            dock.sync()
            // A panel of another group "becoming visible" while a group is maximized is no tab click.
            if (e.isVisible && !following && !dock.quiet && ready && (!dock.maximized() || dock.maximized(id))) untrack(() => followTabClick(id))
          }),
        )
      },
      dispose() {
        for (const s of subs) s.dispose()
        if (comp) void unmount(comp)
        comp = null
      },
    }
  }

  function tabRenderer(id: PanelId): ITabRenderer {
    const element = document.createElement('div')
    element.className = 'sh-dock-tab'
    const label = document.createElement('span')
    const close = document.createElement('span')
    close.className = 'sh-dock-tab-close'
    close.setAttribute('aria-hidden', 'true')
    close.innerHTML = '<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M18 6 6 18M6 6l12 12"/></svg>'
    element.append(label, close)
    const subs: { dispose(): void }[] = []
    const setTitle = (s: string) => {
      label.textContent = s
      close.title = t('dock.hidePanel', { name: s })
    }
    // ✕ hides the panel (same as unticking it in View ▸ Panels); Delete on the focused tab too (onTabKey).
    const stop = (e: Event) => e.stopPropagation()
    const onClose = (e: Event) => {
      e.preventDefault()
      e.stopPropagation()
      dock.hide(id)
    }
    close.addEventListener('pointerdown', stop)
    close.addEventListener('mousedown', stop)
    close.addEventListener('click', onClose)
    return {
      element,
      init(params) {
        setTitle(params.title)
        subs.push(params.api.onDidTitleChange((e) => setTitle(e.title)))
      },
      dispose() {
        for (const s of subs) s.dispose()
        close.removeEventListener('pointerdown', stop)
        close.removeEventListener('mousedown', stop)
        close.removeEventListener('click', onClose)
      },
    }
  }

  /** The panel of a dock tab element (dockview sets data-tab-panel-id on every .dv-tab). */
  function tabPanel(target: EventTarget | null): PanelId | null {
    const tab = target instanceof Element ? target.closest<HTMLElement>('.dv-tab') : null
    const id = tab && el.contains(tab) ? tab.dataset.tabPanelId : undefined
    return id && isPanelId(id) ? id : null
  }

  /**
   * Keys on a focused tab, before dockview's tablist sees them (capture phase): dockview closes the
   * panel on Delete *and* Backspace; here Delete hides it (it keeps its spot, like ✕) and Backspace
   * does nothing (too easy to hit by accident).
   */
  function onTabKey(e: KeyboardEvent) {
    if (e.key !== 'Delete' && e.key !== 'Backspace') return
    const id = tabPanel(e.target)
    if (!id || e.ctrlKey || e.altKey || e.metaKey || e.shiftKey) return
    e.preventDefault()
    e.stopPropagation()
    if (e.key === 'Delete' && !dockLock.on) dock.hide(id)
  }

  /** Double-clicking a tab maximizes its group (History/Blame/Graph at full size); again restores. */
  function onTabDblClick(e: MouseEvent) {
    const id = tabPanel(e.target)
    if (!id || (e.target as Element).closest('.sh-dock-tab-close')) return
    e.preventDefault()
    // Groups hidden/shown by maximize/restore must not drive the view; the maximized tab does.
    following++
    try {
      dock.toggleMaximize(id)
    } finally {
      following--
    }
    if (dock.maximized()) followTabClick(id)
  }

  /**
   * Targets whose Esc belongs to them (clearing a field, closing a menu or dialog), never to the dock.
   * Checked on the target and its ancestors.
   */
  const ESC_OWNERS = 'input, textarea, select, [contenteditable]:not([contenteditable="false"]), [role="menu"], [role="menubar"], [role="combobox"], [role="dialog"], [role="alertdialog"], dialog'
  function escOwnedByTarget(t: EventTarget | null): boolean {
    if (!(t instanceof Element)) return false
    return !!t.closest(ESC_OWNERS) || (t instanceof HTMLElement && t.isContentEditable)
  }

  /**
   * Esc inside the dock restores a maximized group — only from the dock chrome or a non-editable
   * panel area: Esc in a field, a menu or a dialog is theirs (unless something in it used the key).
   */
  function onEsc(e: KeyboardEvent) {
    if (e.key !== 'Escape' || e.defaultPrevented || e.ctrlKey || e.altKey || e.metaKey || e.shiftKey) return
    if (escOwnedByTarget(e.target)) return
    following++
    try {
      if (dock.exitMaximized()) e.preventDefault()
    } finally {
      following--
    }
  }

  // ------------------------------------------------------------ app state → dock

  /** Shows the panels of a view (Changes, History, Explorer…). `reveal`: also show hidden ones. */
  function applyView(v: View, reveal: boolean) {
    const want: PanelId[] = v === 'changes' ? ['changes', 'diff'] : v === 'merge' ? ['diff'] : v === 'explorer' ? ['dirs', 'files'] : ['history']
    if (v === 'history' && dock.isVisible('commit-detail')) want.push('commit-detail')
    following++
    try {
      if (dock.maximized()) {
        // A maximized group stays as it is unless a view is picked: then its panel comes up in that
        // group, or — the view lives elsewhere — the dock is restored first.
        if (!reveal) return
        const inside = want.find((id) => dock.maximized(id))
        if (inside) return dock.show(inside)
        dock.exitMaximized()
      }
      // Only bring forward what is not on screen yet, quietly (the view does not follow a tab click),
      // and never hide anything: a view's panels never push the others away.
      for (const id of want) if ((reveal || dock.isVisible(id)) && !dock.isOnScreen(id)) dock.showQuietly(id)
    } finally {
      following--
    }
  }

  /**
   * The view a panel on screen stands for (the repo's current view when it already does — merge in
   * the diff, blame in the history…); null for panels that are no view (navigation, console…).
   */
  function viewOfPanel(id: PanelId, repo: string): View | null {
    const v = ui.view[repo] ?? 'changes'
    if (id === 'changes' || id === 'diff') return v === 'changes' || v === 'merge' ? v : 'changes'
    if (id === 'history' || id === 'commit-detail') return isHistoryMode(v) ? v : (lastHistoryMode[repo] ?? 'history')
    if (id === 'dirs' || id === 'files') return 'explorer'
    return null
  }

  /** A user switched a group to the tab of `id`: the repo's view follows (spec: tabs are the views). */
  function followTabClick(id: PanelId) {
    const repo = ui.activeId
    if (!repo) return
    const next = viewOfPanel(id, repo)
    if (next && next !== (ui.view[repo] ?? 'changes')) ui.view[repo] = next
  }

  /**
   * After a layout is loaded: the active repo's view becomes the one shown up front — the front tab
   * of the active group, else of the first group showing a view — so View ▸ and Ctrl+1/2/3 match
   * the screen. Its panels are already up: the change is not a pick.
   */
  function viewFromLayout(dv: DockviewApi) {
    const repo = ui.activeId
    if (!repo) return
    for (const g of [dv.activeGroup, ...dv.groups]) {
      const id = g?.activePanel?.id
      const v = id && isPanelId(id) ? viewOfPanel(id, repo) : null
      if (!v) continue
      if (v !== (ui.view[repo] ?? 'changes')) {
        shownView[repo] = v
        ui.view[repo] = v
      }
      return
    }
  }

  /** The view each repo's panels were last shown for. */
  const shownView: Record<string, View> = {}
  /** The view picks (pickView) seen per repo: a new pick shows the view's panels even when unchanged. */
  const seenPicks: Record<string, number> = {}
  $effect(() => {
    const repo = ui.activeId
    const v: View = repo ? (ui.view[repo] ?? 'changes') : 'changes'
    const pick = repo ? (viewPicks[repo] ?? 0) : 0
    if (!ready || !repo) return
    untrack(() => {
      const repicked = (seenPicks[repo] ?? 0) !== pick
      seenPicks[repo] = pick
      if (isHistoryMode(v)) lastHistoryMode[repo] = v
      // A view picked for a repo (menu, shortcut, sidebar, console click — also one that switches to
      // that repo) shows its panels even when hidden; merely switching repos only brings the visible
      // ones to the front.
      const picked = (shownView[repo] ?? 'changes') !== v || repicked
      shownView[repo] = v
      applyView(v, picked)
    })
  })

  // Console: ui.consoleOpen (View ▸ Console, Ctrl+Shift+Y) ↔ the console panel.
  $effect(() => {
    const want = ui.consoleOpen
    if (!ready) return
    untrack(() => {
      if (want === dock.isVisible('console')) return
      if (want) dock.show('console')
      else dock.hide('console')
    })
  })

  // Project navigation: the projects panel exists only in list navigation; switching to it shows it.
  let lastNav: string | null = null
  $effect(() => {
    const nav = projects.nav
    if (!ready) return
    untrack(() => {
      if (nav === 'tabs' && dock.isVisible('projects')) dock.hide('projects')
      else if (nav === 'list' && lastNav === 'tabs' && !dock.isVisible('projects')) dock.show('projects', { inactive: true })
      lastNav = nav
    })
  })

  // Layout lock: no drag-and-drop (the sashes still resize) and no ✕ on the tabs (CSS, .dock-locked).
  let dvRef: DockviewApi | null = null
  $effect(() => {
    const on = dockLock.on
    el?.classList.toggle('dock-locked', on)
    dvRef?.updateOptions({ disableDnd: on })
  })

  // Titles follow the UI language.
  $effect(() => {
    void i18n.lang
    if (ready) untrack(() => dock.retitle())
  })

  /** Dock changes the app mirrors: the console flag. */
  function mirror() {
    const c = dock.isVisible('console')
    if (ui.consoleOpen !== c) setConsoleOpen(c)
  }

  /** The stored layout once read ('' = none); restored once the project navigation and the UI language are known too. */
  let fetched = $state<string | undefined>(undefined)
  let attached = $state(false)
  /** layouts.json was corrupt and moved here: said once, after the restore (in the UI language). */
  let backupNote = ''
  const consoleWanted = ui.consoleOpen
  $effect(() => {
    if (ready || !attached || fetched === undefined || !projects.loaded || !boot.settings) return
    const current = fetched
    untrack(() => {
      following++
      try {
        dock.restore(current || null)
        // First run: Classic, plus the console if the earlier session had it open.
        if (!current && consoleWanted) {
          const name = dock.state.active
          dock.show('console', { inactive: true })
          dock.setActive(name) // still "Classic": the console is this session's carry-over, not a change by the user
        }
      } finally {
        following--
      }
      lastNav = projects.nav
      mirror()
      ready = true
      if (backupNote) toast('info', t('dock.layoutsBackup'), backupNote, 12000)
      backupNote = ''
    })
  })

  onMount(() => {
    const dv: DockviewApi = createDockview(el, {
      theme: { name: 'sourcehub', className: 'dockview-theme-sourcehub', colorScheme: undefined },
      createComponent: (o) => contentRenderer(o.name as PanelId),
      defaultTabComponent: 'sh-tab',
      createTabComponent: (o) => (isPanelId(o.id) ? tabRenderer(o.id) : undefined),
      disableFloatingGroups: true,
      proportionalLayout: false,
      singleTabMode: 'default',
      disableDnd: dockLock.on,
    })
    dvRef = dv
    el.classList.toggle('dock-locked', dockLock.on)
    dock.attach(dv as unknown as DockApiLike, {
      title: (id) => t(PANELS[id].titleKey),
      focusPanel,
      notify: () => toast('info', t('dock.layoutReset')),
      changed: () => {
        mirror()
        scheduleSave()
      },
      // Classic & co: the projects panel only in list navigation (and shown there); the view follows.
      loaded: (preset) => {
        following++
        try {
          if (projects.nav === 'tabs') dock.hide('projects')
          else if (preset) dock.show('projects', { inactive: true })
          viewFromLayout(dv)
        } finally {
          following--
        }
      },
    })
    const subs = [
      dv.onDidLayoutChange(() => {
        dock.rememberSpots()
        dock.sync()
        mirror()
        scheduleSave()
      }),
      dv.onDidRemovePanel((p) => dock.panelRemoved(p.id)),
    ]
    el.addEventListener('keydown', onTabKey, true)
    el.addEventListener('keydown', onEsc)
    el.addEventListener('dblclick', onTabDblClick)
    attached = true
    api
      .layoutsLoad()
      .then(
        (l) => {
          // layouts.json was corrupt and moved aside: say so once (its named layouts are in the backup).
          backupNote = l?.backup ?? ''
          setSavedLayouts(l?.saved)
          return l?.current ?? ''
        },
        () => '',
      )
      .then((current) => (fetched = current))
    const flush = () => {
      if (saveTimer) saveNow()
    }
    window.addEventListener('beforeunload', flush)
    return () => {
      window.removeEventListener('beforeunload', flush)
      el.removeEventListener('keydown', onTabKey, true)
      el.removeEventListener('keydown', onEsc)
      el.removeEventListener('dblclick', onTabDblClick)
      flush()
      for (const s of subs) s.dispose()
      dock.detach()
      dvRef = null
      dv.dispose()
    }
  })

</script>

<!-- The working area (the old <main> card): every dock panel lives in it. -->
<main bind:this={el} class="dock-host h-full w-full" aria-label={t('dock.aria')}></main>

<style>
  .dock-host {
    position: relative;
    overflow: hidden;
  }
</style>
