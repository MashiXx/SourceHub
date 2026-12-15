import './app.css'
import { mount } from 'svelte'
import App from './App.svelte'

async function boot() {
  // Plain-browser dev (no Wails runtime): install a fake backend.
  if (import.meta.env.DEV && !(window as any).go) await import('./dev-mock')
  mount(App, { target: document.getElementById('app')! })
}

boot()
