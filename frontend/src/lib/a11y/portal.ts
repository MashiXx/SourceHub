// Svelte action: moves the node to <body> so a `fixed` dialog is never clipped or re-anchored by an
// ancestor's overflow / transform / containment.
export function portal(node: HTMLElement) {
  document.body.appendChild(node)
  return {
    destroy() {
      node.remove()
    },
  }
}
