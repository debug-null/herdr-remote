<script lang="ts">
  import type { Snippet } from 'svelte';
  import { Home, Settings, Satellite } from 'lucide-svelte';
  import { relayStore } from '$lib/store';
  import { navigate } from '$lib/router';
  import { currentView } from '$lib/router';
  import { i18n } from '$lib/i18n';

  let { children }: { children: Snippet } = $props();

  const relays = $derived(relayStore.relayConfigs);
  const connections = $derived(relayStore.connections);
  const connectedCount = $derived(
    [...$connections.values()].filter((c) => c.status === 'connected').length,
  );
  const relayCount = $derived($relays.length);

  function goHome() {
    navigate({ view: 'agents' });
  }
  function goSettings() {
    navigate({ view: 'settings' });
  }
</script>

<div class="shell-root">
  <aside class="ui-next shell-sidebar" aria-label="主导航">
    <div class="shell-brand">
      <span class="shell-brand-mark" aria-hidden="true">🐑</span>
      <span class="shell-brand-name">herdr</span>
    </div>

    <nav class="shell-nav">
      <button
        type="button"
        class="shell-nav-item"
        class:active={$currentView.view === 'agents'}
        aria-current={$currentView.view === 'agents' ? 'page' : undefined}
        onclick={goHome}
      >
        <Home size={16} strokeWidth={1.75} />
        <span>{$i18n('shell.nav.home')}</span>
      </button>
      <button
        type="button"
        class="shell-nav-item"
        class:active={$currentView.view === 'settings'}
        aria-current={$currentView.view === 'settings' ? 'page' : undefined}
        onclick={goSettings}
      >
        <Settings size={16} strokeWidth={1.75} />
        <span>{$i18n('shell.nav.settings')}</span>
      </button>
    </nav>

    <div class="shell-footer">
      <div class="shell-relay-status" role="status">
        <Satellite size={14} strokeWidth={1.75} aria-hidden="true" />
        <span class="shell-relay-text">
          {relayCount ? $i18n('shell.relays', { connected: connectedCount, total: relayCount }) : $i18n('shell.relays_empty')}
        </span>
        {#if relayCount}
          <span
            class="shell-relay-dot"
            class:ok={connectedCount > 0 && connectedCount === relayCount}
            class:warn={connectedCount > 0 && connectedCount < relayCount}
            aria-hidden="true"
          ></span>
        {/if}
      </div>
    </div>
  </aside>

  <div class="shell-content">
    {@render children()}
  </div>
</div>

<style>
  .shell-root {
    display: flex;
    min-height: 100dvh;
  }
  .shell-sidebar {
    display: none;
  }
  .shell-content {
    flex: 1 1 auto;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }

  @media (min-width: 900px) {
    .shell-sidebar {
      display: flex;
      flex-direction: column;
      flex: 0 0 13.5rem;
      border-right: 1px solid var(--border);
      background: transparent;
      padding: 1rem 0.75rem 0.75rem;
      position: sticky;
      top: 0;
      height: 100dvh;
    }
    .shell-brand {
      display: flex;
      align-items: center;
      gap: 0.5rem;
      padding: 0.25rem 0.625rem 0.875rem;
    }
    .shell-brand-mark {
      font-size: 1.15rem;
      line-height: 1;
    }
    .shell-brand-name {
      font-size: 0.95rem;
      font-weight: 500;
      letter-spacing: -0.01em;
      color: var(--foreground);
    }
    .shell-nav {
      display: flex;
      flex-direction: column;
      gap: 0.125rem;
    }
    .shell-nav-item {
      display: flex;
      align-items: center;
      gap: 0.55rem;
      width: 100%;
      padding: 0.42rem 0.625rem;
      border: 0;
      border-radius: calc(var(--radius) * 0.8);
      background: transparent;
      color: var(--muted-foreground);
      font: inherit;
      font-size: 0.84rem;
      font-weight: 500;
      cursor: pointer;
      text-align: left;
      transition: background-color 160ms ease, color 160ms ease;
    }
    .shell-nav-item:hover {
      background: color-mix(in srgb, var(--foreground) 6%, transparent);
      color: var(--foreground);
    }
    .shell-nav-item:focus-visible {
      outline: 2px solid var(--ring);
      outline-offset: -2px;
    }
    .shell-nav-item.active {
      background: color-mix(in srgb, var(--primary) 16%, transparent);
      color: var(--foreground);
    }
    .shell-nav-item.active :global(svg) {
      color: var(--primary);
    }
    :root[data-theme='light'] .shell-nav-item.active :global(svg) {
      color: var(--primary);
    }
    .shell-footer {
      margin-top: auto;
      padding: 0.5rem 0.25rem 0;
    }
    .shell-relay-status {
      align-items: center;
      background: color-mix(in srgb, var(--foreground) 3%, transparent);
      border: 1px solid var(--border);
      border-radius: 10px;
      display: flex;
      gap: 0.5rem;
      color: var(--muted-foreground);
      font-size: 0.74rem;
      padding: 0.55rem 0.7rem;
    }
    .shell-relay-text {
      flex: 1 1 auto;
    }
    .shell-relay-dot {
      width: 0.5rem;
      height: 0.5rem;
      border-radius: 999px;
      background: var(--destructive);
    }
    .shell-relay-dot.ok {
      background: var(--success);
      box-shadow: 0 0 7px color-mix(in srgb, var(--success) 75%, transparent);
    }
    .shell-relay-dot.warn {
      background: var(--warning);
      box-shadow: 0 0 7px color-mix(in srgb, var(--warning) 70%, transparent);
    }
  }
</style>
