# Codex review 6

Overall visual score: **6.4/10**

| Area | Light | Dark | Expected after fixes |
|---|---:|---:|---:|
| Overall visual design | 6.0 | 6.8 | 7.6 / 8.0 |
| Files state legibility | 5.2 | 5.8 | 8.0 / 8.0 |
| Console readability | 5.6 | 6.2 | 7.8 / 8.0 |
| Folders tree clarity | 5.4 | 5.9 | 7.8 / 8.0 |
| Layout / hierarchy | 6.0 | 6.7 | 7.5 / 7.8 |

The dark theme has better separation and contrast, but both themes rely too heavily on small colour changes and thin separators. Light mode remains especially flat and clinical.

## A. Files states are too similar

Root causes:

- `ExplorerFiles.svelte:117-125` maps multiple states to the same colour:
  - `modified` and `replaced` → amber
  - `deleted`, `missing`, and `conflicted` → red
  - `untracked` → muted text
  - `not here yet` falls through to muted text
- `ExplorerFiles.svelte:438` renders only text; there is no status glyph or shape.
- `ExplorerFiles.svelte:698-717` gives every filter chip the same neutral border and selected treatment.
- `explorer-filter.ts:25,54-76` groups several distinct statuses under one filter, but the UI does not explain that grouping.

The current text colours do meet normal-text contrast on the row background:

| State colour | Dark row `#1e2228` | Light row `#fdfdfc` |
|---|---:|---:|
| Added | 7.87:1 | 6.04:1 |
| Modified | 8.03:1 | 5.66:1 |
| Deleted / conflicted | 6.78:1 | 6.21:1 |
| Renamed | 6.95:1 | 6.15:1 |
| Untracked / muted | 6.42:1 | 6.69:1 |
| Changed on server / accent | 6.57:1 | 5.88:1 |

The problem is semantic separation, not insufficient text contrast. The chip borders are weak: `--chip-border` is only **1.57:1** in dark mode and **1.40:1** in light mode against `--surface-1`.

Fix:

Create a state metadata map with both a colour and a non-colour glyph:

```ts
const stateMeta = {
  unchanged: { color: 'var(--text-muted)', glyph: '✓' },
  modified: { color: 'var(--modified)', glyph: '~' },
  replaced: { color: 'var(--modified)', glyph: '↻' },
  added: { color: 'var(--added)', glyph: '+' },
  untracked: { color: 'var(--untracked)', glyph: '?' },
  ignored: { color: 'var(--text-muted)', glyph: '⊘' },
  missing: { color: 'var(--deleted)', glyph: '−' },
  deleted: { color: 'var(--deleted)', glyph: '−' },
  conflicted: { color: 'var(--conflict)', glyph: '!' },
  renamed: { color: 'var(--renamed)', glyph: '→' },
  none: { color: 'var(--accent)', glyph: '⇢' },
}
```

Render the glyph before the state label in `ExplorerFiles.svelte:438`, with `aria-hidden="true"` and the full state still available as text.

Add state-specific chip styling:

```css
.stbtn[data-state="modified"] { --state: var(--modified); }
.stbtn[data-state="added"] { --state: var(--added); }
.stbtn[data-state="untracked"] { --state: var(--untracked); }
.stbtn[data-state="ignored"] { --state: var(--text-muted); }
.stbtn[data-state="missing"] { --state: var(--deleted); }
.stbtn[data-state="conflicted"] { --state: var(--conflict); }
.stbtn[data-state="remote"] { --state: var(--accent); }

.stbtn {
  border-color: color-mix(in srgb, var(--state, var(--border-strong)) 70%, var(--border));
}

.stbtn.on {
  border-color: var(--state);
  background: color-mix(in srgb, var(--state) 14%, var(--surface-1));
  color: var(--text);
}
```

Use a separate glyph for `replaced`, `renamed`, and `conflicted` even when their colours remain shared. This preserves the existing contrast values while making the statuses distinguishable for colour-blind users.

## B. Console separators are too heavy

Root cause: `ConsolePanel.svelte:177-180`.

Every command row receives both:

```css
border-top: 1px solid var(--border);
background: var(--surface-2);
```

This creates repeated full-width bands in the screenshots. The issue is amplified by the console’s fixed 20px rows at `ConsolePanel.svelte:36`.

Fix:

Remove the band and rule:

```css
.row.cmd {
  border-top: 0;
  background: transparent;
  font-weight: 600;
}
```

Keep command identity through the bold command text, timestamp, and repository pill. If grouping still needs separation, add only a small vertical rhythm change in the row renderer rather than a full-width border:

```css
.row.cmd {
  padding-top: 2px;
}
```

If row heights must remain fixed for virtualization, use a very low-contrast inset mark instead:

```css
.row.cmd {
  box-shadow: inset 0 1px 0 color-mix(in srgb, var(--border) 35%, transparent);
}
```

Do not combine this with `background: var(--surface-2)`.

## C. Folders tree is difficult to parse

Root causes:

- `ExplorerDirs.svelte:140` uses indentation only: `padding-left: 6 + depth * 16px`.
- There are no vertical indent guides, so nested folders visually flatten into a list.
- `ExplorerDirs.svelte:156-161` combines chevron, folder icon, name, count, and a small dot with no clear grouping.
- The count `"(n)"` is visually ambiguous: it could mean child folders, files, or changed files.
- `ExplorerDirs.svelte:161` uses only a circular dot for changed state, which is colour-dependent.
- The root row is rendered like an ordinary folder, although it represents the repository and is the current selection context.

Fix:

Add explicit depth information:

```svelte
style="--depth: {r.depth}; padding-left: {6 + r.depth * 16}px"
```

Add guides for each ancestor depth, for example by rendering guide spans before the chevron:

```svelte
{#each Array(r.depth) as _}
  <span class="tree-guide" aria-hidden="true"></span>
{/each}
```

```css
.tree-guide {
  width: 16px;
  height: 100%;
  flex: 0 0 16px;
  border-left: 1px solid color-mix(in srgb, var(--border-strong) 45%, transparent);
}
```

Replace the changed dot with a shape containing a glyph:

```svelte
{#if r.node.changed}
  <span class="changed-mark" title={t('explorer.dirChanged')} aria-label={t('explorer.dirChanged')}>!</span>
{/if}
```

```css
.changed-mark {
  display: grid;
  width: 14px;
  height: 14px;
  place-items: center;
  border: 1px solid var(--modified);
  border-radius: 999px;
  color: var(--modified);
  font-size: 10px;
  font-weight: 700;
}
```

Make the count explicitly file-oriented instead of relying on parentheses:

```svelte
<span class="tree-count" title={t('explorer.dirCount', { name: label(r), n: r.node.count })}>
  {r.node.count}
</span>
```

Use a stronger root treatment:

```css
.drow.root {
  font-weight: 600;
  border-bottom: 1px solid var(--border);
}
```

Apply `class:root={r.depth === 0}` and preserve the selected background. The repository root should read as a heading/context row, not merely the first folder.

## Other issues costing points

1. **Very weak structural borders**

   `--border` is only **1.31:1** against dark `--surface-1` and **1.29:1** against light `--surface-1`. This is acceptable for subtle decoration but too weak for every panel boundary.

   Fix: reserve `--border` for low-priority separators and use `--border-strong` for the Files header, tree root boundary, and console toolbar boundary.

2. **Small, dense controls**

   The Files chips use `11.5px` text and 22px height at `ExplorerFiles.svelte:699-707`. The screenshots show many chips competing in one toolbar row.

   Fix: use 24–26px chip height, 12px text, and group secondary filters below the state filters when wrapping.

3. **Empty table columns create visual dead space**

   The Files table shows `Remote State`, `Last Rev`, and `Relative Directory` even when many cells are empty. This weakens hierarchy, especially in the dark screenshot.

   Fix: reduce empty-column emphasis with muted headers, or hide columns with no meaningful data for the active repository type.

4. **Console toolbar has too many equally weighted controls**

   `ConsolePanel.svelte:124-150` places search, Clear, Follow, Background, scope, and close controls on one line. The toolbar competes with the log content.

   Fix: make Clear and Close icon-only, keep Follow and scope prominent, and visually group the background-command toggle with the scope control.

5. **Selection and focus are visually similar**

   Files use a blue selected fill at `ExplorerFiles.svelte:682-687` and a blue inset focus bar. The distinction is present but subtle.

   Fix: keep the selected fill and use a 2px `--focus-ring` outline for keyboard focus, rather than another inset accent bar.

## Re-score after fixes

Overall visual score: **7.6/10**

| Area | Light | Dark | Expected after fixes |
|---|---:|---:|---:|
| Overall visual design | 7.4 (+1.4) | 7.8 (+1.0) | 7.6 / 8.0 |
| Files state legibility | 8.0 (+2.8) | 8.3 (+2.5) | 8.0 / 8.0 |
| Console readability | 7.5 (+1.9) | 7.8 (+1.6) | 7.8 / 8.0 |
| Folders tree clarity | 7.6 (+2.2) | 7.9 (+2.0) | 7.8 / 8.0 |
| Layout / hierarchy | 7.2 (+1.2) | 7.6 (+0.9) | 7.5 / 7.8 |

Files now clearly distinguish states through badges, glyphs, colours, and improved filter chips.  
Console readability improved substantially after removing repeated full-width bands.  
Folder hierarchy is much clearer with guides, semantic folder icons, counts, and root emphasis.  
Layout remains slightly weaker in light mode because structural boundaries and empty table space are still understated.

### Remaining issues

1. **Structural separation is still too subtle, especially in light mode.**  
   `frontend/src/app.css:43,117` — strengthen `--border` from `#2f363f` / `#e2e1dd` to approximately `#3b444f` / `#d3d2cd`, or use `color-mix(in srgb, var(--border-strong) 35%, transparent)` for key boundaries at `ExplorerFiles.svelte:653` and the console panel header.

2. **The Files grid retains large empty-column whitespace.**  
   `frontend/src/lib/components/ExplorerFiles.svelte:591` and `:459-460` — hide `Remote State`, `Last Rev`, or `Relative Directory` when the active repository has no values, or reduce their default widths from `116 / 76 / 170px` to `96 / 64 / 128px`.

3. **Console toolbar controls remain equally weighted and text-heavy.**  
   `frontend/src/lib/components/ConsolePanel.svelte:131-143` — make Clear icon-only with a `30px` hit target, shorten Background to an icon-only control below `900px`, and retain labels through `aria-label`/`title`.

4. **Row focus still resembles selection.**  
   `frontend/src/lib/components/ExplorerFiles.svelte:706-708` — replace the `inset 2px` accent bar with `outline: 2px solid var(--focus-ring); outline-offset: -2px`, leaving selection as the only filled row treatment.

### Path to 8.0+

- Strengthen only high-value panel and header boundaries while preserving low-contrast row separators.
- Collapse or de-emphasize empty Files columns based on repository data.
- Reduce Console toolbar competition with icon-only secondary actions and responsive labels.
- Separate keyboard focus from selection using an outline rather than an inset bar.
## Final re-score

Overall visual score: **7.8/10 (+0.2 vs 7.6)**

| Area | Light | Dark | Expected after fixes |
|---|---:|---:|---:|
| Overall visual design | 7.6 (+0.2) | 7.9 (+0.1) | 7.6 / 8.0 |
| Files state legibility | 8.0 (+0.0) | 8.3 (+0.0) | 8.0 / 8.0 |
| Console readability | 7.7 (+0.2) | 8.0 (+0.2) | 7.8 / 8.0 |
| Folders tree clarity | 7.6 (+0.0) | 7.9 (+0.0) | 7.8 / 8.0 |
| Layout / hierarchy | 7.6 (+0.4) | 7.8 (+0.2) | 7.5 / 7.8 |

The grid now uses the available width effectively, responsive console actions are cleaner, focus and selection are distinct, and borders are more legible without becoming heavy.

### Still open

1. Light-mode structural boundaries remain slightly understated, especially around major panel and table divisions.
2. The Files grid still reserves visible space for mostly empty Remote State and Last Rev columns.
3. The wide console toolbar remains somewhat control-dense when all labels are visible.
## Re-score 3

Overall visual score: **8.1/10 (+0.3 vs 7.8)**

| Area | Light | Dark | Expected after fixes |
|---|---:|---:|---:|
| Overall visual design | 7.9 (+0.3) | 8.1 (+0.2) | 7.6 / 8.0 |
| Files state legibility | 8.3 (+0.3) | 8.5 (+0.2) | 8.0 / 8.0 |
| Console readability | 8.0 (+0.3) | 8.2 (+0.2) | 7.8 / 8.0 |
| Folders tree clarity | 7.6 (+0.0) | 7.9 (+0.0) | 7.8 / 8.0 |
| Layout / hierarchy | 8.0 (+0.4) | 8.2 (+0.4) | 7.5 / 7.8 |

Light-mode structural boundaries now read clearly enough to establish panel hierarchy without making row separators heavy.

Files state legibility improves through context-aware Remote State visibility while preserving Last Rev and the server-change indicator.

Console readability improves because secondary actions are icon-only, stateful background visibility is explicit, and scope is visually separated.

Folders tree clarity is unchanged and remains strong.

Layout and hierarchy gain the most from the improved boundaries, reduced empty grid space, and quieter console toolbar.

### Still open

None meaningful remain in these three areas.