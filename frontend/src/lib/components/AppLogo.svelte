<script lang="ts">
  // SourceHub mark: rounded accent square with a white branch-and-merge glyph.
  let { size = 16 }: { size?: number } = $props()
</script>

<svg width={size} height={size} viewBox="0 0 16 16" aria-hidden="true" class="shrink-0">
  <rect width="16" height="16" rx="4" fill="var(--button-primary)" />
  <g fill="none" stroke="#fff" stroke-width="1.4" stroke-linecap="round">
    <path d="M5.25 4.6v6.8" />
    <path d="M10.75 6.1v.4c0 1.9-1.3 2.6-3 2.9-1.4.25-2.5.9-2.5 2" />
  </g>
  <g fill="#fff">
    <circle cx="5.25" cy="4.25" r="1.55" />
    <circle cx="5.25" cy="11.75" r="1.55" />
    <circle cx="10.75" cy="5.25" r="1.55" />
  </g>
</svg>
