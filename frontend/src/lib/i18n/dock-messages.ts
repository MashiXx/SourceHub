// Texts of the dock layout (panel titles and landmarks, empty states, layout notices).
// Spread into the dictionaries of messages.ts (vi + en keep the same keys: see i18n.test.ts).
export const dockVi: Record<string, string> = {
  'dock.aria': 'Vùng làm việc',
  'dock.panel.projects': 'Dự án',
  'dock.panel.sidebar': 'Điều hướng',
  'dock.panel.changes': 'Thay đổi',
  'dock.panel.diff': 'Diff',
  'dock.panel.history': 'Lịch sử',
  'dock.panel.commit-detail': 'Chi tiết commit',
  'dock.panel.dirs': 'Thư mục',
  'dock.panel.files': 'Tệp',
  'dock.panel.console': 'Console',
  'dock.landmark': 'Khung {name}',
  'dock.hidePanel': 'Ẩn khung {name}',
  'dock.noRepo': 'Mở một dự án để dùng khung này',
  'dock.noExplorer': 'Loại repo này không có explorer',
  'dock.layoutReset': 'Không dùng được bố cục đã lưu — đã chuyển về bố cục Cổ điển',
  'dock.saveFailed': 'Không lưu được bố cục',
}

export const dockEn: Record<string, string> = {
  'dock.aria': 'Workspace',
  'dock.panel.projects': 'Projects',
  'dock.panel.sidebar': 'Navigation',
  'dock.panel.changes': 'Changes',
  'dock.panel.diff': 'Diff',
  'dock.panel.history': 'History',
  'dock.panel.commit-detail': 'Commit details',
  'dock.panel.dirs': 'Folders',
  'dock.panel.files': 'Files',
  'dock.panel.console': 'Console',
  'dock.landmark': '{name} panel',
  'dock.hidePanel': 'Hide the {name} panel',
  'dock.noRepo': 'Open a project to use this panel',
  'dock.noExplorer': 'This kind of repository has no explorer',
  'dock.layoutReset': 'The saved layout could not be used — switched to the Classic layout',
  'dock.saveFailed': 'Could not save the layout',
}
