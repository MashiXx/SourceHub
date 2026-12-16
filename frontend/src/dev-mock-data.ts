// Realistic file contents for the mock diff viewer (old → new), keyed by path. Each pair has
// several hunks with added, deleted and changed lines so screenshots show real code.
const goOld = `// Package app is the Wails-bound service the frontend calls.
package app

import (
	"context"
	"fmt"
	"log"
	"path/filepath"
	"sync"
	"time"

	"sourcehub/internal/apperr"
	"sourcehub/internal/settings"
	"sourcehub/internal/vcs"
)

const (
	readTimeout  = 30 * time.Second
	writeTimeout = 5 * time.Minute
)

// App holds the open repositories and the user settings.
type App struct {
	ctx      context.Context
	mu       sync.Mutex
	repos    map[string]vcs.Repo
	settings *settings.Store
}

// New creates the service; Startup wires the Wails context later.
func New(store *settings.Store) *App {
	return &App{repos: map[string]vcs.Repo{}, settings: store}
}

func (a *App) repo(id string) (vcs.Repo, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	r, ok := a.repos[id]
	if !ok {
		return nil, apperr.New("repo_not_open")
	}
	return r, nil
}

// OpenRepo opens the working copy at path and remembers it in the recent list.
func (a *App) OpenRepo(path string) (RepoInfo, error) {
	root, err := filepath.Abs(path)
	if err != nil {
		return RepoInfo{}, err
	}
	r, err := vcs.Open(root)
	if err != nil {
		return RepoInfo{}, fmt.Errorf("open %s: %w", root, err)
	}
	id := repoID(root)
	a.mu.Lock()
	a.repos[id] = r
	a.mu.Unlock()
	a.settings.AddRecent(root, r.Kind())
	log.Printf("opened %s", root)
	return RepoInfo{ID: id, Name: filepath.Base(root), Root: root, Kind: r.Kind()}, nil
}

// CloseRepo forgets the repository; its watcher stops with it.
func (a *App) CloseRepo(id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.repos, id)
	return nil
}

// Status returns the working-tree status of the repository.
func (a *App) Status(id string) (vcs.Status, error) {
	r, err := a.repo(id)
	if err != nil {
		return vcs.Status{}, err
	}
	ctx, cancel := context.WithTimeout(a.ctx, readTimeout)
	defer cancel()
	return r.Status(ctx)
}

// Stage adds the given paths to the index.
func (a *App) Stage(id string, paths []string) error {
	r, err := a.repo(id)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(a.ctx, writeTimeout)
	defer cancel()
	return r.Stage(ctx, paths)
}
`

const goNew = `// Package app is the Wails-bound service the frontend calls.
package app

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"sync"
	"time"

	"sourcehub/internal/apperr"
	"sourcehub/internal/settings"
	"sourcehub/internal/vcs"
	"sourcehub/internal/watch"
)

const (
	readTimeout   = 60 * time.Second
	writeTimeout  = 5 * time.Minute
	watchDebounce = 400 * time.Millisecond
)

// App holds the open repositories and the user settings.
type App struct {
	ctx      context.Context
	mu       sync.Mutex
	repos    map[string]*openRepo
	settings *settings.Store
}

// openRepo is one open instance of a repository and its file watcher.
type openRepo struct {
	vcs.Repo
	watcher    *watch.Watcher
	generation int
}

// New creates the service; Startup wires the Wails context later.
func New(store *settings.Store) *App {
	return &App{repos: map[string]*openRepo{}, settings: store}
}

func (a *App) repo(id string) (*openRepo, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	r, ok := a.repos[id]
	if !ok {
		return nil, errRepoNotOpen
	}
	return r, nil
}

// OpenRepo opens the working copy at path and remembers it in the recent list.
func (a *App) OpenRepo(path string) (RepoInfo, error) {
	root, err := filepath.Abs(path)
	if err != nil {
		return RepoInfo{}, err
	}
	r, err := vcs.Open(root)
	if err != nil {
		return RepoInfo{}, fmt.Errorf("open %s: %w", root, err)
	}
	w, err := watch.Start(root, watchDebounce, a.onChange(repoID(root)))
	if err != nil {
		slog.Warn("watcher unavailable", "root", root, "err", err)
	}
	id := repoID(root)
	a.mu.Lock()
	a.repos[id] = &openRepo{Repo: r, watcher: w, generation: a.nextGeneration()}
	a.mu.Unlock()
	a.settings.AddRecent(root, r.Kind())
	slog.Info("repository opened", "root", root, "kind", r.Kind())
	return RepoInfo{ID: id, Name: filepath.Base(root), Root: root, Kind: r.Kind()}, nil
}

// CloseRepo forgets the repository and stops its watcher.
func (a *App) CloseRepo(id string) error {
	a.mu.Lock()
	r := a.repos[id]
	delete(a.repos, id)
	a.mu.Unlock()
	if r != nil && r.watcher != nil {
		return r.watcher.Close()
	}
	return nil
}

// Status returns the working-tree status of the repository.
func (a *App) Status(id string) (vcs.Status, error) {
	r, err := a.repo(id)
	if err != nil {
		return vcs.Status{}, err
	}
	ctx, cancel := context.WithTimeout(a.ctx, readTimeout)
	defer cancel()
	return r.Status(ctx)
}

// Stage adds the given paths to the index.
func (a *App) Stage(id string, paths []string) error {
	r, err := a.repo(id)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(a.ctx, writeTimeout)
	defer cancel()
	return r.Stage(ctx, paths)
}
`

const svelteOld = `<script lang="ts">
  import { onMount } from 'svelte'
  import TitleBar from './lib/components/TitleBar.svelte'
  import TabBar from './lib/components/TabBar.svelte'
  import RepoView from './lib/components/RepoView.svelte'
  import Welcome from './lib/components/Welcome.svelte'
  import Toasts from './lib/components/Toasts.svelte'
  import { ui, restoreTabs } from './lib/state.svelte'

  let ready = false

  onMount(async () => {
    await restoreTabs()
    ready = true
  })

  function onKey(e: KeyboardEvent) {
    if (e.ctrlKey && e.key === 'w') {
      e.preventDefault()
      closeActiveTab()
    }
  }
</script>

<svelte:window on:keydown={onKey} />

<div class="flex h-full flex-col bg-surface-0 text-fg">
  <TitleBar />
  <TabBar />
  <div class="relative min-h-0 flex-1">
    {#if !ready}
      <div class="grid h-full place-items-center text-muted">Loading…</div>
    {:else if ui.tabs.length === 0}
      <Welcome />
    {:else}
      {#each ui.tabs as repo (repo.id)}
        <div class="absolute inset-0" class:hidden={repo.id !== ui.activeId}>
          <RepoView {repo} />
        </div>
      {/each}
    {/if}
  </div>
  <Toasts />
</div>
`

const svelteNew = `<script lang="ts">
  import { onMount } from 'svelte'
  import TitleBar from './lib/components/TitleBar.svelte'
  import TabBar from './lib/components/TabBar.svelte'
  import RepoView from './lib/components/RepoView.svelte'
  import Welcome from './lib/components/Welcome.svelte'
  import Toasts from './lib/components/Toasts.svelte'
  import Dialogs from './lib/components/Dialogs.svelte'
  import { ui, restoreTabs } from './lib/state.svelte'
  import { runShortcut } from './lib/commands'
  import { t } from './lib/i18n/index.svelte'

  let ready = $state(false)

  onMount(async () => {
    await restoreTabs()
    ready = true
  })

  function onKey(e: KeyboardEvent) {
    if (runShortcut(e)) e.preventDefault()
  }
</script>

<svelte:window onkeydown={onKey} />

<div class="flex h-full flex-col bg-surface-0 text-fg">
  <TitleBar />
  <TabBar />
  <div class="relative min-h-0 flex-1">
    {#if !ready}
      <div class="grid h-full place-items-center text-muted">{t('common.loading')}</div>
    {:else if ui.tabs.length === 0}
      <Welcome />
    {:else}
      {#each ui.tabs as repo (repo.id)}
        <div class="absolute inset-0" class:hidden={repo.id !== ui.activeId}>
          <RepoView {repo} />
        </div>
      {/each}
    {/if}
  </div>
  <Dialogs />
  <Toasts />
</div>
`

const msgOld = `export const vi = {
  'app.name': 'SourceHub',
  'common.loading': 'Đang tải…',
  'common.cancel': 'Hủy',
  'common.close': 'Đóng',
  'nav.changes': 'Thay đổi cục bộ',
  'nav.history': 'Lịch sử',
  'changes.unstaged': 'Chưa stage',
  'changes.staged': 'Đã stage',
  'changes.stageAll': 'Stage tất cả',
  'changes.unstageAll': 'Bỏ stage tất cả',
  'commit.placeholder': 'Nội dung commit',
  'commit.commit': 'Commit',
  'history.subject': 'Mô tả',
  'history.author': 'Tác giả',
  'history.date': 'Ngày',
} as const
`

const msgNew = `export const vi = {
  'app.name': 'SourceHub',
  'common.loading': 'Đang tải…',
  'common.cancel': 'Hủy',
  'common.close': 'Đóng',
  'nav.changes': 'Thay đổi cục bộ',
  'nav.changesTip': 'Các tệp đã sửa trong thư mục làm việc',
  'nav.history': 'Lịch sử',
  'nav.historyTip': 'Các commit của nhánh hiện tại',
  'changes.unstaged': 'Chưa stage',
  'changes.staged': 'Đã stage',
  'changes.stageAll': 'Stage tất cả',
  'changes.unstageAll': 'Bỏ stage tất cả',
  'commit.placeholder': 'Nội dung commit',
  'commit.commit': 'Commit',
  'commit.amend': 'Amend commit trước',
  'history.subject': 'Mô tả',
  'history.author': 'Tác giả',
  'history.date': 'Ngày',
  'history.commit': 'Commit',
} as const
`

const tsNew = `// Dev-only fake Wails backend so the UI can run in a plain browser (\`npx vite\`).
// Loaded from main.ts only when import.meta.env.DEV && !window.go.
const q = new URLSearchParams(location.search)
const now = Math.floor(Date.now() / 1000)

const delay = <T>(v: T, ms = 30) => new Promise<T>((r) => setTimeout(() => r(v), ms))

const App = {
  GitInfo: () => delay({ ok: true, version: '2.47.1', error: '' }),
  Status: (id: string) => delay(statuses[id]),
  Branches: (id: string) => delay(branches[id] ?? []),
}

const w = window as any
w.go = { app: { App } }
console.info('[dev-mock] fake Wails backend installed')
export {}
`

const goSumOld = `github.com/bep/debounce v1.2.1 h1:v67fRdBA9UQu2NhLFXrSg0Brw7CexQekrBwDMM8bzeY=
github.com/bep/debounce v1.2.1/go.mod h1:H8yggRPQKLUhUoqrJC1bO2xNya7vanpDl7xR3ISbCJ0=
github.com/fsnotify/fsnotify v1.7.0 h1:8JEhPFa5W2WU7YfeZzPNqzMP6Lwt7L2715Ggo0nosvA=
github.com/fsnotify/fsnotify v1.7.0/go.mod h1:40Bi/Hjc2AVfZrqUvv6KBe0rPF4EoXFlp1SmBkWDCAk=
github.com/go-ole/go-ole v1.3.0 h1:Dt6ye7+vXGIKZ7Xtk4s6/xVdGDQynvom7xCFEdWr6uE=
github.com/go-ole/go-ole v1.3.0/go.mod h1:5LS6F96DhAwUc7C+1HLexzMXY1xGRSryjyPPKW6zv78=
github.com/godbus/dbus/v5 v5.1.0 h1:4KLkAxT3aOY8Li4FRJe/KvhoNFFxo0m6fNuFUO8QJUk=
github.com/godbus/dbus/v5 v5.1.0/go.mod h1:xhWf0FNVPg57R7Z0UbKHbJfkEywrmjJnf7w5xrFpKfA=
github.com/google/uuid v1.3.0 h1:t6JiXgmwXMjEs8VusXIJk2BXHsn+wx8BZdTaoZ5fu7I=
github.com/google/uuid v1.3.0/go.mod h1:TIyPZe4MgqvfeYDBFedMoGGpEw/LqOeaOT+nhxU+yHo=
github.com/wailsapp/wails/v2 v2.9.2 h1:Xb5YRTos1w5N7DTMyYegWaGukCP2fIaX9WF21kPPF2k=
github.com/wailsapp/wails/v2 v2.9.2/go.mod h1:uehvlCwJSFcBq7rMCGfk4rxca67QQGsbg5Nm4m9UnBs=
golang.org/x/net v0.25.0 h1:d/OCCoBEUq33pjydKrGQhw7IlUPI2Oylr+8qLx49kac=
golang.org/x/net v0.25.0/go.mod h1:JkAGAh7GEvH74S6FOH42FLoXpXbE/aqXSrIQjXgsiwM=
golang.org/x/sys v0.20.0 h1:Od9JTbYCk261bKm4M/mw7AklTlFYIa0bIp9BgSm1S8Y=
golang.org/x/sys v0.20.0/go.mod h1:/VUhepiaJMQUp4+oa/7Zr1D23ma6VTLIYjOOTFZPUcA=
`
const goSumNew = goSumOld
  .replace('github.com/fsnotify/fsnotify v1.7.0 h1:8JEhPFa5W2WU7YfeZzPNqzMP6Lwt7L2715Ggo0nosvA=', 'github.com/fsnotify/fsnotify v1.8.0 h1:dAwr6QBTBZIkG8roQaJjGof0pp0EeF+tNV7YBP3F/8M=')
  .replace('github.com/fsnotify/fsnotify v1.7.0/go.mod h1:40Bi/Hjc2AVfZrqUvv6KBe0rPF4EoXFlp1SmBkWDCAk=', 'github.com/fsnotify/fsnotify v1.8.0/go.mod h1:+u4xrv3T4c9yt8mMVvE4dHYIYjjFRnD+H/O5mrTJ1bc=')
  .replace('golang.org/x/sys v0.20.0 h1:Od9JTbYCk261bKm4M/mw7AklTlFYIa0bIp9BgSm1S8Y=\ngolang.org/x/sys v0.20.0/go.mod h1:/VUhepiaJMQUp4+oa/7Zr1D23ma6VTLIYjOOTFZPUcA=\n',
    'golang.org/x/sys v0.28.0 h1:Fksou7UEQUWlKvIdsqzJmUmCX3cZuD2+P3XyyzwMhlA=\ngolang.org/x/sys v0.28.0/go.mod h1:/VUhepiaJMQUp4+oa/7Zr1D23ma6VTLIYjOOTFZPUcA=\ngolang.org/x/text v0.21.0 h1:zyQAAkrwaneQ066sspRyJaG9VNi/YJ1NfzcGB3hZ/qo=\n')

const cOld = `/* main.c — entry point of the legacy report generator. */
#include <stdio.h>
#include <stdlib.h>
#include "config.h"
#include "report.h"

static int verbose = 0;

static void usage(const char *prog)
{
    fprintf(stderr, "usage: %s [-v] <input.csv>\\n", prog);
}

int main(int argc, char **argv)
{
    const char *input = NULL;
    for (int i = 1; i < argc; i++) {
        if (argv[i][0] == '-' && argv[i][1] == 'v')
            verbose = 1;
        else
            input = argv[i];
    }
    if (!input) {
        usage(argv[0]);
        return 1;
    }
    report_t *r = report_load(input);
    if (!r) {
        fprintf(stderr, "cannot read %s\\n", input);
        return 2;
    }
    report_print(r, stdout);
    report_free(r);
    return 0;
}
`
const cNew = cOld
  .replace('static int verbose = 0;', 'static int verbose = 0;\nstatic int max_rows = DEFAULT_MAX_ROWS;')
  .replace('[-v] <input.csv>', '[-v] [-n rows] <input.csv>')
  .replace("            verbose = 1;\n", "            verbose = 1;\n        else if (argv[i][0] == '-' && argv[i][1] == 'n' && i + 1 < argc)\n            max_rows = atoi(argv[++i]);\n")
  .replace('    report_print(r, stdout);', '    if (verbose)\n        fprintf(stderr, "%zu rows loaded\\n", report_rows(r));\n    report_print(r, stdout, max_rows);')

const readmeOld = `Legacy report generator
=======================

Build with "make" on Windows (MinGW) or Linux.

Usage:
    report [-v] input.csv

The output is written to standard output.
`
const readmeNew = readmeOld
  .replace('    report [-v] input.csv\n', '    report [-v] [-n rows] input.csv\n\n    -v       print progress to stderr\n    -n rows  stop after the given number of rows (default 500)\n')

const configHNew = `#ifndef CONFIG_H
#define CONFIG_H

<<<<<<< .mine
#define DEFAULT_MAX_ROWS 500
#define REPORT_TITLE "Monthly report"
||||||| .r1286
#define REPORT_TITLE "Report"
=======
#define DEFAULT_MAX_ROWS 1000
#define REPORT_TITLE "Quarterly report"
>>>>>>> .r1287

#endif
`
const configHOld = `#ifndef CONFIG_H
#define CONFIG_H

#define REPORT_TITLE "Report"

#endif
`

const notesNew = `Ghi chú triển khai — bản 2.1
- Kiểm tra lại cấu hình máy chủ báo cáo trước khi cập nhật.
- Số dòng tối đa mặc định: 500 (xem config.h).
- Liên hệ nhóm vận hành nếu bản build ban đêm lỗi.
`

const untrackedNew = `Danh sách việc cần làm
- Rà soát lại thông báo lỗi tiếng Việt
- Thêm ảnh chụp màn hình cho tài liệu hướng dẫn
- Kiểm tra giao diện ở mức phóng 125% và 150%
`

/** old → new content per path (paths of the mock repos). */
export const mockDiffs: Record<string, { old: string; new: string }> = {
  'internal/app/app.go': { old: goOld, new: goNew },
  'frontend/src/App.svelte': { old: svelteOld, new: svelteNew },
  'frontend/src/dev-mock.ts': { old: '', new: tsNew },
  'frontend/src/lib/i18n/messages.ts': { old: msgOld, new: msgNew },
  'go.sum': { old: goSumOld, new: goSumNew },
  'thư mục/tệp mới.txt': { old: '', new: untrackedNew },
  'src/main.c': { old: cOld, new: cNew },
  'src/config.h': { old: configHOld, new: configHNew },
  'docs/README.txt': { old: readmeOld, new: readmeNew },
  'notes.txt': { old: '', new: notesNew },
  'README.md': { old: '', new: '# new-thing\n\nA fresh repository without commits yet.\n' },
}
