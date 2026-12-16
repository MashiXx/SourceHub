<script lang="ts">
  // SourceHub mark — same artwork as the app icon (build/icon/*.svg): an "S" drawn as a
  // commit graph (arcs = history, end dots = commits, ringed centre = the hub where Git and
  // SVN meet). At <= 24 px the hinted small variant is used, as in the .ico.
  let { size = 16 }: { size?: number } = $props()
  const uid = $props.id()
  const small = $derived(size <= 24)
</script>

{#if small}
  <svg width={size} height={size} viewBox="0 0 16 16" aria-hidden="true" class="shrink-0">
    <defs>
      <linearGradient id="{uid}-bg" x1="2" y1="1" x2="14" y2="15" gradientUnits="userSpaceOnUse">
        <stop offset="0" stop-color="#5B8CFF" />
        <stop offset="1" stop-color="#2A47C9" />
      </linearGradient>
    </defs>
    <rect width="16" height="16" rx="3.75" fill="url(#{uid}-bg)" />
    <path d="M9.92 3.89A2.5 2.5 0 1 0 8 8A2.5 2.5 0 1 1 6.08 12.11" fill="none" stroke="#fff" stroke-width="1.45" stroke-linecap="round" />
    <circle cx="9.92" cy="3.89" r="1.3" fill="#fff" />
    <circle cx="6.08" cy="12.11" r="1.3" fill="#fff" />
    <circle cx="8" cy="8" r="2.3" fill="#fff" />
    <circle cx="8" cy="8" r="1" fill="#2F52D8" />
  </svg>
{:else}
  <svg width={size} height={size} viewBox="2 2 60 60" aria-hidden="true" class="shrink-0">
    <defs>
      <linearGradient id="{uid}-bg" x1="8" y1="4" x2="56" y2="60" gradientUnits="userSpaceOnUse">
        <stop offset="0" stop-color="#5B8CFF" />
        <stop offset="1" stop-color="#2A47C9" />
      </linearGradient>
      <linearGradient id="{uid}-sheen" x1="32" y1="2" x2="32" y2="34" gradientUnits="userSpaceOnUse">
        <stop offset="0" stop-color="#fff" stop-opacity=".22" />
        <stop offset="1" stop-color="#fff" stop-opacity="0" />
      </linearGradient>
    </defs>
    <rect x="2" y="2" width="60" height="60" rx="14" fill="url(#{uid}-bg)" />
    <rect x="2" y="2" width="60" height="60" rx="14" fill="url(#{uid}-sheen)" />
    <rect x="2.5" y="2.5" width="59" height="59" rx="13.5" fill="none" stroke="#fff" stroke-opacity=".14" />
    <path d="M39.66 15.57A10 10 0 1 0 32 32A10 10 0 1 1 24.34 48.43" fill="none" stroke="#fff" stroke-width="5.5" stroke-linecap="round" />
    <circle cx="39.66" cy="15.57" r="5" fill="#fff" />
    <circle cx="24.34" cy="48.43" r="5" fill="#fff" />
    <circle cx="32" cy="32" r="7.5" fill="#fff" />
    <circle cx="32" cy="32" r="3.25" fill="#2F52D8" />
  </svg>
{/if}
