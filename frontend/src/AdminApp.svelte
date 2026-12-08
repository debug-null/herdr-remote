<script lang="ts">
  import { onMount } from 'svelte';
  import { getLocale, initLocale, locale as localeStore, translate } from '$lib/i18n';
  import {
    AdminError,
    controlService,
    createPairingLink,
    loadAdminDevices,
    loadAdminStatus,
    switchTransport,
    type AdminDevice,
    type AdminPairingLink,
    type AdminStatus,
    type AdminTransportKind,
    type AdminTransportOption,
  } from '$lib/admin-client';
  import {
    conclusionFor,
    formatClock,
    isCurrentOption,
    publicUrlFor,
    relativeTime,
    transportOptionsFor,
    transportTitleKey,
  } from '$lib/admin-console';
  import { copyText } from '$lib/clipboard';

  // tr(key) is a store read: inside a $derived or a template expression it
  // subscribes to the locale store and stops tracking the key, so a label whose
  // key changed after mount stayed frozen on its first value. Translate through
  // a plain function fed by a $state locale instead - every read is tracked.
  let localeName = $state(getLocale());
  const tr = (key: string, params?: Record<string, string | number>): string =>
    translate(localeName, key, params);

  let status = $state<AdminStatus | null>(null);
  let devices = $state<AdminDevice[]>([]);
  let loading = $state(true);
  let refreshing = $state(false);
  let loadError = $state('');
  let devicesError = $state('');
  let forbidden = $state(false);
  let updatedAtMs = $state<number | null>(null);

  let pairing = $state<AdminPairingLink | null>(null);
  let pairingBusy = $state(false);
  let pairingError = $state('');

  let confirmKind = $state<string | null>(null);
  let transportBusy = $state<string | null>(null);
  let transportError = $state<{ kind: string; message: string } | null>(null);
  let transportMessage = $state<string | null>(null);
  let transportWaiting = $state(false);

  let serviceBusy = $state(false);
  let serviceError = $state('');
  let serviceMessage = $state('');

  let copied = $state('');

  const conclusion = $derived(conclusionFor(status));
  const publicUrl = $derived(publicUrlFor(status));
  const pairingLink = $derived(pairing?.link ?? '');
  const options = $derived(transportOptionsFor(status));
  const blockedReason = $derived((status?.transport?.blocked_reason ?? '').trim());
  const degraded = $derived(status?.readiness === 'degraded');
  const summary = $derived.by(() => {
    if (!status) {
      if (forbidden) return { key: 'admin.console.summary.forbidden', color: 'var(--warning,#e0a82e)' };
      if (loadError) return { key: 'admin.console.summary.failed', color: 'var(--warning,#e0a82e)' };
      return { key: 'admin.console.summary.loading', color: 'var(--muted,#8f8f96)' };
    }
    if (conclusion.kind === 'stopped') return { key: 'admin.console.summary.stopped', color: 'var(--danger,#f06670)' };
    if (conclusion.kind === 'unreachable') return { key: 'admin.console.summary.unreachable', color: 'var(--warning,#e0a82e)' };
    if (degraded) return { key: 'admin.console.summary.degraded', color: 'var(--warning,#e0a82e)' };
    return { key: 'admin.console.summary.ready', color: 'var(--success,#58b368)' };
  });
  const summaryColor = $derived(summary.color);
  const componentEntries = $derived(
    ['http', 'poller', 'push', 'udp', 'persistence']
      .filter((name) => status?.components && name in status.components)
      .map((name) => ({ name, ok: status?.components?.[name] === true })),
  );

  // Labels are translated in the template, not in a $derived: a translation
  // call inside $derived subscribes to the locale store and stops tracking the
  // other signals in the same expression (a key that changed after load stayed
  // frozen on its first value). The template re-reads both on every update.
  const refreshText = $derived(
    refreshing || loading ? tr('admin.console.refreshing') : tr('admin.console.refresh'),
  );
  const updatedText = $derived(
    updatedAtMs ? tr('admin.console.updated', { time: formatClock(new Date(updatedAtMs)) }) : '',
  );
  const blockedText = $derived(
    blockedReason ? tr('admin.transport.blocked', { reason: blockedReason }) : '',
  );
  const copyUrlText = $derived(
    copied === 'url'
      ? tr('admin.console.copied')
      : copied === 'failed'
        ? tr('admin.console.copy_failed')
        : tr('admin.console.copy_address'),
  );
  const copyPairingText = $derived(
    copied === 'pairing'
      ? tr('admin.pairing.copied')
      : copied === 'failed'
        ? tr('admin.pairing.copy_failed')
        : tr('admin.pairing.copy'),
  );
  const deviceRows = $derived(
    devices.map((device) => ({
      id: device.credential_id,
      name: device.name || device.device_id,
      initial: (device.name || device.device_id || '?').slice(0, 1),
      current: device.current === true,
      roleLabel: tr(`admin.pairing.role.${device.role === 'reader' ? 'reader' : 'controller'}`),
      seenLabel: lastSeenLabel(device),
    })),
  );
  const diagRows = $derived(
    [
      { key: 'admin.diag.version', value: status?.version ?? '—' },
      { key: 'admin.diag.revision', value: status?.revision ?? '—' },
      { key: 'admin.diag.instance', value: status?.instance ?? '—' },
      { key: 'admin.diag.backend', value: status?.backend ?? '—' },
      { key: 'admin.diag.listen', value: transportHintLabel(status?.transport_hint) },
      { key: 'admin.diag.readiness', value: readinessLabel(status?.readiness) },
      { key: 'admin.diag.gateway', value: publicUrl || '—' },
      { key: 'admin.diag.service', value: serviceText() },
      ...(status?.service?.label
        ? [{ key: 'admin.service.label', value: status.service.label }]
        : []),
    ].map((row) => ({ ...row, label: tr(row.key) })),
  );
  const componentRows = $derived(
    componentEntries.map((component) => ({
      name: component.name,
      ok: component.ok,
      label: componentLabel(component.name),
      stateLabel: component.ok ? tr('admin.diag.on') : tr('admin.diag.off'),
    })),
  );
  const transportRows = $derived(
    options.map((option) => {
      const busy = transportBusy === switchKindFor(option);
      const locked = blockedReason !== '' || option.available === false;
      const error =
        transportError && transportError.kind === switchKindFor(option) ? transportError.message : '';
      return {
        kind: option.kind,
        hint: option.hint,
        current: isCurrentOption(status, option),
        busy,
        locked,
        title: tr(transportTitleKey(option.kind)),
        currentBadge: busy ? tr('admin.transport.switching') : tr('admin.transport.current'),
        actionBadge: locked ? tr('admin.transport.unavailable') : tr('admin.transport.switch'),
        confirm: busy
          ? tr('admin.transport.switching')
          : tr('admin.transport.confirm'),
        confirmBody: confirmBodyFor(option.kind),
        errorText: error ? tr('admin.transport.failed', { message: error }) : '',
      };
    }),
  );
  const startButtonText = $derived(
    serviceBusy ? tr('admin.console.working') : tr('admin.console.action.start'),
  );
  const pairingCtaText = $derived(
    pairingBusy ? tr('admin.pairing.creating') : tr('admin.console.action.pairing'),
  );
  const pairingButtonText = $derived(
    pairingBusy ? tr('admin.pairing.creating') : tr('admin.pairing.button'),
  );
  const serviceActionText = $derived(
    serviceBusy
      ? {
          start: tr('admin.service.working'),
          stop: tr('admin.service.working'),
          restart: tr('admin.service.working'),
        }
      : {
          start: tr('admin.service.start'),
          stop: tr('admin.service.stop'),
          restart: tr('admin.service.restart'),
        },
  );

  onMount(() => {
    const unsubscribe = localeStore.subscribe((value) => {
      localeName = value;
    });
    void initLocale().then(() => refresh());
    return unsubscribe;
  });

  function messageOf(error: unknown): string {
    if (error instanceof AdminError) return error.message;
    if (error instanceof Error) return error.message;
    return '';
  }

  function isForbidden(error: unknown): boolean {
    return error instanceof AdminError && error.status === 403;
  }

  async function refresh(): Promise<void> {
    refreshing = true;
    try {
      status = await loadAdminStatus();
      loadError = '';
      forbidden = false;
      updatedAtMs = Date.now();
    } catch (error) {
      if (isForbidden(error)) {
        forbidden = true;
        loadError = '';
      } else {
        loadError = messageOf(error);
      }
    }
    try {
      devices = await loadAdminDevices();
      devicesError = '';
    } catch (error) {
      if (isForbidden(error)) forbidden = true;
      devicesError = messageOf(error);
    } finally {
      loading = false;
      refreshing = false;
    }
  }

  async function runService(action: 'start' | 'stop' | 'restart'): Promise<void> {
    serviceBusy = true;
    serviceError = '';
    serviceMessage = '';
    try {
      const result = await controlService(action);
      serviceMessage = result.message || tr('admin.service.done');
      if (action === 'restart') {
        transportWaiting = true;
        const back = await waitForRelay();
        transportWaiting = false;
        if (!back) {
          serviceError = tr('admin.transport.restart_timeout');
          return;
        }
      }
      await refresh();
    } catch (error) {
      serviceError = messageOf(error);
    } finally {
      serviceBusy = false;
      transportWaiting = false;
    }
  }

  async function makePairingLink(): Promise<void> {
    pairingBusy = true;
    pairingError = '';
    try {
      pairing = await createPairingLink();
    } catch (error) {
      pairingError = messageOf(error);
    } finally {
      pairingBusy = false;
    }
  }

  function switchKindFor(option: AdminTransportOption): AdminTransportKind {
    // The server may name the running transport "tailscale"; the switch API
    // takes the explicit "tailscale-on" form.
    const kind = String(option.kind);
    return kind === 'tailscale' ? 'tailscale-on' : (kind as AdminTransportKind);
  }

  function confirmBodyFor(kind: string): string {
    const key = `admin.transport.confirm_body.${kind}`;
    const text = tr(key);
    return text === key ? tr('admin.transport.confirm_body') : text;
  }

  async function applySwitch(option: { kind: string }): Promise<void> {
    const kind = switchKindFor({ kind: option.kind } as AdminTransportOption);
    transportBusy = kind;
    transportError = null;
    transportMessage = null;
    confirmKind = null;
    try {
      const result = await switchTransport(kind);
      transportMessage = result.message || tr('admin.transport.switched');
      // Switching restarts the relay, which is the very server serving this
      // page. Wait for it to come back instead of failing on a dead socket.
      transportWaiting = true;
      const back = await waitForRelay();
      transportWaiting = false;
      if (!back) {
        transportError = { kind, message: tr('admin.transport.restart_timeout') };
        return;
      }
      await refresh();
    } catch (error) {
      transportError = { kind, message: messageOf(error) };
    } finally {
      transportWaiting = false;
      transportBusy = null;
    }
  }

  // Polls the status endpoint until the relay answers again. The relay
  // restarts itself when the transport changes, so the first attempts fail
  // with a connection error while it is coming back up.
  async function waitForRelay(attempts = 30, delayMs = 1000): Promise<boolean> {
    for (let attempt = 0; attempt < attempts; attempt += 1) {
      await new Promise((resolve) => setTimeout(resolve, delayMs));
      try {
        await loadAdminStatus();
        return true;
      } catch {
        // keep waiting
      }
    }
    return false;
  }

  async function copy(text: string, tag: string): Promise<void> {
    const ok = await copyText(text);
    copied = ok ? tag : 'failed';
    setTimeout(() => {
      if (copied === tag) copied = '';
    }, 2000);
  }

  function lastSeenLabel(device: AdminDevice): string {
    const relative = relativeTime(device.last_seen_at);
    return tr(relative.key, relative.params);
  }

  function readinessLabel(value: string | undefined): string {
    if (!value) return '—';
    const key = `admin.readiness.${value}`;
    const label = tr(key);
    return label === key ? value : label;
  }

  function transportHintLabel(value: string | undefined): string {
    if (!value) return '—';
    if (value === 'local') return tr('admin.transport.local');
    return value;
  }

  function serviceText(): string {
    if (status?.service?.installed === false) return tr('admin.service.not_installed');
    if (status?.service?.running) return tr('admin.service.running');
    return tr('admin.service.stopped');
  }

  function componentLabel(name: string): string {
    const key = `admin.diag.component.${name}`;
    const label = tr(key);
    return label === key ? name : label;
  }

  // Inline styles keep admin CSS inside the lazy chunk: vite concatenates every
  // <style> block into the initial app.css that mobile users pay for.
  const styles = {
    shell: 'max-width:960px;margin:0 auto;padding:2.75rem 1.5rem 5rem;color:var(--foreground,#e5e5e5);font-family:inherit;line-height:1.5;',
    header: 'display:flex;justify-content:space-between;align-items:flex-end;gap:1rem;flex-wrap:wrap;margin-bottom:1.75rem;',
    h1: 'font-size:1.65rem;margin:0;font-weight:680;letter-spacing:-0.015em;',
    summary: 'margin:0.5rem 0 0;color:var(--muted,#999);font-size:0.92rem;display:flex;align-items:center;gap:0.5rem;',
    headerActions: 'display:flex;flex-direction:column;align-items:flex-end;gap:0.4rem;',
    updated: 'font-size:0.75rem;color:var(--muted,#999);font-variant-numeric:tabular-nums;',
    card: 'border:1px solid var(--border,#333);border-radius:14px;padding:1.5rem;background:var(--card,#1e2025);box-shadow:var(--shadow-card,none);',
    hero: 'border:1px solid var(--border,#333);border-radius:16px;padding:1.75rem;background:var(--card,#1e2025);margin-bottom:1.25rem;',
    h2: 'font-size:1.05rem;margin:0 0 0.9rem;font-weight:640;letter-spacing:-0.01em;',
    h3: 'font-size:0.75rem;margin:1.5rem 0 0.6rem;color:var(--muted,#999);letter-spacing:0.06em;text-transform:uppercase;font-weight:600;',
    body: 'margin:0 0 1.1rem;color:var(--muted,#999);font-size:0.92rem;max-width:60ch;',
    actions: 'display:flex;gap:0.55rem;flex-wrap:wrap;align-items:center;',
    primary: 'appearance:none;border:none;border-radius:9px;background:var(--primary,#4c8dff);color:var(--primary-foreground,#fff);font-size:0.92rem;font-weight:620;padding:0.65rem 1.15rem;cursor:pointer;box-shadow:0 1px 2px rgb(0 0 0 / 0.25);',
    secondary: 'appearance:none;border:1px solid var(--border,#333);border-radius:9px;background:var(--secondary,#26282e);color:var(--foreground,#e5e5e5);font-size:0.88rem;padding:0.5rem 0.9rem;cursor:pointer;text-decoration:none;display:inline-block;',
    ghost: 'appearance:none;border:1px solid transparent;border-radius:9px;background:transparent;color:var(--muted,#999);font-size:0.82rem;padding:0.4rem 0.7rem;cursor:pointer;',
    danger: 'appearance:none;border:1px solid var(--danger,#f06670);border-radius:9px;background:transparent;color:var(--danger,#f06670);font-size:0.88rem;padding:0.5rem 0.9rem;cursor:pointer;',
    error: 'color:var(--danger,#f06670);font-size:0.88rem;margin:0.75rem 0 0;',
    warning: 'color:var(--warning,#e0a82e);font-size:0.88rem;margin:0 0 1rem;background:color-mix(in srgb, var(--warning,#e0a82e) 10%, transparent);border:1px solid color-mix(in srgb, var(--warning,#e0a82e) 25%, transparent);border-radius:10px;padding:0.7rem 0.85rem;',
    success: 'color:var(--success,#58b368);font-size:0.88rem;margin:0.75rem 0 0;',
    muted: 'color:var(--muted,#999);font-size:0.9rem;margin:0;',
    notice: 'margin:0.75rem 0 0;color:var(--muted,#999);font-size:0.8rem;',
    url: 'display:block;font-family:"DM Mono",ui-monospace,monospace;font-size:clamp(0.82rem,3.5vw,0.98rem);color:var(--foreground,#e5e5e5);text-decoration:none;padding:0.85rem 1rem;border:1px solid var(--border,#333);border-radius:10px;background:var(--input,#1a1b20);overflow-wrap:anywhere;',
    urlText: 'min-width:0;overflow-wrap:anywhere;',
    linkRow: 'display:flex;gap:0.5rem;align-items:stretch;margin-top:0.75rem;flex-wrap:wrap;',
    input: 'flex:1 1 240px;min-width:0;border:1px solid var(--border,#333);border-radius:9px;background:var(--input,#1a1b20);color:var(--foreground,#e5e5e5);padding:0.7rem 0.85rem;font-family:"DM Mono",ui-monospace,monospace;font-size:0.82rem;',
    grid: 'display:grid;grid-template-columns:repeat(auto-fit,minmax(320px,1fr));gap:1.25rem;align-items:start;margin-bottom:1.25rem;',
    list: 'list-style:none;margin:0;padding:0;display:grid;gap:0.55rem;',
    steps: 'margin:0;padding-left:1.1rem;display:grid;gap:0.45rem;color:var(--muted,#999);font-size:0.85rem;line-height:1.5;',
    step: 'padding-left:0.15rem;',
    option: 'border:1px solid var(--border,#333);border-radius:12px;background:var(--input,#1a1b20);overflow:hidden;',
    optionActive: 'border-color:color-mix(in srgb, var(--primary,#4c8dff) 55%, var(--border,#333));background:color-mix(in srgb, var(--primary,#4c8dff) 7%, var(--input,#1a1b20));',
    optionRow: 'display:flex;width:100%;text-align:left;align-items:center;gap:0.85rem;padding:0.95rem 1rem;background:transparent;border:none;color:inherit;font:inherit;cursor:pointer;',
    optionRowStatic: 'display:flex;width:100%;text-align:left;align-items:center;gap:0.85rem;padding:0.95rem 1rem;',
    radio: 'flex-shrink:0;width:0.95rem;height:0.95rem;border-radius:50%;border:2px solid var(--border,#333);box-sizing:border-box;',
    radioOn: 'flex-shrink:0;width:0.95rem;height:0.95rem;border-radius:50%;border:5px solid var(--primary,#4c8dff);box-sizing:border-box;',
    optionText: 'min-width:0;',
    optionTitle: 'font-size:0.95rem;font-weight:600;margin:0;',
    optionHint: 'margin:0.25rem 0 0;color:var(--muted,#999);font-size:0.82rem;line-height:1.45;',
    badge: 'flex-shrink:0;font-size:0.72rem;font-weight:600;border-radius:999px;padding:0.22rem 0.6rem;background:color-mix(in srgb, var(--primary,#4c8dff) 16%, transparent);color:var(--primary,#4c8dff);white-space:nowrap;',
    badgeMuted: 'flex-shrink:0;font-size:0.72rem;border-radius:999px;padding:0.22rem 0.6rem;border:1px solid var(--border,#333);color:var(--muted,#999);white-space:nowrap;',
    confirm: 'border-top:1px solid var(--border,#333);padding:0.9rem 1rem;display:grid;gap:0.7rem;background:color-mix(in srgb, var(--foreground,#fff) 2%, transparent);',
    confirmText: 'margin:0;font-size:0.88rem;color:var(--muted,#999);',
    device: 'display:grid;grid-template-columns:auto minmax(0,1fr) auto;gap:0.75rem;align-items:center;padding:0.6rem 0.7rem;border-radius:10px;',
    avatar: 'width:2.1rem;height:2.1rem;border-radius:50%;display:grid;place-items:center;font-size:0.78rem;font-weight:650;background:color-mix(in srgb, var(--primary,#4c8dff) 14%, transparent);color:var(--primary,#4c8dff);text-transform:uppercase;',
    deviceHead: 'display:flex;align-items:center;gap:0.5rem;flex-wrap:wrap;min-width:0;',
    deviceName: 'font-weight:600;font-size:0.92rem;overflow-wrap:anywhere;',
    deviceMeta: 'margin:0.15rem 0 0;color:var(--muted,#999);font-size:0.8rem;',
    deviceTime: 'color:var(--muted,#999);font-size:0.78rem;white-space:nowrap;font-variant-numeric:tabular-nums;',
    fields: 'margin:0;display:grid;grid-template-columns:repeat(auto-fit,minmax(220px,1fr));gap:0.55rem 1.5rem;',
    field: 'display:grid;grid-template-columns:minmax(4.5rem,max-content) 1fr;gap:0.35rem 1rem;font-size:0.88rem;align-items:baseline;',
    dt: 'color:var(--muted,#999);white-space:nowrap;',
    dd: 'margin:0;font-variant-numeric:tabular-nums;text-align:left;overflow-wrap:anywhere;',
    components: 'list-style:none;margin:0.75rem 0 0;padding:0;display:grid;grid-template-columns:repeat(auto-fill,minmax(140px,1fr));gap:0.5rem;',
    component: 'display:flex;align-items:center;gap:0.45rem;font-size:0.85rem;color:var(--muted,#999);',
    summaryRow: 'cursor:pointer;font-size:1.02rem;font-weight:600;list-style:none;display:flex;align-items:center;gap:0.5rem;',
  } as const;
</script>

<svelte:head>
  <title>{tr('admin.title')}</title>
</svelte:head>

<main style={styles.shell}>
  <header style={styles.header}>
    <div>
      <h1 style={styles.h1}>{tr('admin.console.title')}</h1>
      <p style={styles.summary}>
        <span style={`width:8px;height:8px;border-radius:50%;background:${summaryColor};flex-shrink:0;`}></span>
        <span>{tr(summary.key)}</span>
      </p>
    </div>
    <div style={styles.headerActions}>
      <button
        type="button"
        style={styles.secondary}
        disabled={refreshing || loading}
        onclick={() => void refresh()}
      >
        {refreshText}
      </button>
      {#if updatedText}
        <span style={styles.updated}>{updatedText}</span>
      {/if}
    </div>
  </header>

  {#if forbidden}
    <section style={styles.card} role="alert">
      <h2 style={styles.h2}>{tr('admin.console.forbidden_title')}</h2>
      <p style={styles.error}>{tr('admin.console.forbidden')}</p>
    </section>
  {:else if loading}
    <section style={styles.card}>
      <p style={styles.muted}>{tr('admin.console.loading')}</p>
    </section>
  {:else if loadError}
    <section style={styles.card} role="alert">
      <p style={styles.error}>{tr('admin.console.load_failed')}</p>
      {#if loadError}<p style={styles.muted}>{loadError}</p>{/if}
      <div style={styles.actions}>
        <button type="button" style={styles.secondary} onclick={() => void refresh()}>
          {tr('admin.console.retry')}
        </button>
      </div>
    </section>
  {:else if status}
    <!-- 主结论卡 -->
    <section
      style={`${styles.hero};background:linear-gradient(155deg,color-mix(in srgb, ${summaryColor} 10%, var(--card,#1e2025)) 0%,var(--card,#1e2025) 60%);border-color:color-mix(in srgb, ${summaryColor} 34%, var(--border,#333));`}
    >
      <h2 style="margin:0 0 0.45rem;font-size:1.4rem;font-weight:660;letter-spacing:-0.015em;">
        {tr(conclusion.titleKey)}
      </h2>
      <p style={`${styles.body};color:var(--muted,#999);`}>{tr(conclusion.bodyKey)}</p>

      {#if conclusion.kind === 'ready' && publicUrl}
        <div style={styles.linkRow}>
          <a
            style={`${styles.url};flex:1 1 280px;`}
            href={publicUrl}
            target="_blank"
            rel="noreferrer"
            aria-label={tr('admin.console.ready.url_label')}
          >
            <span style={styles.urlText}>{publicUrl}</span>
          </a>
          <button type="button" style={styles.secondary} onclick={() => void copy(publicUrl, 'url')}>
            {copyUrlText}
          </button>
        </div>
      {/if}

      <div style={`${styles.actions};margin-top:1.1rem;`}>
        {#if conclusion.action === 'start'}
          <button
            type="button"
            style={styles.primary}
            disabled={serviceBusy}
            onclick={() => void runService('start')}
          >
            {startButtonText}
          </button>
        {:else}
          <button
            type="button"
            style={styles.primary}
            disabled={pairingBusy}
            onclick={() => void makePairingLink()}
          >
            {pairingCtaText}
          </button>
        {/if}
      </div>
      {#if serviceError}
        <p style={styles.error}>{tr('admin.service.failed', { message: serviceError })}</p>
      {/if}
      {#if serviceMessage}
        <p style={styles.success}>{serviceMessage}</p>
      {/if}
    </section>

    <div style={styles.grid}>
    <!-- 手机配对卡 -->
    <section style={styles.card}>
      <h2 style={styles.h2}>{tr('admin.pairing.title')}</h2>
      {#if conclusion.action === 'start'}
        <div style={styles.actions}>
          <button
            type="button"
            style={styles.primary}
            disabled={pairingBusy}
            onclick={() => void makePairingLink()}
          >
            {pairingButtonText}
          </button>
        </div>
      {/if}
      {#if pairingError}
        <p style={styles.error}>{tr('admin.pairing.failed', { message: pairingError })}</p>
      {/if}
      {#if pairing}
        <div style={styles.linkRow}>
          <input
            style={styles.input}
            readonly
            value={pairingLink}
            aria-label={tr('admin.pairing.link_label')}
            onfocus={(event) => event.currentTarget.select()}
          />
          <button type="button" style={styles.secondary} onclick={() => void copy(pairingLink, 'pairing')}>
            {copyPairingText}
          </button>
        </div>
        <p style={styles.notice}>{tr('admin.pairing.notice')}</p>
      {/if}

      <h3 style={styles.h3}>{tr('admin.pairing.devices', { count: devices.length })}</h3>
      {#if devicesError}
        <p style={styles.error}>{tr('admin.pairing.load_failed')}</p>
      {:else if deviceRows.length === 0}
        <p style={styles.muted}>{tr('admin.pairing.devices_empty')}</p>
        <h3 style={styles.h3}>{tr('admin.pairing.steps_title')}</h3>
        <ol style={styles.steps}>
          <li style={styles.step}>{tr('admin.pairing.step_one')}</li>
          <li style={styles.step}>{tr('admin.pairing.step_two')}</li>
          <li style={styles.step}>{tr('admin.pairing.step_three')}</li>
        </ol>
      {:else}
        <ul style={styles.list}>
          {#each deviceRows as device (device.id)}
            <li style={styles.device}>
              <span style={styles.avatar}>{device.initial}</span>
              <div style={styles.optionText}>
                <div style={styles.deviceHead}>
                  <span style={styles.deviceName}>{device.name}</span>
                  {#if device.current}
                    <span style={styles.badge}>{tr('admin.pairing.current_device')}</span>
                  {/if}
                </div>
                <p style={styles.deviceMeta}>{device.roleLabel}</p>
              </div>
              <span style={styles.deviceTime}>{device.seenLabel}</span>
            </li>
          {/each}
        </ul>
      {/if}
    </section>

    <!-- 远程方式卡 -->
    <section style={styles.card}>
      <h2 style={styles.h2}>{tr('admin.transport.title')}</h2>
      <p style={styles.body}>{tr('admin.transport.hint')}</p>
      {#if blockedText}
        <p style={styles.warning}>{blockedText}</p>
      {/if}
      {#if transportRows.length === 0}
        <p style={styles.muted}>{tr('admin.transport.empty')}</p>
      {:else}
        <ul style={styles.list}>
          {#each transportRows as row (row.kind)}
            <li style={`${styles.option};${row.current ? styles.optionActive : ''}`}>
              {#if row.current}
                <div style={styles.optionRowStatic}>
                  <span style={styles.radioOn}></span>
                  <div style={styles.optionText}>
                    <p style={styles.optionTitle}>{row.title}</p>
                    {#if row.hint}<p style={styles.optionHint}>{row.hint}</p>{/if}
                  </div>
                  <span style={styles.badge}>{row.currentBadge}</span>
                </div>
              {:else}
                <button
                  type="button"
                  style={`${styles.optionRow};${row.locked || row.busy ? 'opacity:0.55;cursor:not-allowed;' : ''}`}
                  disabled={row.locked || row.busy}
                  onclick={() => (confirmKind = row.kind)}
                >
                  <span style={styles.radio}></span>
                  <div style={styles.optionText}>
                    <p style={styles.optionTitle}>{row.title}</p>
                    {#if row.hint}<p style={styles.optionHint}>{row.hint}</p>{/if}
                  </div>
                  <span style={styles.badgeMuted}>{row.actionBadge}</span>
                </button>
              {/if}

              {#if confirmKind === row.kind}
                <div style={styles.confirm}>
                  <p style={styles.confirmText}>{row.confirmBody}</p>
                  <div style={styles.actions}>
                    <button
                      type="button"
                      style={styles.primary}
                      disabled={row.busy}
                      onclick={() => void applySwitch(row)}
                    >
                      {row.confirm}
                    </button>
                    <button
                      type="button"
                      style={styles.secondary}
                      disabled={row.busy}
                      onclick={() => (confirmKind = null)}
                    >
                      {tr('admin.transport.cancel')}
                    </button>
                  </div>
                </div>
              {/if}

              {#if row.errorText}
                <div style={styles.confirm}>
                  <p style={styles.error}>{row.errorText}</p>
                </div>
              {/if}
            </li>
          {/each}
        </ul>
        {#if transportMessage}
          <p style={styles.success}>{transportMessage}</p>
        {/if}
        {#if transportWaiting}
          <p style={styles.warning}>{tr('admin.transport.restarting')}</p>
        {/if}
      {/if}
    </section>
    </div>

    <!-- 诊断卡 -->
    <section style={styles.card}>
      <details>
        <summary style={styles.summaryRow}>{tr('admin.diag.title')}</summary>
        <dl style={styles.fields} style:margin-top="0.9rem">
          {#each diagRows as row (row.key)}
            <div style={styles.field}>
              <dt style={styles.dt}>{row.label}</dt>
              <dd style={styles.dd}>{row.value}</dd>
            </div>
          {/each}
        </dl>

        {#if componentRows.length > 0}
          <h3 style={styles.h3}>{tr('admin.diag.components')}</h3>
          <ul style={styles.components}>
            {#each componentRows as component (component.name)}
              <li style={styles.component}>
                <span
                  style={`width:8px;height:8px;border-radius:50%;flex-shrink:0;background:${component.ok ? 'var(--success,#58b368)' : 'var(--danger,#f06670)'};`}
                ></span>
                <span>{component.label}</span>
                <span>{component.stateLabel}</span>
              </li>
            {/each}
          </ul>
        {/if}

        <h3 style={styles.h3}>{tr('admin.service.title')}</h3>
        <div style={styles.actions}>
          {#if status.service?.running}
            <button
              type="button"
              style={styles.danger}
              disabled={serviceBusy}
              onclick={() => void runService('stop')}
            >
              {serviceActionText.stop}
            </button>
            <button
              type="button"
              style={styles.secondary}
              disabled={serviceBusy}
              onclick={() => void runService('restart')}
            >
              {serviceActionText.restart}
            </button>
          {:else}
            <button
              type="button"
              style={styles.primary}
              disabled={serviceBusy}
              onclick={() => void runService('start')}
            >
              {serviceActionText.start}
            </button>
          {/if}
        </div>
        {#if serviceError}
          <p style={styles.error}>{tr('admin.service.failed', { message: serviceError })}</p>
        {/if}
        {#if serviceMessage}
          <p style={styles.success}>{serviceMessage}</p>
        {/if}
      </details>
    </section>
  {/if}
</main>
