import './app.css'
import { mount } from 'svelte'
import App from './App.svelte'
import { initPlatform } from './lib/platform'

async function boot() {
  // Plain-browser dev (no Wails runtime): install a fake backend.
  if (import.meta.env.DEV && !(window as any).go) await import('./dev-mock')
  await initPlatform()
  mount(App, { target: document.getElementById('app')! })
}

boot()
