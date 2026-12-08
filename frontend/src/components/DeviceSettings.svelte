<script lang="ts">
  import { i18n } from '$lib/i18n';
  import { copyText } from '$lib/clipboard';
  import { tick } from 'svelte';
  import AppDialog from '$components/ui/AppDialog.svelte';
  import Button from '$components/ui/Button.svelte';
  import Card from '$components/ui/Card.svelte';
  import { qrBitmap, type QrBitmap } from '$lib/qr';
  import {
    createDeviceInvitation,
    renameDevice,
    resetDevices,
    revokeDevice,
    type CreateInvitationIntent,
    type DeviceIntentHandler,
    type DeviceRole,
    type DeviceSummary,
    type RenameDeviceIntent,
    type ResetDevicesIntent,
    type RevokeDeviceIntent,
  } from '$lib/device-auth';

  let {
    relayId,
    relayLabel,
    devices,
    currentDeviceId = '',
    connected,
    canAdminister,
    canInvite = true,
    onRename,
    onInvite,
    onRevoke,
    onReset,
    onForgetCurrent,
    onQrCode,
  }: {
    relayId: string;
    relayLabel: string;
    devices: readonly DeviceSummary[];
    currentDeviceId?: string;
    connected: boolean;
    canAdminister: boolean;
    canInvite?: boolean;
    onRename: DeviceIntentHandler<RenameDeviceIntent>;
    onInvite: DeviceIntentHandler<CreateInvitationIntent, string>;
    onRevoke: DeviceIntentHandler<RevokeDeviceIntent>;
    onReset: DeviceIntentHandler<ResetDevicesIntent>;
    onForgetCurrent: () => Promise<void>;
    // The relay encodes the pairing QR; without one the link stands alone.
    onQrCode?: (text: string) => Promise<{ size: unknown; modules: unknown }>;
  } = $props();

  let renameTarget = $state<DeviceSummary | null>(null);
  let revokeTarget = $state<DeviceSummary | null>(null);
  let renameOpen = $state(false);
  let inviteOpen = $state(false);
  let revokeOpen = $state(false);
  let resetOpen = $state(false);
  let forgetOpen = $state(false);
  let name = $state('');
  let inviteName = $state('');
  let inviteRole = $state<DeviceRole>('reader');
  let resetConfirmation = $state('');
  let actionBusy = $state(false);
  let status = $state('');
  let error = $state(false);
  let invitationLink = $state('');
  let safeButton = $state<HTMLButtonElement | null>(null);
  let nameInput = $state<HTMLInputElement | null>(null);
  let invitationQr = $state<QrBitmap | null>(null);

  $effect(() => {
    const link = invitationLink;
    invitationQr = null;
    if (!link || !onQrCode) return;
    let current = true;
    void onQrCode(link).then((result) => {
      if (current) invitationQr = qrBitmap(result.size, result.modules);
    }).catch(() => { /* The link itself is still shown and copyable. */ });
    return () => { current = false; };
  });

  const currentDevice = $derived(devices.find((device) => device.deviceId === currentDeviceId));
  const sortedDevices = $derived([...devices].sort((left, right) => {
    if (left.deviceId === currentDeviceId) return -1;
    if (right.deviceId === currentDeviceId) return 1;
    return (right.lastSeenAt ?? 0) - (left.lastSeenAt ?? 0) || left.name.localeCompare(right.name);
  }));

  $effect(() => {
    if (!renameOpen) renameTarget = null;
    if (!revokeOpen) revokeTarget = null;
  });

  async function focusSafeButton() {
    await tick();
    safeButton?.focus();
  }

  async function beginRename(device: DeviceSummary) {
    renameTarget = device;
    name = device.name;
    renameOpen = true;
    await tick();
    nameInput?.focus();
    nameInput?.select();
  }

  async function beginInvite() {
    inviteName = '';
    inviteRole = 'reader';
    invitationLink = '';
    inviteOpen = true;
    await tick();
    nameInput?.focus();
  }

  function beginRevoke(device: DeviceSummary) {
    revokeTarget = device;
    revokeOpen = true;
    void focusSafeButton();
  }

  function beginReset() {
    resetConfirmation = '';
    resetOpen = true;
    void focusSafeButton();
  }

  function beginForget() {
    forgetOpen = true;
    void focusSafeButton();
  }

  async function run(action: () => Promise<void>, success: string, close: () => void) {
    actionBusy = true;
    status = '';
    error = false;
    try {
      await action();
      close();
      status = success;
    } catch (cause) {
      error = true;
      status = cause instanceof Error && cause.message ? cause.message : $i18n('device.action_failed');
    } finally {
      actionBusy = false;
    }
  }

  function submitRename(event: SubmitEvent) {
    event.preventDefault();
    const target = renameTarget;
    if (!target) return;
    void run(
      () => renameDevice({ relayId, deviceId: target.deviceId, name }, onRename),
      $i18n('device.name_saved'),
      () => { renameOpen = false; },
    );
  }

  function submitInvite(event: SubmitEvent) {
    event.preventDefault();
    void run(
      async () => {
        invitationLink = await createDeviceInvitation({ relayId, name: inviteName, role: inviteRole }, onInvite);
      },
      $i18n('device.invite_created'),
      () => { inviteOpen = false; },
    );
  }

  function confirmRevoke() {
    const target = revokeTarget;
    if (!target) return;
    void run(
      () => revokeDevice({ relayId, deviceId: target.deviceId }, onRevoke),
      $i18n('device.revoked', { name: target.name }),
      () => { revokeOpen = false; },
    );
  }

  function confirmReset() {
    if (resetConfirmation !== 'RESET') return;
    void run(
      () => resetDevices({ relayId }, onReset),
      $i18n('device.all_reset'),
      () => { resetOpen = false; },
    );
  }

  function confirmForget() {
    if (!connected) return;
    void run(
      onForgetCurrent,
      $i18n('device.browser_revoked'),
      () => { forgetOpen = false; },
    );
  }

  const dateFormatter = new Intl.DateTimeFormat(undefined, {
    dateStyle: 'medium',
    timeStyle: 'short',
  });

  function formatDate(value: number | undefined): string {
    if (!value) return $i18n('device.never');
    return dateFormatter.format(new Date(value));
  }
  async function copyInvitationLink(): Promise<void> {
    if (!invitationLink) return;
    if (await copyText(invitationLink)) {
      status = $i18n('device.invite_copied');
      error = false;
    } else {
      status = $i18n('device.invite_copy_failed');
      error = true;
    }
  }
</script>

<Card aria-labelledby={`device-settings-${relayId}`}>
  <div class="device-settings">
    <header class="device-heading">
      <div>
        <h3 id={`device-settings-${relayId}`}>{$i18n('devices.title')}</h3>
        <p class="hint">{relayLabel}</p>
      </div>
      {#if canAdminister}
        <Button
          variant="secondary"
          size="sm"
          disabled={actionBusy || !connected || !canInvite}
          title={canInvite ? $i18n('device.invite_another') : $i18n('store.no_invite_address')}
          onclick={beginInvite}
        >{$i18n('devices.invite')}</Button>
      {/if}
    </header>

    <p class="hint storage-notice">
      {$i18n('devices.credentials_hint')}
    </p>

    {#if status}
      <p class:error role={error ? 'alert' : 'status'} aria-live="polite">{status}</p>
    {/if}
    {#if invitationLink}
      <div class="invitation-link" data-settings-pinned>
        <label class="field-label" for={`device-invitation-${relayId}`}>{$i18n('devices.one_use_link')}</label>
        <input id={`device-invitation-${relayId}`} readonly value={invitationLink} />
        {#if invitationQr}
          <svg
            class="invitation-qr"
            viewBox={`-2 -2 ${invitationQr.size + 4} ${invitationQr.size + 4}`}
            role="img"
            aria-label={$i18n('devices.scan_invitation')}
          >
            <rect x={-2} y={-2} width={invitationQr.size + 4} height={invitationQr.size + 4} fill="#fff" />
            <path d={invitationQr.path} fill="#000" />
          </svg>
          <p class="hint">{$i18n('devices.scan_or_copy')}</p>
        {/if}
        <Button variant="secondary" onclick={copyInvitationLink}>{$i18n('devices.copy_link')}</Button>
      </div>
    {/if}

    {#if currentDevice}
      <section class="current-summary" aria-label={$i18n('devices.current_device')}>
        <span>{$i18n('devices.current_device')}</span>
        <strong>{currentDevice.name}</strong>
        <span class="role role-{currentDevice.role}">{currentDevice.role === 'controller' ? 'Controller' : 'Reader'}</span>
      </section>
    {/if}

    <div class="device-list-heading">
      <h4>{$i18n('devices.paired')}</h4>
      <span>{devices.length}</span>
    </div>

    {#if sortedDevices.length}
      <ul class="device-list">
        {#each sortedDevices as device (device.deviceId)}
          <li>
            <article class="device-row" aria-label={`${device.name}, ${device.role}`}>
              <div class="device-primary">
                <div class="device-name-line">
                  <strong>{device.name}</strong>
                  {#if device.deviceId === currentDeviceId}<span class="current-label">{$i18n('devices.this_browser')}</span>{/if}
                </div>
                <dl>
                  <div><dt>{$i18n('devices.role')}</dt><dd>{device.role === 'controller' ? 'Controller' : 'Reader'}</dd></div>
                  <div><dt>{$i18n('devices.paired_state')}</dt><dd>{formatDate(device.pairedAt)}</dd></div>
                  <div><dt>{$i18n('devices.last_seen')}</dt><dd>{formatDate(device.lastSeenAt)}</dd></div>
                </dl>
              </div>
              {#if canAdminister}
                <div class="device-actions">
                  <Button variant="ghost" size="sm" disabled={actionBusy || !connected} onclick={() => beginRename(device)}>
                    {$i18n('common.rename')}
                  </Button>
                  <Button variant="danger" size="sm" disabled={actionBusy || !connected} onclick={() => beginRevoke(device)}>
                    {$i18n('devices.revoke')}
                  </Button>
                </div>
              {/if}
            </article>
          </li>
        {/each}
      </ul>
    {:else}
      <p class="hint">{$i18n('devices.none_returned')}</p>
    {/if}

    <div class="danger-actions">
      {#if currentDeviceId}
        <Button variant="secondary" disabled={actionBusy} onclick={beginForget}>{$i18n('devices.forget')}</Button>
      {/if}
      {#if canAdminister}
        <Button variant="danger" disabled={actionBusy || !connected || devices.length === 0} onclick={beginReset}>
          {$i18n('devices.reset_all')}
        </Button>
      {/if}
    </div>
  </div>
</Card>

<AppDialog id={`rename-device-${relayId}`} bind:open={renameOpen} title={$i18n('devices.rename_device')} description={$i18n('devices.names_hint')}>
  <form class="form-stack" onsubmit={submitRename}>
    <label for={`rename-device-name-${relayId}`}>{$i18n('devices.device_name')}</label>
    <input bind:this={nameInput} id={`rename-device-name-${relayId}`} bind:value={name} maxlength="64" autocomplete="off" required />
    <div class="dialog-actions">
      <Button type="submit" disabled={actionBusy}>{$i18n('common.save')}</Button>
      <Button variant="ghost" disabled={actionBusy} onclick={() => { renameOpen = false; }}>{$i18n('common.cancel')}</Button>
    </div>
  </form>
</AppDialog>

<AppDialog id={`invite-device-${relayId}`} bind:open={inviteOpen} title={$i18n('devices.invite')} description={$i18n('devices.invite_desc')}>
  <form class="form-stack" onsubmit={submitInvite}>
    <label for={`invite-device-name-${relayId}`}>{$i18n('devices.device_name')}</label>
    <input bind:this={nameInput} id={`invite-device-name-${relayId}`} bind:value={inviteName} maxlength="64" autocomplete="off" required />
    <label for={`invite-device-role-${relayId}`}>{$i18n('devices.role')}</label>
    <select id={`invite-device-role-${relayId}`} bind:value={inviteRole}>
      <option value="reader">{$i18n('devices.reader_desc')}</option>
      <option value="controller">{$i18n('devices.controller_desc')}</option>
    </select>
    <p class="hint">{$i18n('devices.link_secret_hint')}</p>
    <div class="dialog-actions">
      <Button type="submit" disabled={actionBusy || !connected}>{$i18n('devices.create_invitation')}</Button>
      <Button variant="ghost" disabled={actionBusy} onclick={() => { inviteOpen = false; }}>{$i18n('common.cancel')}</Button>
    </div>
  </form>
</AppDialog>

<AppDialog id={`revoke-device-${relayId}`} bind:open={revokeOpen} title={$i18n('devices.revoke_device')} description={revokeTarget ? $i18n('device.revoke_named', { name: revokeTarget.name }) : $i18n('device.revoke_this')}>
  <div class="form-stack">
    <p class="warning" role="alert">{$i18n('devices.revoke_effect')}</p>
    <div class="dialog-actions">
      <Button variant="danger" disabled={actionBusy || !connected} onclick={confirmRevoke}>{$i18n('devices.confirm_revoke')}</Button>
      <button class="safe-cancel" bind:this={safeButton} disabled={actionBusy} onclick={() => { revokeOpen = false; }}>{$i18n('common.cancel')}</button>
    </div>
  </div>
</AppDialog>

<AppDialog id={`reset-devices-${relayId}`} bind:open={resetOpen} title={$i18n('devices.reset_all')} description={$i18n('devices.reset_all_desc')}>
  <div class="form-stack">
    <p class="warning" role="alert">{$i18n('devices.reset_warning')}</p>
    <label for={`reset-device-confirmation-${relayId}`}>{$i18n('devices.type_reset')}</label>
    <input id={`reset-device-confirmation-${relayId}`} bind:value={resetConfirmation} autocomplete="off" />
    <div class="dialog-actions">
      <Button variant="danger" disabled={actionBusy || !connected || resetConfirmation !== 'RESET'} onclick={confirmReset}>{$i18n('devices.confirm_reset')}</Button>
      <button class="safe-cancel" bind:this={safeButton} disabled={actionBusy} onclick={() => { resetOpen = false; }}>{$i18n('common.cancel')}</button>
    </div>
  </div>
</AppDialog>

<AppDialog id={`forget-device-${relayId}`} bind:open={forgetOpen} title={$i18n('devices.forget')} description={$i18n('devices.forget_desc')}>
  <div class="form-stack">
    {#if connected}
      <p class="warning" role="alert">{$i18n('devices.forget_order')}</p>
    {:else}
      <p class="warning" role="alert">{$i18n('devices.forget_offline')}</p>
    {/if}
    <div class="dialog-actions">
      <Button variant="danger" disabled={actionBusy || !connected} onclick={confirmForget}>{$i18n('devices.confirm_forget')}</Button>
      <button class="safe-cancel" bind:this={safeButton} disabled={actionBusy} onclick={() => { forgetOpen = false; }}>{$i18n('common.cancel')}</button>
    </div>
  </div>
</AppDialog>

<style>
  .device-settings { display: grid; gap: 1rem; }
  .device-heading, .device-list-heading, .device-name-line { display: flex; align-items: center; gap: .65rem; }
  .device-heading, .device-list-heading { justify-content: space-between; }
  .device-heading h3, .device-list-heading h4, .device-heading p { margin: 0; }
  .device-heading p { color: var(--muted); }
  .device-list-heading h4 { font-size: .82rem; }
  .device-list-heading span { color: var(--muted); font-size: .74rem; }
  .storage-notice { margin: 0; }
  .current-summary { display: flex; align-items: center; flex-wrap: wrap; gap: .5rem; padding: .75rem; border-radius: .75rem; background: var(--secondary); }
  .current-summary > span:first-child { color: var(--muted); }
  .role, .current-label { border: 1px solid var(--border); border-radius: 999px; padding: .15rem .45rem; font-size: .75rem; }
  .role-controller { border-color: var(--primary); }
  .device-list { display: grid; gap: .65rem; margin: 0; padding: 0; list-style: none; }
  .device-row { display: flex; align-items: flex-start; justify-content: space-between; gap: .8rem; padding: .8rem 0; border-top: 1px solid var(--border); }
  .device-primary { min-width: 0; flex: 1; }
  .device-name-line strong { overflow-wrap: anywhere; }
  dl { display: flex; flex-wrap: wrap; gap: .4rem 1rem; margin: .55rem 0 0; }
  dl div { display: flex; gap: .3rem; font-size: .8rem; }
  dt { color: var(--muted); }
  dd { margin: 0; }
  /* Actions span the card so a thumb has the whole row to aim at. */
  .device-actions, .danger-actions { display: grid; grid-auto-flow: column; grid-auto-columns: 1fr; gap: .5rem; }
  .danger-actions { padding-top: .25rem; }
  .invitation-link { display: grid; gap: .5rem; justify-items: stretch; }
  .invitation-qr { width: min(14rem, 100%); height: auto; justify-self: center; border-radius: .5rem; }
  .error { color: var(--danger); }
  .safe-cancel { min-height: 2.5rem; padding: 0 1rem; border: 0; border-radius: .5rem; background: transparent; color: inherit; font: inherit; cursor: pointer; }
  .safe-cancel:focus-visible { outline: 2px solid var(--primary); outline-offset: 2px; }
  .safe-cancel:disabled { cursor: default; opacity: .5; }
  @media (max-width: 36rem) {
    .device-row { display: grid; }
  }
</style>
