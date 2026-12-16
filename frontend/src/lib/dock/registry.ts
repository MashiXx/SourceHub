// The dock's panels: stable ids (spec §5.4), title keys, the Svelte component of each and the
// i18n key of its landmark label ('' when the component already is a labelled landmark).
import type { Component } from 'svelte'
import type { PanelId } from './layouts'
import ProjectsDockPanel from '../panels/ProjectsDockPanel.svelte'
import SidebarPanel from '../panels/SidebarPanel.svelte'
import ChangesPanel from '../panels/ChangesPanel.svelte'
import DiffPanel from '../panels/DiffPanel.svelte'
import HistoryPanel from '../panels/HistoryPanel.svelte'
import CommitDetailPanel from '../panels/CommitDetailPanel.svelte'
import DirsPanel from '../panels/DirsPanel.svelte'
import FilesPanel from '../panels/FilesPanel.svelte'
import ConsoleDockPanel from '../panels/ConsoleDockPanel.svelte'

export type { PanelId } from './layouts'

export const PANELS: Record<PanelId, { titleKey: string; component: Component; landmark: string }> = {
  projects: { titleKey: 'dock.panel.projects', component: ProjectsDockPanel, landmark: '' },
  sidebar: { titleKey: 'dock.panel.sidebar', component: SidebarPanel, landmark: 'dock.landmark' },
  changes: { titleKey: 'dock.panel.changes', component: ChangesPanel, landmark: 'dock.landmark' },
  diff: { titleKey: 'dock.panel.diff', component: DiffPanel, landmark: 'dock.landmark' },
  history: { titleKey: 'dock.panel.history', component: HistoryPanel, landmark: 'dock.landmark' },
  'commit-detail': { titleKey: 'dock.panel.commit-detail', component: CommitDetailPanel, landmark: 'dock.landmark' },
  dirs: { titleKey: 'dock.panel.dirs', component: DirsPanel, landmark: 'dock.landmark' },
  files: { titleKey: 'dock.panel.files', component: FilesPanel, landmark: 'dock.landmark' },
  console: { titleKey: 'dock.panel.console', component: ConsoleDockPanel, landmark: '' },
}
