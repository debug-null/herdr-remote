<script lang="ts">
  import { onMount } from 'svelte';
  import { i18n, initLocale } from '$lib/i18n';

  type AdminStatus = {
    version?: string;
    revision?: string;
    instance?: string;
    backend?: string;
    readiness?: string;
    devices_paired?: number;
    transport_hint?: string;
  };

  let status = $state<AdminStatus | null>(null);
  let loadError = $state(false);

  async function loadStatus(): Promise<void> {
    loadError = false;
    try {
      const response = await fetch('/api/admin/status', { cache: 'no-store' });
      if (!response.ok) throw new Error(`status ${response.status}`);
      status = (await response.json()) as AdminStatus;
    } catch {
      loadError = true;
    }
  }

  onMount(() => {
    initLocale();
    void loadStatus();
  });

  function readinessLabel(key: string | undefined): string {
    if (!key) return '—';
    return $i18n(`admin.readiness.${key}`);
  }

  // Inline styles keep admin CSS inside the lazy chunk: vite concatenates every
  // <style> block into the initial app.css that mobile users pay for.
  const styles = {
    shell: 'max-width:720px;margin:0 auto;padding:2rem 1.25rem;color:var(--foreground,#e5e5e5);font-family:inherit;',
    h1: 'font-size:1.5rem;margin:0 0 1.5rem;',
    card: 'border:1px solid var(--border,#333);border-radius:8px;padding:1.25rem;background:var(--card,transparent);',
    h2: 'font-size:1.05rem;margin:0 0 1rem;',
    fields: 'margin:0;display:grid;gap:0.6rem;',
    field: 'display:flex;justify-content:space-between;gap:1rem;',
    dt: 'color:var(--muted,#999);',
    dd: 'margin:0;font-variant-numeric:tabular-nums;',
    error: 'color:var(--danger,#e5484d);',
    muted: 'color:var(--muted,#999);',
    notice: 'margin-top:1.5rem;font-size:0.9rem;color:var(--muted,#999);',
  } as const;
</script>

<svelte:head>
  <title>{$i18n('admin.title')}</title>
</svelte:head>

<main style={styles.shell}>
  <header>
    <h1 style={styles.h1}>{$i18n('admin.title')}</h1>
  </header>

  <section style={styles.card} aria-label={$i18n('admin.status')}>
    <h2 style={styles.h2}>{$i18n('admin.status')}</h2>

    {#if loadError}
      <p style={styles.error} role="alert">{$i18n('admin.load_failed')}</p>
      <button type="button" onclick={() => void loadStatus()}>{$i18n('admin.retry')}</button>
    {:else if !status}
      <p style={styles.muted}>{$i18n('admin.loading')}</p>
    {:else}
      <dl style={styles.fields}>
        <div style={styles.field}>
          <dt style={styles.dt}>{$i18n('admin.status.version')}</dt>
          <dd style={styles.dd}>{status.version ?? '—'}</dd>
        </div>
        <div style={styles.field}>
          <dt style={styles.dt}>{$i18n('admin.status.revision')}</dt>
          <dd style={styles.dd}>{status.revision ?? '—'}</dd>
        </div>
        <div style={styles.field}>
          <dt style={styles.dt}>{$i18n('admin.status.instance')}</dt>
          <dd style={styles.dd}>{status.instance ?? '—'}</dd>
        </div>
        <div style={styles.field}>
          <dt style={styles.dt}>{$i18n('admin.status.backend')}</dt>
          <dd style={styles.dd}>{status.backend ?? '—'}</dd>
        </div>
        <div style={styles.field}>
          <dt style={styles.dt}>{$i18n('admin.status.readiness')}</dt>
          <dd style={styles.dd}>{readinessLabel(status.readiness)}</dd>
        </div>
        <div style={styles.field}>
          <dt style={styles.dt}>{$i18n('admin.status.devices_paired')}</dt>
          <dd style={styles.dd}>{status.devices_paired ?? 0}</dd>
        </div>
        <div style={styles.field}>
          <dt style={styles.dt}>{$i18n('admin.status.transport_hint')}</dt>
          <dd style={styles.dd}>{$i18n(`admin.transport.${status.transport_hint ?? 'local'}`)}</dd>
        </div>
      </dl>
    {/if}
  </section>

  <p style={styles.notice}>{$i18n('admin.m1_notice')}</p>
</main>
