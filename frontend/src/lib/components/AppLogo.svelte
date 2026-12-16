<script lang="ts">
  // SourceHub mark — same artwork as the app icon (build/icon/*.svg), "Confluence": two revision
  // layers (cyan and amber: two histories, e.g. Git and SVN) meeting in a shared mint repository.
  // At <= 24 px the hinted small variant is used, as in the .ico.
  let { size = 16 }: { size?: number } = $props()
  const uid = $props.id()
  const small = $derived(size <= 24)
</script>

{#if small}
  <svg width={size} height={size} viewBox="0 0 16 16" aria-hidden="true" class="shrink-0">
    <defs>
      <linearGradient id="{uid}-cs-plate" x1="2" y1="1" x2="14" y2="15" gradientUnits="userSpaceOnUse">
        <stop offset="0" stop-color="#294363" />
        <stop offset="1" stop-color="#101B31" />
      </linearGradient>
      <linearGradient id="{uid}-cs-cyan" x1="2" y1="3" x2="11" y2="9" gradientUnits="userSpaceOnUse">
        <stop offset="0" stop-color="#BDFBF0" />
        <stop offset="1" stop-color="#29A8C2" />
      </linearGradient>
      <linearGradient id="{uid}-cs-amber" x1="6" y1="5" x2="14" y2="11" gradientUnits="userSpaceOnUse">
        <stop offset="0" stop-color="#FFE9AA" />
        <stop offset="1" stop-color="#F3956D" />
      </linearGradient>
    </defs>
    <rect x=".5" y=".5" width="15" height="15" rx="3.5" fill="url(#{uid}-cs-plate)" />
    <rect x=".75" y=".75" width="14.5" height="14.5" rx="3.25" fill="none" stroke="#B8DEEC" stroke-opacity=".22" stroke-width=".5" />
    <path d="M2.5 5.5 7 3 11.5 5.5 7 8Z" fill="url(#{uid}-cs-cyan)" />
    <path d="M2.5 5.5 7 8v2.5L2.5 8Z" fill="#259EB2" />
    <path d="M7 8 11.5 5.5V8L7 10.5Z" fill="#187F9C" />
    <path d="M4.5 8 9 5.5 13.5 8 9 10.5Z" fill="url(#{uid}-cs-amber)" />
    <path d="M4.5 8 9 10.5V13l-4.5-2.5Z" fill="#C86F63" />
    <path d="M9 10.5 13.5 8v2.5L9 13Z" fill="#AE5960" />
    <path d="M4.5 8 7.5 6.3 10.5 8 7.5 9.7Z" fill="#D0F8E3" />
    <path d="M4.5 8 7.5 9.7v1L4.5 9Z" fill="#83D8CE" />
    <path d="M7.5 9.7 10.5 8v1l-3 1.7Z" fill="#6CBEB7" />
  </svg>
{:else}
  <svg width={size} height={size} viewBox="2 2 60 60" aria-hidden="true" class="shrink-0">
    <defs>
      <linearGradient id="{uid}-c-plate" x1="5" y1="3" x2="58" y2="61" gradientUnits="userSpaceOnUse">
        <stop offset="0" stop-color="#294363" />
        <stop offset=".52" stop-color="#1A2D4B" />
        <stop offset="1" stop-color="#101B31" />
      </linearGradient>
      <linearGradient id="{uid}-c-rim" x1="8" y1="3" x2="57" y2="61" gradientUnits="userSpaceOnUse">
        <stop offset="0" stop-color="#C9EAF3" stop-opacity=".38" />
        <stop offset=".48" stop-color="#89B8CE" stop-opacity=".12" />
        <stop offset="1" stop-color="#8CB6CE" stop-opacity=".22" />
      </linearGradient>
      <linearGradient id="{uid}-c-cyan" x1="11" y1="15" x2="45" y2="34" gradientUnits="userSpaceOnUse">
        <stop offset="0" stop-color="#BDFBF0" />
        <stop offset=".46" stop-color="#65E2DB" />
        <stop offset="1" stop-color="#29A8C2" />
      </linearGradient>
      <linearGradient id="{uid}-c-cyan-side" x1="9" y1="25" x2="30" y2="45" gradientUnits="userSpaceOnUse">
        <stop offset="0" stop-color="#37C2CB" />
        <stop offset="1" stop-color="#18799F" />
      </linearGradient>
      <linearGradient id="{uid}-c-amber" x1="24" y1="22" x2="53" y2="43" gradientUnits="userSpaceOnUse">
        <stop offset="0" stop-color="#FFE9AA" />
        <stop offset=".55" stop-color="#FFC478" />
        <stop offset="1" stop-color="#F3956D" />
      </linearGradient>
      <linearGradient id="{uid}-c-coral" x1="28" y1="39" x2="52" y2="54" gradientUnits="userSpaceOnUse">
        <stop offset="0" stop-color="#DC8067" />
        <stop offset="1" stop-color="#AB5360" />
      </linearGradient>
      <linearGradient id="{uid}-c-mint" x1="20" y1="27" x2="40" y2="40" gradientUnits="userSpaceOnUse">
        <stop offset="0" stop-color="#F2FFF0" />
        <stop offset=".55" stop-color="#C9F6DF" />
        <stop offset="1" stop-color="#84D5CC" />
      </linearGradient>
    </defs>
    <rect x="2" y="2" width="60" height="60" rx="14" fill="url(#{uid}-c-plate)" />
    <rect x="2.5" y="2.5" width="59" height="59" rx="13.5" fill="none" stroke="url(#{uid}-c-rim)" />
    <path d="M12 11.5C16 7.5 19 6.5 25 6.5h14" fill="none" stroke="#C6EFFF" stroke-opacity=".07" stroke-width="1.2" stroke-linecap="round" />
    <path d="M9.5 29 28.5 18.5 54.5 33v9L35 54 9.5 39.5Z" fill="#050B19" opacity=".34" />
    <path d="M9.5 22.5 28.5 11.5 46.5 21.5 27.5 32.5Z" fill="url(#{uid}-c-cyan)" />
    <path d="M9.5 22.5 27.5 32.5v10L9.5 32.5Z" fill="url(#{uid}-c-cyan-side)" />
    <path d="M27.5 32.5 46.5 21.5v10l-19 11Z" fill="#187F9C" />
    <path d="M10.2 22.5 28.5 12 45.8 21.5" fill="none" stroke="#E8FFFA" stroke-opacity=".72" stroke-width=".7" stroke-linecap="round" stroke-linejoin="round" />
    <path d="M10 24v8" fill="none" stroke="#BFFFF4" stroke-opacity=".3" stroke-width=".7" stroke-linecap="round" />
    <path d="M17.5 32.5 36.5 21.5 54.5 31.5 35.5 42.5Z" fill="url(#{uid}-c-amber)" />
    <path d="M17.5 32.5 35.5 42.5v10l-18-10Z" fill="#C86F63" />
    <path d="M35.5 42.5 54.5 31.5v10l-19 11Z" fill="url(#{uid}-c-coral)" />
    <path d="M39.5 23.6 53.8 31.5 35.5 42" fill="none" stroke="#FFF5DB" stroke-opacity=".78" stroke-width=".7" stroke-linecap="round" stroke-linejoin="round" />
    <path d="M35.5 43.1v8.5" fill="none" stroke="#FFE1B8" stroke-opacity=".36" stroke-width=".7" stroke-linecap="round" />
    <path d="M17.5 32.5 29.5 25.6 41.5 32.4 29.5 39.3Z" fill="url(#{uid}-c-mint)" />
    <path d="M17.5 32.5 29.5 39.3v3.2l-12-6.8Z" fill="#7DD4CC" />
    <path d="M29.5 39.3 41.5 32.4v3.2l-12 6.9Z" fill="#69BDB8" />
    <path d="M18.2 32.5 29.5 26 40.8 32.4" fill="none" stroke="#FFFFFF" stroke-opacity=".55" stroke-width=".55" stroke-linecap="round" stroke-linejoin="round" />
    <path d="M29.5 39.5v2.4" fill="none" stroke="#E7FFF0" stroke-opacity=".28" stroke-width=".6" />
  </svg>
{/if}
