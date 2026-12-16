<script lang="ts">
  // Properties of one file/folder (SVN): lists the versioned properties, edits or deletes them and adds
  // new ones, with presets for svn:ignore, svn:externals, svn:eol-style, svn:mime-type and svn:needs-lock.
  // Multi-line values (svn:ignore, svn:externals) are sent as they are: the backend passes them through a
  // temporary file, never the command line.
  import { onMount, untrack } from 'svelte'
  import { LoaderCircle, Trash2 } from '@lucide/svelte'
  import { api, errText, type RepoInfo } from '../api'
  import { dialogT, fadeT } from '../motion'
  import { focusTrap } from '../a11y/focus-trap'
  import { confirm } from '../dialogs.svelte'
  import { errorDetail, t, translateError } from '../i18n/index.svelte'
  import { runMutation } from '../state.svelte'
  import { toast } from '../toast.svelte'
  import { PROP_PRESETS, propNameProblem } from '../svn-ops-logic'
  import type { SvnDialogRequest } from '../svn-ops.svelte'

  let { repo, request, onclose }: { repo: RepoInfo; request: SvnDialogRequest; onclose: () => void } = $props()

  const path = untrack(() => request.target ?? '')
  let propMap = $state<Record<string, string>>({})
  let readOnly = $state<string[]>([])
  let drafts = $state<Record<string, string>>({})
  let loading = $state(true)
  let busy = $state(false)
  let error = $state('')
  let newName = $state('svn:ignore')
  let custom = $state('')
  let newValue = $state('')

  const names = $derived(Object.keys(propMap).sort())
  const chosen = $derived(newName === '*custom' ? custom.trim() : newName)
  const preset = $derived(PROP_PRESETS.find((p) => p.name === chosen))
  const nameProblem = $derived(propNameProblem(chosen))
  const canAdd = $derived(!busy && !loading && nameProblem === null && (newValue.trim() !== '' || preset?.kind === 'flag') && !(chosen in propMap))

  async function load() {
    loading = true
    try {
      const r = await api.properties(repo.id, path)
      propMap = r?.values ?? {}
      readOnly = r?.readOnly ?? []
      drafts = { ...propMap }
      error = ''
    } catch (e) {
      error = errText(e)
    } finally {
      loading = false
    }
  }
  onMount(() => void load())

  async function mutate(fn: () => Promise<unknown>, okMsg: string) {
    busy = true
    error = ''
    try {
      const ran = await runMutation(repo.id, 'fileops', fn)
      if (!ran) return
      toast('success', okMsg)
      await load()
    } catch (e) {
      error = errText(e)
    } finally {
      busy = false
    }
  }

  const save = (name: string) => mutate(() => api.setProperty(repo.id, path, name, drafts[name] ?? ''), t('svn.props.saved', { name }))

  async function remove(name: string) {
    const ok = await confirm({
      title: t('svn.props.deleteTitle'),
      message: t('svn.props.deleteMessage', { name, path: path || '.' }),
      okLabel: t('svn.props.delete'),
      danger: true,
    })
    if (ok) await mutate(() => api.deleteProperty(repo.id, path, name), t('svn.props.deleted', { name }))
  }

  async function add(e: SubmitEvent) {
    e.preventDefault()
    if (!canAdd) return
    const name = chosen
    const value = preset?.kind === 'flag' && !newValue.trim() ? '*' : newValue
    await mutate(() => api.setProperty(repo.id, path, name, value), t('svn.props.saved', { name }))
    if (!error) newValue = ''
  }

  function onPreset() {
    newValue = preset?.kind === 'choice' ? (preset.choices?.[0] ?? '') : preset?.kind === 'flag' ? '*' : ''
  }

  function key(e: KeyboardEvent) {
    if (e.key === 'Escape' && !busy) {
      e.preventDefault()
      e.stopPropagation()
      onclose()
    }
  }
</script>

<div class="fixed inset-0 z-50 grid place-items-center bg-scrim" in:fadeT|global>
  <div
    in:dialogT|global
    class="w-[600px] max-w-[94vw] max-h-[92vh] overflow-y-auto rounded-xl border border-line bg-raised p-5 shadow-dialog"
    role="dialog"
    tabindex="-1"
    aria-modal="true"
    aria-labelledby="sh-props-title"
    aria-busy={busy || loading}
    onkeydown={key}
    use:focusTrap
  >
    <h2 id="sh-props-title" class="text-[15px] font-semibold">{t('svn.props.title')}</h2>
    <p class="mt-1 font-mono text-[12px] break-all text-muted">{path || t('svn.props.root')}</p>

    <div class="mt-3 flex flex-col gap-3">
      {#if loading}
        <LoaderCircle size={14} class="animate-spin text-accent" aria-hidden="true" />
      {:else if names.length === 0}
        <p class="text-[12px] text-muted" data-testid="props-empty">{t('svn.props.none')}</p>
      {/if}
      {#each names as name (name)}
        {@const multi = (propMap[name] ?? '').includes('\n') || name === 'svn:ignore' || name === 'svn:externals'}
        <div class="rounded-md border border-line bg-surface-1 p-2.5" data-prop={name}>
          <div class="flex items-center gap-2">
            <span class="font-mono text-[13px] font-semibold">{name}</span>
            <span class="ml-auto"></span>
            <button type="button" class="btn-secondary" disabled={busy || readOnly.includes(name) || drafts[name] === propMap[name]} onclick={() => save(name)} aria-label={t('svn.props.saveNamed', { name })}>{t('svn.props.save')}</button>
            <button type="button" class="icon-btn" disabled={busy} onclick={() => remove(name)} aria-label={t('svn.props.deleteNamed', { name })} title={t('svn.props.delete')}><Trash2 size={14} aria-hidden="true" /></button>
          </div>
          {#if readOnly.includes(name)}
            <textarea class="field mt-2 !h-16 w-full py-1.5 font-mono" readonly aria-label={t('svn.props.valueOf', { name })} bind:value={drafts[name]}></textarea>
            <p class="mt-1 text-[12px] text-muted" data-testid="prop-readonly">{t('svn.props.readOnly')}</p>
          {:else if multi}
            <textarea class="field mt-2 !h-24 w-full py-1.5 font-mono" spellcheck="false" aria-label={t('svn.props.valueOf', { name })} disabled={busy} bind:value={drafts[name]}></textarea>
          {:else}
            <input class="field mt-2 w-full font-mono" type="text" spellcheck="false" aria-label={t('svn.props.valueOf', { name })} disabled={busy} bind:value={drafts[name]} />
          {/if}
        </div>
      {/each}

      <form class="flex flex-col gap-2 border-t border-line pt-3" autocomplete="off" onsubmit={add}>
        <span class="lbl">{t('svn.props.add')}</span>
        <div class="flex gap-2">
          <select class="field" aria-label={t('svn.props.name')} disabled={busy} bind:value={newName} onchange={onPreset}>
            {#each PROP_PRESETS as p (p.name)}<option value={p.name}>{p.name}</option>{/each}
            <option value="*custom">{t('svn.props.custom')}</option>
          </select>
          {#if newName === '*custom'}
            <input class="field flex-1 font-mono" type="text" spellcheck="false" placeholder="my:property" aria-label={t('svn.props.customName')} aria-invalid={custom !== '' && !!nameProblem} disabled={busy} bind:value={custom} />
          {/if}
        </div>
        {#if chosen in propMap}<span class="text-[12px] text-muted">{t('svn.props.exists', { name: chosen })}</span>{/if}
        {#if preset?.kind === 'choice'}
          <select class="field" aria-label={t('svn.props.value')} disabled={busy} bind:value={newValue}>
            {#each preset.choices ?? [] as c (c)}<option value={c}>{c}</option>{/each}
          </select>
        {:else if preset?.kind === 'text' || preset?.kind === 'flag'}
          <input class="field font-mono" type="text" spellcheck="false" aria-label={t('svn.props.value')} placeholder={preset.kind === 'flag' ? '*' : 'text/plain'} disabled={busy} bind:value={newValue} />
        {:else}
          <textarea class="field !h-20 py-1.5 font-mono" spellcheck="false" aria-label={t('svn.props.value')} disabled={busy} bind:value={newValue}></textarea>
        {/if}
        {#if preset}<span class="text-[12px] text-muted">{t(`svn.props.hint.${preset.name}`)}</span>{/if}
        <div class="flex justify-end">
          <button type="submit" class="btn-primary" disabled={!canAdd}>{t('svn.props.addButton')}</button>
        </div>
      </form>

      {#if error}
        {@const detail = errorDetail(error)}
        <div class="rounded-md border border-deleted/40 bg-deleted/10 px-3 py-2 text-[12px]" role="alert">
          <div class="break-words text-fg">{translateError(error)}</div>
          {#if detail}<pre class="mt-1.5 max-h-24 overflow-auto font-mono text-[12px] whitespace-pre-wrap text-muted">{detail}</pre>{/if}
        </div>
      {/if}
    </div>

    <div class="mt-4 flex items-center justify-end gap-2">
      <button type="button" class="btn-secondary" disabled={busy} onclick={onclose}>{t('common.close')}</button>
    </div>
  </div>
</div>

<style>
  .lbl {
    font-size: 12px;
    font-weight: 500;
    color: var(--text);
  }
  .field {
    height: 30px;
    padding: 0 10px;
    border: 1px solid var(--border-strong);
    border-radius: 6px;
    background: var(--surface-1);
    color: var(--text);
    font-size: 13px;
  }
  .field:hover:not(:disabled) {
    border-color: var(--text-muted);
  }
  .field:focus-visible {
    border-color: var(--focus-ring);
  }
  .field[aria-invalid='true'] {
    border-color: var(--deleted);
  }
  .field:disabled {
    opacity: 0.6;
  }
  .btn-secondary {
    height: 28px;
    padding: 0 12px;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--surface-2);
    font-weight: 500;
  }
  .btn-secondary:hover:not(:disabled) {
    background: var(--hover);
  }
  .btn-secondary:disabled {
    cursor: not-allowed;
    opacity: 0.5;
  }
  .icon-btn {
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    border-radius: 6px;
    color: var(--text-muted);
  }
  .icon-btn:hover:not(:disabled) {
    background: var(--hover);
    color: var(--deleted);
  }
  .icon-btn:disabled {
    opacity: 0.5;
  }
  .btn-primary {
    height: 32px;
    padding: 0 16px;
    border-radius: 6px;
    background: var(--button-primary);
    color: var(--button-primary-text);
    font-weight: 500;
  }
  .btn-primary:hover:not(:disabled) {
    background: var(--button-primary-hover);
  }
  .btn-primary:disabled {
    cursor: not-allowed;
    background: var(--surface-3);
    color: var(--text-muted);
  }
</style>
