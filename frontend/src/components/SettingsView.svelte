<script lang="ts">
  import { i18n } from '$lib/i18n';
  import SettingsSearch from '$components/SettingsSearch.svelte';
  import { settingsUpdateLabel } from '$lib/update-reload';
  import { copyText } from '$lib/clipboard';
  import { onMount } from 'svelte';
  import DeviceSettings from '$components/DeviceSettings.svelte';
  import PiIntegration from '$components/PiIntegration.svelte';
  import NotificationSettings from '$components/NotificationSettings.svelte';
  import PairDeferredRelay from '$components/PairDeferredRelay.svelte';
  import ScanSetupCode from '$components/ScanSetupCode.svelte';
  import StatusMark from '$components/StatusMark.svelte';
  import { connectionMarks, relayStatusMark } from '$lib/status-marks';
  import AppDialog from '$components/ui/AppDialog.svelte';
  import AppSwitch from '$components/ui/AppSwitch.svelte';
  import Button from '$components/ui/Button.svelte';
  import Card from '$components/ui/Card.svelte';
  import {
    AGENT_VIEWS,
    APP_ASSET_VERSION,
    APP_BUILD_ID,
    APP_VERSION,
    canInviteFrom,
    HOME_LAYOUTS,
    INTERFACE_SIZES,
    runningAsInstalledApp,
    TERMINAL_HISTORY_OPTIONS,
    TERMINAL_REFRESH_LABELS,
    TERMINAL_REFRESH_OPTIONS,
    THEMES,
    type AgentView,
    type HomeLayout,
    type InterfaceSize,
    type TerminalHistoryLines,
    type TerminalRefreshInterval,
    type Theme,
  } from '$lib/config';
  import {
    setSpeechEnabled,
    setSpeechLanguage,
    SPEECH_LANGUAGES,
    speechEnabled,
    speechLanguage,
    speechLanguageLabel,
    speechState,
    stopSpeech,
  } from '$lib/speech';
  import {
    defaultAgentView,
    homeLayout,
    interfaceSize,
    setDefaultAgentView,
    setHomeLayout,
    setInterfaceSize,
    setTerminalHeightLease,
    setTerminalResizeSession,
    setTerminalHistoryLines,
    setTerminalRefreshInterval,
    setTerminalWakeLock,
    setTheme,
    terminalHeightLease,
    terminalResizeSession,
    terminalWakeLock,
    terminalHistoryLines,
    terminalRefreshInterval,
    theme,
  } from '$lib/preferences';
  import { relayVersionMeta } from '$lib/protocol';
  import {
    notificationsSupported,
    pushPreferences,
    pushSupported,
    refreshPushPreferences,
    removeRelayPushSubscription,
    sendPushPolicy,
    sendTargetedPushTest,
    toggleNotifications,
  } from '$lib/push';
  import {
    defaultDevicePushPolicy,
    type NotificationPlatformInfo,
    type NotificationPolicyScope,
    type PushTestState,
  } from '$lib/push-policy';
  import {
    deviceVerificationEnabled,
    deviceVerificationSupported,
    securityState,
    setDeviceVerificationRequired,
  } from '$lib/security';
  import { wakeLockState } from '$lib/wake-lock';
  import { relayStore } from '$lib/store';
  import { reloadRisk, reloadRiskMessage, type ReloadRisk } from '$lib/reload-guard';
  import {
    appUpdateStatus,
    CHECKOUT_UPDATE_COMMAND,
    beginUpdateProgress,
    checkAppUpdate,
    MANAGED_UPDATE_COMMAND,
    ownerUpdateReady,
    relayNeedsManualBootstrap,
    relayUpdateMeta,
    relayUpdateRunning,
    queueUpdateProgressForReload,
    reloadApp,
    safeUpdateAction,
    setUpdateProgressError,
    type SafeUpdateAction,
  } from '$lib/updates';
  import type { AppUpdateStatus, RelayConfig, RelayConnectionView, RelaySpeechVoice } from '$lib/types';

  function herdrWarnings(features: Record<string, { state: string; reason: string }> | undefined): string {
    const labels: Record<string, string> = {
      ordinary_json: $i18n('settings.feature_herdr_api'),
      'workspace.move_block': $i18n('settings.feature_workspace_move'),
      'workspace.reordered': $i18n('settings.feature_workspace_reorder'),
      'pane.read': $i18n('settings.feature_terminal_reads'),
      'tab.move': $i18n('settings.feature_tab_move'),
      'client_shell.endpoint': $i18n('settings.feature_client_endpoint'),
    };
    return Object.entries(features || {})
      .filter(([, feature]) => {
        if (feature.state === 'supported') return false;
        // Optional features may not be probed until used, or advertised at all.
        // Neither is evidence of a failed check or an incompatible server.
        return feature.state !== 'unknown'
          || !['not_checked', 'not_advertised'].includes(feature.reason);
      })
      .map(([name, feature]) => {
        const label = labels[name] || name;
        const message = feature.state === 'unsupported'
          ? feature.reason === 'method_not_supported' ? $i18n('settings.feature_upgrade_needed') : $i18n('settings.feature_unavailable')
          : feature.reason === 'reconnect_required' ? $i18n('settings.feature_rechecking') : $i18n('settings.feature_could_not_check');
        return `${label}: ${message}`;
      })
      .join(' · ');
  }

  const APP_DEPLOY_SETUP_COMMAND = 'herdr plugin action invoke configure-app-deploy --plugin herdr-mobile-relay.events';


  let { readOnlyRelayIds = new Set<string>() }: { readOnlyRelayIds?: Set<string> } = $props();

  const relays = relayStore.relayConfigs;
  const connections = relayStore.connections;
  const agents = relayStore.agents;
  const notificationBusy = relayStore.notificationBusy;
  const devices = relayStore.devices;
  const pushPolicies = relayStore.pushPolicies;
  const pushTests = relayStore.pushTests;
  const appUpdate = appUpdateStatus;
  let previousAppUpdate = $state<AppUpdateStatus | null>(null);
  let checkingUpdates = $state(false);
  const appUpdateChecking = $derived(checkingUpdates || $appUpdate.state === 'checking');
  let searchRoot = $state<HTMLElement>();
  const appUpdateForLayout = $derived(
    appUpdateChecking && previousAppUpdate ? previousAppUpdate : $appUpdate,
  );
  const wakeLockStatus = $derived.by(() => {
    if (!$terminalWakeLock) return $i18n('settings.wakelock_off');
    if (!('wakeLock' in navigator)) return $i18n('settings.wakelock_unavailable');
    return {
      disabled: $i18n('settings.wakelock_ready'),
      unsupported: $i18n('settings.wakelock_unavailable'),
      requesting: $i18n('settings.wakelock_requesting'),
      active: $i18n('settings.wakelock_active'),
      released: $i18n('settings.wakelock_released'),
      failed: $i18n('settings.wakelock_failed'),
    }[$wakeLockState];
  });
  $effect(() => {
    if (!appUpdateChecking) previousAppUpdate = $appUpdate;
  });

  onMount(refreshPushPreferences);

  let relayLabel = $state('');
  let relayUrl = $state('');
  let relayToken = $state('');
  let deviceLock = $state(deviceVerificationEnabled());
  let updateOpen = $state(false);
  let pendingUpdateAction = $state<SafeUpdateAction | null>(null);
  let pendingReloadRisk = $state<ReloadRisk | null>(null);
  let manualRelayId = $state('');
  let manualOpen = $state(false);
  let removalRelayId = $state('');
  let removalOpen = $state(false);
  let busyRelayId = $state('');
  let speechVoiceBusy = $state<string[]>([]);
  const speechVoiceRequested = new Set<string>();
  function isReadOnlyRelay(relayId: string): boolean {
    return readOnlyRelayIds.has(relayId);
  }

  const relayRows = $derived($relays.map((relay) => ({
    relay,
    connection: $connections.get(relay.id),
  })));
  const connectedCount = $derived([...$connections.values()].filter((connection) => connection.status === 'connected').length);
  const heightLeaseSupported = $derived([...$connections.values()].some((connection) =>
    connection.status === 'connected' && connection.capabilities.includes('pane_size_opt_in_rows')));
  const degradedCount = $derived([...$connections.values()].filter(
    (connection) => connection.status === 'connected' && connection.inventory.state === 'error',
  ).length);
  const loading = $derived([...$connections.values()].some((connection) =>
    connection.status === 'connecting' || (connection.status === 'connected' && connection.inventory.state === 'starting')));
  const relaysWithoutVoice = $derived(relayRows
    .filter(({ connection }) => connection?.status === 'connected'
      && !connection.speechLanguages.includes($speechLanguage))
    .map(({ relay }) => relay.label || relay.id));
  const speechVoiceRelays = $derived(relayRows.filter(({ connection }) => connection?.status === 'connected'
    && connection.capabilities.includes('speech_voice_management')));
  const manualRow = $derived(relayRows.find(({ relay }) => relay.id === manualRelayId));
  const removalRow = $derived(relayRows.find(({ relay }) => relay.id === removalRelayId));
  const appDeploymentOwner = $derived(relayRows.find(({ relay, connection }) => (
    !isReadOnlyRelay(relay.id)
    && connection?.status === 'connected'
    && connection.capabilities.includes('app_deploy')
    && connection.appDeploy.configured
    && connection.appDeploy.origin === location.origin
  )));
  const ownerReady = $derived(ownerUpdateReady(appDeploymentOwner?.connection, $appUpdate.upstreamVersion));
  const safeUpdate = $derived(safeUpdateAction(
    $appUpdate,
    appUpdateChecking,
    appDeploymentOwner,
    relayRows,
    readOnlyRelayIds,
  ));
  const relayUpdateCount = $derived(relayRows.filter(
    ({ connection }) => connection?.update.state === 'available',
  ).length);
  const blockedRelayUpdateCount = $derived(relayRows.filter(
    ({ connection }) => connection?.update.state === 'blocked',
  ).length);
  const manualRelayUpdateCount = $derived(relayRows.filter(
    ({ connection }) => connection?.status === 'connected'
      && relayNeedsManualBootstrap(connection),
  ).length);
  const updatePending = $derived(
    $appUpdate.state === 'deployment-required'
      || $appUpdate.state === 'reload-ready'
      || relayRows.some(({ connection }) => connection?.update.state === 'available'),
  );
  const notificationScopes = $derived.by((): NotificationPolicyScope[] => relayRows.flatMap(({ relay }) => {
    const credential = relayStore.deviceCredential(relay.id);
    if (!credential) return [];
    const device = ($devices.get(relay.id) || []).find(candidate => candidate.deviceId === credential.deviceId);
    return [{
      relay_id: relay.id,
      relay_label: relay.label,
      device_id: credential.deviceId,
      device_label: device?.name || 'This device',
      current_device: true,
      policy: $pushPolicies.get(relay.id)
        || defaultDevicePushPolicy(credential.deviceId, document.documentElement.lang || 'en'),
    }];
  }));
  const notificationTestStates = $derived.by((): Record<string, PushTestState> => Object.fromEntries(
    [...$pushTests].map(([relayId, state]) => [relayId, state]),
  ));
  const notificationPlatform = $derived.by((): NotificationPlatformInfo => {
    void $pushPreferences;
    const userAgent = navigator.userAgent;
    const platform = /iPad|iPhone|iPod/i.test(userAgent)
      ? 'ios'
      : /Android/i.test(userAgent)
        ? 'android'
        : 'other';
    return {
      platform,
      installed: runningAsInstalledApp(),
      supports_push: pushSupported(),
      permission: notificationsSupported() ? Notification.permission : 'unavailable',
    };
  });

  function changeDefaultAgentView(value: AgentView): void {
    if (setDefaultAgentView(value) === 'unavailable') {
      relayStore.showToast($i18n('settings.default_view_save_failed'), true);
    }
  }

  function updateActionLabel(action: SafeUpdateAction | null): string {
    if (action?.kind === 'reload_app') return $i18n('settings.load_update');
    if (action?.kind === 'install_relay' && !action.appRelayId) return $i18n('settings.update_relays');
    if (!action && $appUpdate.state !== 'deployment-required') return $i18n('settings.update_relays');
    return $i18n('settings.update_herdr');
  }

  function addRelay(event: SubmitEvent) {
    event.preventDefault();
    relayStore.addRelay({ label: relayLabel, url: relayUrl, token: relayToken });
    relayLabel = '';
    relayUrl = '';
    relayToken = '';
  }

  function requestRelayRemoval(id: string) {
    removalRelayId = id;
    removalOpen = true;
  }

  async function confirmRelayRemoval() {
    if (!removalRelayId) return;
    const relayId = removalRelayId;
    removalOpen = false;
    await removeRelayPushSubscription(relayId);
    relayStore.removeRelay(relayId);
    removalRelayId = '';
  }


  async function changeDeviceLock(value: boolean) {
    const changed = await setDeviceVerificationRequired(value);
    deviceLock = value && changed;
  }

  async function checkRelayUpdate(relayId: string) {
    busyRelayId = relayId;
    try {
      await relayStore.checkRelayUpdate(relayId);
    } catch (error) {
      relayStore.showToast((error as Error).message, true);
    } finally {
      busyRelayId = '';
    }
  }

  async function checkAppAndRelays() {
    if (checkingUpdates) return;
    checkingUpdates = true;
    try {
      const checks: Promise<unknown>[] = [checkAppUpdate()];
      for (const { relay, connection } of relayRows) {
        if (connection?.status === 'connected' && connection.capabilities.includes('self_update')) {
          checks.push(relayStore.checkRelayUpdate(relay.id));
        }
      }
      const results = await Promise.allSettled(checks);
      const failure = results.find((result) => result.status === 'rejected');
      if (failure?.status === 'rejected') {
        relayStore.showToast((failure.reason as Error).message, true);
      }
    } finally {
      checkingUpdates = false;
    }
  }

  function requestSafeUpdate() {
    if (!safeUpdate) return;
    pendingUpdateAction = safeUpdate;
    pendingReloadRisk = safeUpdate.kind === 'reload_app' ? reloadRisk() : null;
    updateOpen = true;
  }

  function showManualUpdate(relayId: string) {
    manualRelayId = relayId;
    manualOpen = true;
  }

  async function copyUpdateCommand(command: string, installation: string) {
    if (!navigator.clipboard?.writeText) {
      relayStore.showToast($i18n('settings.clipboard_unavailable'), true);
      return;
    }
    if (await copyText(command)) {
      relayStore.showToast($i18n('settings.command_copied', { installation }));
    } else {
      relayStore.showToast($i18n('settings.copy_failed'), true);
    }
  }

  async function startSafeUpdate() {
    const action = pendingUpdateAction;
    pendingUpdateAction = null;
    updateOpen = false;
    if (!action || action.kind !== 'reload_app' && isReadOnlyRelay(action.relayId)) return;
    if (action.kind === 'reload_app') {
      const risk = reloadRisk();
      if (risk && risk !== pendingReloadRisk) {
        pendingUpdateAction = action;
        pendingReloadRisk = risk;
        updateOpen = true;
        return;
      }
      const relayIds = relayRows.filter(({ relay }) => !isReadOnlyRelay(relay.id)).map(({ relay }) => relay.id);
      queueUpdateProgressForReload(action.targetVersion, relayIds, action.phoneTarget);
      reloadApp(action.targetVersion, action.phoneTarget);
      return;
    }
    const relayIds = [
      action.relayId,
      ...relayRows
        .map(({ relay }) => relay.id)
        .filter((relayId) => relayId !== action.relayId && !isReadOnlyRelay(relayId)),
    ];
    beginUpdateProgress(action.targetVersion, relayIds, action.relayId, action.appRelayId, {
      phoneAppRequired: action.phoneAppRequired,
      phoneTarget: action.phoneTarget,
      phoneState: action.phoneAppRequired ? 'publishing' : 'loaded',
    });
    busyRelayId = action.relayId;
    try {
      if (action.kind === 'deploy_app') {
        await relayStore.deployAppUpdate(action.relayId, action.targetVersion);
        relayStore.showToast($i18n('settings.publishing_app_toast'));
      } else {
        await relayStore.installRelayUpdate(action.relayId);
        relayStore.showToast($i18n(action.appRelayId
          ? 'settings.publishing_before_relay_toast'
          : 'settings.update_scheduled_toast'));
      }
    } catch (error) {
      relayStore.showToast((error as Error).message, true);
      setUpdateProgressError(action.relayId, error);
    } finally {
      busyRelayId = '';
    }
  }

  function speechVoiceKey(relayId: string, language: string): string {
    return `${relayId}:${language}`;
  }

  function speechVoiceFor(connection: RelayConnectionView | undefined, language: string): RelaySpeechVoice | undefined {
    return connection?.speechVoices.find((voice) => voice.language === language);
  }

  /** A 63,206,179-byte voice reads as "63 MB": a phone row has no room for more. */
  function speechVoiceSize(bytes: number): string {
    return `${Math.max(1, Math.round(bytes / 1_000_000))} MB`;
  }

  function speechVoiceState(voice: RelaySpeechVoice | undefined): string {
    if (voice?.installed) return $i18n('settings.voice_cached', { size: speechVoiceSize(voice.bytes) });
    if (voice?.bytes) return $i18n('settings.voice_not_downloaded', { size: speechVoiceSize(voice.bytes) });
    return $i18n('settings.voice_none');
  }

  async function changeSpeechVoice(relayId: string, language: string, install: boolean) {
    const key = speechVoiceKey(relayId, language);
    if (isReadOnlyRelay(relayId) || speechVoiceBusy.includes(key)) return;
    speechVoiceBusy = [...speechVoiceBusy, key];
    try {
      if (install) await relayStore.installSpeechVoice(relayId, language);
      else await relayStore.removeSpeechVoice(relayId, language);
      relayStore.showToast($i18n(install ? 'settings.voice_downloaded_toast' : 'settings.voice_removed_toast', { language: speechLanguageLabel(language) }));
    } catch (error) {
      relayStore.showToast((error as Error).message, true);
    } finally {
      speechVoiceBusy = speechVoiceBusy.filter((entry) => entry !== key);
    }
  }

  // One list per connected relay: every later install or remove is broadcast
  // by the relay itself, and a relay that drops is asked again on reconnect.
  $effect(() => {
    for (const { relay, connection } of relayRows) {
      const capable = connection?.status === 'connected'
        && connection.capabilities.includes('speech_voice_management');
      if (!capable) {
        speechVoiceRequested.delete(relay.id);
        continue;
      }
      if (!$speechEnabled || speechVoiceRequested.has(relay.id)) continue;
      speechVoiceRequested.add(relay.id);
      void relayStore.listSpeechVoices(relay.id).catch((error: Error) => {
        relayStore.showToast(error.message, true);
      });
    }
  });

  function pushStatusLabel(connection?: RelayConnectionView): string {
    if (!connection) return $i18n('settings.push_not_connected');
    if (!pushSupported()) return $i18n('settings.push_unavailable');
    if (connection.pushStatus === 'subscribed') return $i18n('settings.push_synced');
    if (['syncing', 'sent'].includes(connection.pushStatus)) return $i18n('settings.push_syncing');
    if (connection.pushStatus === 'browser-subscribed') return $i18n('settings.push_browser_subscribed');
    if (connection.pushStatus === 'missing-config') return $i18n('settings.push_relay_unavailable');
    if (connection.pushStatus === 'key-mismatch') return $i18n('settings.push_key_changed');
    if (connection.pushStatus === 'failed') return $i18n('settings.push_sync_failed');
    if (connection.status === 'connecting') return $i18n('settings.push_waiting');
    if (connection.status === 'connected' && $pushPreferences.optedIn) return $i18n('settings.push_checking');
    return $i18n('settings.push_not_synced');
  }

  /** Host of a ws(s) origin, without the scheme the row does not need. */
  function originHost(url: string): string {
    return url.replace(/^\w+:\/\//, '').split('/')[0];
  }

  /**
   * Which physical path is carrying this relay right now. A configured gateway
   * list says what the phone may use; this says what it is using.
   */
  function relayPathLabel(connection: RelayConnectionView | undefined, relay: RelayConfig): string {
    if (!connection || connection.status !== 'connected') return '';
    if (connection.path === 'websocket') return $i18n('settings.path_websocket', { host: originHost(relay.url) });
    const gateway = originHost(connection.activeGatewayUrl || relay.gatewayUrl || '');
    return connection.path === 'webrtc'
      ? $i18n('settings.path_direct', { gateway })
      : $i18n('settings.path_gateway', { gateway });
  }
</script>

<main
  class="page settings-page"
  bind:this={searchRoot}
  aria-labelledby="settings-title"
  data-app-assets={APP_ASSET_VERSION}
  data-app-build={APP_BUILD_ID}
>
  <h2 id="settings-title">{$i18n('settings.title')}</h2>
  <SettingsSearch root={searchRoot} />

  <Card>
    <h3>{$i18n('settings.relays')}</h3>
    <ScanSetupCode />
    <form class="form-stack" onsubmit={addRelay}>
      <label for="relay-label">{$i18n('settings.relay_name')}</label>
      <input id="relay-label" bind:value={relayLabel} placeholder="Fedora" />
      <label for="relay-url">{$i18n('settings.relay_url')}</label>
      <input id="relay-url" bind:value={relayUrl} type="url" required placeholder="wss://relay-fedora.example.com" />
      <label for="relay-token">{$i18n('settings.relay_key')}</label>
      <input id="relay-token" bind:value={relayToken} type="password" placeholder="HERDR_RELAY_TOKEN" />
      <div class="form-actions">
        <Button type="submit">{$i18n('settings.add_relay')}</Button>
        <Button variant="secondary" onclick={() => relayStore.connectAll()}>{$i18n('settings.reconnect_all')}</Button>
      </div>
    </form>
    <div class="relay-list">
      {#if !$relays.length}<p class="hint">{$i18n('settings.no_relays')}</p>{/if}
      {#each relayRows as { relay, connection } (relay.id)}
        {@const connectionStatus = connection?.status || 'disconnected'}
        {@const inventoryPending = connectionStatus === 'connected' && connection?.inventory.state !== 'ready'}
        {@const mark = relayStatusMark(connection)}
        {@const version = relayVersionMeta(connection)}
        {@const update = relayUpdateMeta(connection)}
        {@const manualUpdate = Boolean(connection && relayNeedsManualBootstrap(connection))}
        {@const currentRelay = connection?.relay || relay}
        {@const gateways = currentRelay.gatewayUrls || []}
        {@const connectionPath = relayPathLabel(connection, currentRelay)}
        {@const herdr = connection?.herdrStatus}
        {@const herdrFeatureWarnings = herdrWarnings(herdr?.features)}
        <article class="relay-row">
          <StatusMark {...mark} label={inventoryPending ? undefined : `${relay.label} relay ${mark.label}`} />
          <div class="relay-info">
            <strong>{relay.label}</strong>
            {#if connectionPath}<small>{$i18n('settings.connection_label', { path: connectionPath })}</small>{/if}
            {#if gateways.length}
              <small>{$i18n('settings.gateway_line', { version: connection?.gatewayVersion || $i18n('settings.unknown'), latest: connection?.update.available_version || connection?.gatewayAvailableVersion || connection?.releaseVersion || $i18n('settings.unknown') })}</small>
              <ol aria-label={$i18n('settings.gateway_candidates', { label: relay.label })}>
                {#each gateways as gateway (gateway)}
                  <li>{gateway}</li>
                {/each}
              </ol>
            {:else}
              <span>{currentRelay.url}</span>
            {/if}
            <small>{$i18n('settings.push_label', { status: pushStatusLabel(connection) })}</small>
            {#if connection?.authRejected}
              <small class="error" role="alert">
                {$i18n('settings.relay_refused')}
              </small>
            {/if}
            {#if connection?.pairingRequired}
              <small class="error" role="alert">
                {$i18n('settings.relay_needs_pairing')}
              </small>
            {/if}
            {#if connection?.pairingDeferred}
              <small class="warning" role="status">
                {$i18n('settings.waiting_home_app')}
              </small>
              <PairDeferredRelay relayId={relay.id} onPair={(id) => relayStore.pairDeferredRelay(id)} />
            {/if}
            {#if inventoryPending}
              <small class="warning" role="status">
                {connection?.inventory.state === 'error'
                  ? connection.inventory.message || $i18n('settings.inventory_unavailable')
                  : $i18n('settings.inventory_loading')}
              </small>
            {/if}
            {#if version}<small class:warning={version.tone === 'warning'} title={version.title}>{version.label}</small>{/if}
            <small>
              <span>{$i18n('settings.herdr_client', { version: herdr?.installed_client_version || $i18n('settings.unknown') })}</span>
              <span>
                {$i18n('settings.herdr_server', { version: herdr?.server_version || $i18n('settings.unavailable_unknown') })}
                {#if herdr?.server_protocol_known}{$i18n('settings.protocol_suffix', { version: herdr.server_protocol })}{/if}
                {#if herdr?.endpoint_protocol_generation}{$i18n('settings.endpoint_generation_suffix', { generation: herdr.endpoint_protocol_generation })}{/if}
              </span>
            </small>
            <small>{$i18n('settings.herdr_recommended')}</small>
            {#if herdrFeatureWarnings}
              <small class="warning herdr-feature-warning" role="status">{herdrFeatureWarnings}</small>
            {/if}
            <small class:warning={update.warning} role="status">{update.label}</small>
            {#if update.detail}<small class:warning={update.warning} title={update.detail}>{update.detail}</small>{/if}
          </div>
          <div class="relay-actions">
            {#if connectionStatus === 'connected' && manualUpdate}
              <Button
                variant="secondary"
                size="sm"
                aria-label={$i18n('settings.how_to_update', { label: relay.label })}
                onclick={() => showManualUpdate(relay.id)}
              >{$i18n('settings.update_help')}</Button>
            {:else if connection?.capabilities.includes('self_update')}
              <Button
                variant="secondary"
                size="sm"
                disabled={connectionStatus !== 'connected' || busyRelayId === relay.id || relayUpdateRunning(connection.update.state)}
                aria-label={$i18n('settings.check_relay_updates', { label: relay.label })}
                onclick={() => checkRelayUpdate(relay.id)}
              >{$i18n('common.check')}</Button>
            {/if}
            <Button variant="danger" size="sm" aria-label={`${$i18n('common.remove')} ${relay.label}`} onclick={() => requestRelayRemoval(relay.id)}>{$i18n('common.remove')}</Button>
          </div>
        </article>
      {/each}
    </div>
    <p class="hint">{$i18n('settings.relay_urls_hint')}</p>
  </Card>
  {#each relayRows as { relay, connection } (relay.id)}
    {#if connection?.capabilities.includes('pi_integration')}
      <PiIntegration relayId={relay.id} label={relay.label} {connection}
        readOnly={isReadOnlyRelay(relay.id) || relayStore.deviceCredential(relay.id)?.role !== 'controller'} />
    {/if}
    {@const credential = relayStore.deviceCredential(relay.id)}
    {#if credential}
      <DeviceSettings
        relayId={relay.id}
        relayLabel={relay.label}
        devices={$devices.get(relay.id) || []}
        currentDeviceId={credential.deviceId}
        connected={connection?.status === 'connected'}
        canAdminister={credential.role === 'controller'}
        canInvite={canInviteFrom(relay)}
        onRename={(intent) => relayStore.renameDevice(intent)}
        onInvite={(intent) => relayStore.createDeviceInvitation(intent)}
        onRevoke={(intent) => relayStore.revokeDevice(intent)}
        onReset={(intent) => relayStore.resetDevices(intent)}
        onForgetCurrent={() => relayStore.forgetCurrentDevice(relay.id)}
        onQrCode={connection?.capabilities.includes('invitation_qr')
          ? ((text) => relayStore.qrCode(relay.id, text))
          : undefined}
      />
    {/if}
  {/each}


  <Card>
    <h3>{$i18n('settings.agents')}</h3>
    <fieldset class="choice-grid compact-grid">
      <legend>{$i18n('settings.default_view')}</legend>
      {#each AGENT_VIEWS as item (item)}
        <button
          class:active={$defaultAgentView === item}
          type="button"
          aria-pressed={$defaultAgentView === item}
          onclick={() => changeDefaultAgentView(item)}
        >{$i18n(item === 'terminal' ? 'common.terminal' : 'common.conversation')}</button>
      {/each}
    </fieldset>
    <p class="hint">{$i18n('settings.default_view_hint')}</p>
  </Card>

  <Card>
    <h3>{$i18n('settings.appearance')}</h3>
    <fieldset class="choice-grid">
      <legend>{$i18n('settings.theme')}</legend>
      {#each THEMES as item (item)}
        <button class:active={$theme === item} type="button" aria-pressed={$theme === item} onclick={() => setTheme(item as Theme)}>{$i18n(`settings.theme_${item}`)}</button>
      {/each}
    </fieldset>
    <fieldset class="choice-grid compact-grid">
      <legend>{$i18n('settings.interface_size')}</legend>
      {#each INTERFACE_SIZES as item (item)}
        <button class:active={$interfaceSize === item} type="button" aria-pressed={$interfaceSize === item} onclick={() => setInterfaceSize(item as InterfaceSize)}>{$i18n(`settings.interface_${item}`)}</button>
      {/each}
    </fieldset>
    <fieldset class="choice-grid compact-grid">
      <legend>{$i18n('settings.home_workspaces')}</legend>
      {#each HOME_LAYOUTS as item (item)}
        <button
          class:active={$homeLayout === item}
          type="button"
          aria-pressed={$homeLayout === item}
          onclick={() => setHomeLayout(item as HomeLayout)}
        >{$i18n(item === 'state' ? 'settings.layout_state' : 'settings.layout_mixed')}</button>
      {/each}
    </fieldset>
    <p class="hint">{$i18n('settings.home_layout_hint')}</p>
    <fieldset class="choice-grid history-grid">
      <legend>{$i18n('settings.terminal_history')}</legend>
      {#each TERMINAL_HISTORY_OPTIONS as item (item)}
        <button
          class:active={$terminalHistoryLines === item}
          type="button"
          aria-pressed={$terminalHistoryLines === item}
          onclick={() => setTerminalHistoryLines(item as TerminalHistoryLines)}
        >{item}</button>
      {/each}
    </fieldset>
    <p class="hint">{$i18n('settings.terminal_history_hint')}</p>
    <fieldset class="choice-grid history-grid refresh-grid">
      <legend>{$i18n('settings.terminal_refresh')}</legend>
      {#each TERMINAL_REFRESH_OPTIONS as item (item)}
        <button
          class:active={$terminalRefreshInterval === item}
          type="button"
          aria-pressed={$terminalRefreshInterval === item}
          onclick={() => setTerminalRefreshInterval(item as TerminalRefreshInterval)}
        >{TERMINAL_REFRESH_LABELS[item]}</button>
      {/each}
    </fieldset>
    <p class="hint">{$i18n('settings.terminal_refresh_hint')}</p>
    <AppSwitch
      checked={$terminalResizeSession}
      label={$i18n('settings.resize_session')}
      descriptionId="resize-session-hint"
      onchange={(value) => {
        if (setTerminalResizeSession(value) === 'unavailable') relayStore.showToast($i18n('settings.resize_save_failed'));
      }}
    />
    <p class="hint" id="resize-session-hint">{$i18n('settings.resize_session_hint')}</p>
    <AppSwitch
      checked={$terminalHeightLease}
      disabled={!$terminalResizeSession || !heightLeaseSupported}
      label={$i18n('settings.lease_terminal_height')}
      descriptionId="height-lease-hint"
      onchange={(value) => setTerminalHeightLease(value)}
    />
    <p class="hint" id="height-lease-hint">{$i18n('settings.height_lease_hint')}</p>
    <AppSwitch
      checked={$terminalWakeLock}
      label={$i18n('settings.keep_screen_awake')}
      descriptionId="wake-lock-hint"
      onchange={(value) => setTerminalWakeLock(value)}
    />
    <p class="hint" id="wake-lock-hint">{$i18n('settings.wakelock_hint', { status: wakeLockStatus })}</p>
    <AppSwitch
      checked={$speechEnabled}
      label={$i18n('settings.read_responses_aloud')}
      descriptionId="speech-hint"
      onchange={(value) => setSpeechEnabled(value)}
    />
    <p class="hint" id="speech-hint">{$i18n('settings.speech_hint')}</p>
    <label class="field-label settings-field" for="speech-language">{$i18n('settings.language')}</label>
    <select
      id="speech-language"
      disabled={!$speechEnabled}
      value={$speechLanguage}
      onchange={(event) => setSpeechLanguage(event.currentTarget.value)}
    >
      {#each SPEECH_LANGUAGES as language (language.code)}
        <option value={language.code}>{speechLanguageLabel(language.code)}</option>
      {/each}
    </select>
    {#if $speechState === 'error'}
      <p class="hint error" role="alert">{$i18n('settings.speech_failed')}</p>
    {/if}
    {#if $speechEnabled && relaysWithoutVoice.length}
      <p class="hint" role="status">{$i18n('settings.no_voice_on', { language: speechLanguageLabel($speechLanguage), relays: relaysWithoutVoice.join(', ') })}</p>
    {/if}
    {#if $speechState === 'speaking'}
      <Button variant="secondary" size="sm" onclick={stopSpeech}>{$i18n('settings.stop_reading')}</Button>
    {/if}
    {#if $speechEnabled}
      {#each speechVoiceRelays as { relay, connection } (relay.id)}
        <div class="relay-list">
          <p class="hint">{$i18n('settings.voices_on', { label: relay.label })}{connection?.speechCacheDir ? $i18n('settings.cached_in', { dir: connection.speechCacheDir }) : ''}</p>
          {#if connection && !connection.speechEngineInstalled}
            <p class="hint" role="status">{$i18n('settings.speech_engine_missing', { label: relay.label })}</p>
          {/if}
          {#each SPEECH_LANGUAGES as language (language.code)}
            {@const voice = speechVoiceFor(connection, language.code)}
            {@const busy = speechVoiceBusy.includes(speechVoiceKey(relay.id, language.code))}
            <article class="relay-row" aria-label={$i18n('settings.voice_on_aria', { language: language.label, label: relay.label })}>
              <div class="relay-info">
                <strong>{language.label}</strong>
                <small>{speechVoiceState(voice)}</small>
              </div>
              <div class="relay-actions">
                {#if voice?.installed}
                  <Button
                    variant="danger"
                    size="sm"
                    aria-busy={busy}
                    disabled={busy || isReadOnlyRelay(relay.id)}
                    aria-label={$i18n('settings.remove_voice_aria', { language: language.label, label: relay.label })}
                    onclick={() => changeSpeechVoice(relay.id, language.code, false)}
                  >{busy ? $i18n('common.removing') : $i18n('common.remove')}</Button>
                {:else}
                  <Button
                    variant="secondary"
                    size="sm"
                    aria-busy={busy}
                    disabled={busy || isReadOnlyRelay(relay.id)}
                    aria-label={$i18n('settings.download_voice_aria', { language: language.label, label: relay.label })}
                    onclick={() => changeSpeechVoice(relay.id, language.code, true)}
                  >{busy ? $i18n('common.downloading') : $i18n('common.download')}</Button>
                {/if}
              </div>
            </article>
          {/each}
        </div>
      {/each}
    {/if}
  </Card>

  <NotificationSettings
    scopes={notificationScopes}
    platform={notificationPlatform}
    testStates={notificationTestStates}
    busy={$notificationBusy}
    deliveryEnabled={$pushPreferences.optedIn}
    onpolicychange={({ relay_id, policy }) => sendPushPolicy(relay_id, policy)}
    ontoggle={() => toggleNotifications()}
    ontest={(request) => { sendTargetedPushTest(request); }}
  />

  <Card>
    <h3>{$i18n('settings.security')}</h3>
    <AppSwitch checked={deviceLock} disabled={$securityState.busy} label={$i18n('settings.require_device_unlock')} onchange={changeDeviceLock} />
    <p class="hint">{deviceVerificationSupported() ? $securityState.hint || $i18n('security.hint_default') : $i18n('settings.webauthn_unsupported')}</p>
  </Card>

  <Card>
    <h3>{$i18n('settings.status')}</h3>
    <p>
      <StatusMark {...connectionMarks[degradedCount ? 'degraded' : loading ? 'loading' : connectedCount ? 'connected' : 'disconnected']} />
      {$i18n('settings.status_line', { connected: connectedCount, total: $relays.length, agents: $agents.length })}{#if loading}{$i18n('settings.status_loading_suffix')}{/if}
    </p>
    {#if degradedCount}<p class="warning" role="status">{$i18n(degradedCount === 1 ? 'settings.degraded_one' : 'settings.degraded_many', { count: degradedCount })}</p>{/if}
  </Card>

  <Card>
    <h3>{$i18n('settings.updates')}{#if settingsUpdateLabel($connections, $appUpdateStatus.state) !== $i18n('settings.title')} · {$i18n('settings.update_notice')}{/if}</h3>
    <p>{$i18n('settings.phone_app_version', { version: APP_VERSION })}</p>
    <div class="app-update-status" aria-busy={appUpdateChecking}>
      <div class:app-update-status-hidden={appUpdateChecking} aria-hidden={appUpdateChecking}>
        {#if appUpdateForLayout.state === 'reload-ready'}
          <p class="warning" role="status">{$i18n('settings.reload_ready', { version: appUpdateForLayout.deployedVersion })}</p>
        {:else if appUpdateForLayout.state === 'deployment-required'}
          <p class="warning" role="status">
            {$i18n('settings.deployment_required', { version: appUpdateForLayout.upstreamVersion, deployed: appUpdateForLayout.deployedVersion })}
          </p>
          {#if appDeploymentOwner}
            {#if appDeploymentOwner.connection && relayUpdateRunning(appDeploymentOwner.connection.update.state)}
              <p class="hint" role="status">{$i18n('settings.publishing_wait', { version: appUpdateForLayout.upstreamVersion })}</p>
            {:else if ['scheduled', 'deploying'].includes(appDeploymentOwner.connection?.appDeploy.state || '')}
              <p class="hint" role="status">{$i18n('settings.publishing_from_wait', { version: appUpdateForLayout.upstreamVersion, relay: appDeploymentOwner.relay.label })}</p>
            {:else if appDeploymentOwner.connection?.appDeploy.state === 'failed'}
              <p class="warning" role="status">{$i18n('settings.deployment_failed', { error: appDeploymentOwner.connection.appDeploy.error })}</p>
            {:else if appDeploymentOwner.connection?.releaseVersion !== appUpdateForLayout.upstreamVersion}
              {#if appDeploymentOwner.connection && relayNeedsManualBootstrap(appDeploymentOwner.connection)}
                <p class="warning" role="status">{$i18n('settings.needs_bootstrap', { relay: appDeploymentOwner.relay.label })}</p>
              {:else if ownerReady}
                <p class="hint">{$i18n('settings.owner_can_deploy', { relay: appDeploymentOwner.relay.label, version: appUpdateForLayout.upstreamVersion })}</p>
              {:else}
                <p class="hint">{$i18n('settings.no_installable', { version: appUpdateForLayout.upstreamVersion, relay: appDeploymentOwner.relay.label })}</p>
              {/if}
            {:else}
              <p class="hint">{$i18n('settings.owner_authorized', { relay: appDeploymentOwner.relay.label })}</p>
            {/if}
          {:else}
            <p class="hint">{$i18n('settings.separate_app_owner')}</p>
            <pre class="update-command"><code>{APP_DEPLOY_SETUP_COMMAND}</code></pre>
          {/if}
        {:else if appUpdateForLayout.state === 'checking'}
          <p class="hint" role="status">{$i18n('settings.checking_app_updates')}</p>
        {:else if appUpdateForLayout.state === 'failed'}
          <p class="hint" role="status">{$i18n('settings.verify_failed', { error: appUpdateForLayout.error })}</p>
        {:else}
          <p class="hint" role="status">{$i18n('settings.app_current', { version: appUpdateForLayout.upstreamVersion || APP_VERSION })}</p>
          {#if relayUpdateCount}
            <p class="warning" role="status">{$i18n(relayUpdateCount === 1 ? 'settings.relay_update_available_one' : 'settings.relay_update_available_many', { count: relayUpdateCount })}</p>
          {/if}
          {#if blockedRelayUpdateCount}
            <p class="warning" role="status">{$i18n(blockedRelayUpdateCount === 1 ? 'settings.relay_update_blocked_one' : 'settings.relay_update_blocked_many', { count: blockedRelayUpdateCount })}</p>
          {/if}
          {#if manualRelayUpdateCount}
            <p class="warning" role="status">{$i18n(manualRelayUpdateCount === 1 ? 'settings.relay_update_manual_one' : 'settings.relay_update_manual_many', { count: manualRelayUpdateCount })}</p>
          {/if}
        {/if}
      </div>
      {#if appUpdateChecking}
        <p class="hint app-update-status-checking" role="status">{$i18n('settings.checking_app_updates')}</p>
      {/if}
    </div>
    <div class="form-actions">
      <Button
        class="update-check-button"
        variant="secondary"
        aria-busy={appUpdateChecking}
        disabled={appUpdateChecking}
        onclick={checkAppAndRelays}
      >{$i18n('settings.check_updates')}</Button>
      {#if updatePending}
        <Button disabled={!safeUpdate || Boolean(busyRelayId)} onclick={requestSafeUpdate}>
          {updateActionLabel(safeUpdate)}
        </Button>
      {/if}
    </div>
    <p class="hint">{$i18n('settings.update_deployment_hint')}</p>
  </Card>
</main>

<AppDialog
  id="update-herdr-dialog"
  bind:open={updateOpen}
  title={updateActionLabel(pendingUpdateAction)}
  description={pendingUpdateAction?.description || $i18n('settings.no_safe_path')}
>
  <p class="hint">{$i18n('settings.safe_update_hint')}</p>
  {#if pendingReloadRisk}<p class="warning" role="alert">{reloadRiskMessage(pendingReloadRisk)}</p>{/if}
  <div class="dialog-actions">
    <Button disabled={!pendingUpdateAction || Boolean(busyRelayId)} onclick={startSafeUpdate}>
      {pendingUpdateAction?.kind !== 'reload_app' ? $i18n('settings.start_update') : pendingReloadRisk ? $i18n('settings.load_update_anyway') : $i18n('settings.load_update')}
    </Button>
    <Button variant="ghost" onclick={() => { updateOpen = false; pendingUpdateAction = null; }}>{$i18n('common.cancel')}</Button>
  </div>
</AppDialog>

<AppDialog
  id="manual-relay-update-dialog"
  bind:open={manualOpen}
  title={manualRow ? $i18n('settings.update_relay_title', { label: manualRow.relay.label }) : $i18n('settings.update_relay_fallback')}
  description={$i18n('settings.manual_update_desc')}
>
  <p>{$i18n('settings.manual_update_intro')}</p>
  <pre class="update-command"><code>{MANAGED_UPDATE_COMMAND}</code></pre>
  <p class="hint">{$i18n('settings.manual_update_effect')}</p>
  <div class="dialog-actions">
    <Button onclick={() => copyUpdateCommand(MANAGED_UPDATE_COMMAND, $i18n('settings.installation_marketplace'))}>{$i18n('settings.copy_command')}</Button>
    <Button variant="ghost" onclick={() => { manualOpen = false; }}>{$i18n('common.close')}</Button>
  </div>
  <details class="checkout-update">
    <summary>{$i18n('settings.prefer_checkout')}</summary>
    <p class="hint">{$i18n('settings.checkout_intro')}</p>
    <pre class="update-command"><code>{CHECKOUT_UPDATE_COMMAND}</code></pre>
    <Button variant="secondary" size="sm" onclick={() => copyUpdateCommand(CHECKOUT_UPDATE_COMMAND, $i18n('settings.installation_checkout'))}>{$i18n('settings.copy_checkout_command')}</Button>
  </details>
</AppDialog>

<AppDialog
  id="remove-relay-dialog"
  bind:open={removalOpen}
  title={removalRow ? $i18n('settings.remove_relay_title', { label: removalRow.relay.label }) : $i18n('settings.remove_relay_fallback')}
  description={$i18n('settings.remove_relay_desc')}
>
  {#if removalRow}
    <p class="hint">{removalRow.relay.url}</p>
  {/if}
  <p>{$i18n('settings.remove_relay_effect')}</p>
  <div class="dialog-actions">
    <Button variant="danger" disabled={!removalRow} onclick={confirmRelayRemoval}>{$i18n('settings.remove_relay')}</Button>
    <Button variant="ghost" onclick={() => { removalOpen = false; }}>{$i18n('common.cancel')}</Button>
  </div>
</AppDialog>
