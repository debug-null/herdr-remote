<script lang="ts">
  import { i18n } from '$lib/i18n';
  import AppSwitch from '$components/ui/AppSwitch.svelte';
  import Button from '$components/ui/Button.svelte';
  import Card from '$components/ui/Card.svelte';
  import {
    clearSnooze,
    pushPolicyScopeKey,
    withGlobalSnooze,
    withTimedSnooze,
    type DevicePushPolicy,
    type NotificationPlatformInfo,
    type NotificationPolicyScope,
    type PushCategory,
    type PushPolicyChange,
    type PushTestRequest,
    type PushTestState,
  } from '$lib/push-policy';

  type ConfigurableCategory = Exclude<PushCategory, 'brief' | 'update'>;
  const CATEGORY_LABELS: Record<ConfigurableCategory, { label: string; detail: string }> = {
    attention: { label: $i18n('notifications.cat_attention'), detail: $i18n('notifications.cat_attention_detail') },
    question: { label: $i18n('notifications.cat_question'), detail: $i18n('notifications.cat_question_detail') },
    finished: { label: $i18n('notifications.cat_finished'), detail: $i18n('notifications.cat_finished_detail') },
    test: { label: $i18n('notifications.cat_test'), detail: $i18n('notifications.cat_test_detail') },
  };
  const CONFIGURABLE_CATEGORIES: ConfigurableCategory[] = ['attention', 'question', 'finished', 'test'];

  let {
    scopes = [],
    platform,
    testStates = {},
    busy = false,
    deliveryEnabled = false,
    onpolicychange,
    ontoggle,
    ontest,
  }: {
    scopes?: NotificationPolicyScope[];
    platform: NotificationPlatformInfo;
    testStates?: Record<string, PushTestState>;
    busy?: boolean;
    // Categories, delays, and tests only mean something once this browser
    // subscribes, so they stay hidden until push delivery is on.
    deliveryEnabled?: boolean;
    onpolicychange?: (change: PushPolicyChange) => void | Promise<void>;
    ontoggle?: () => void | Promise<void>;
    ontest?: (request: PushTestRequest) => void | Promise<void>;
  } = $props();

  let selectedKey = $state('');
  let localPolicies = $state<Record<string, DevicePushPolicy>>({});
  let saving = $state(false);
  let policyError = $state('');

  const selectedScope = $derived.by(() => {
    const exact = scopes.find(scope => pushPolicyScopeKey(scope.relay_id, scope.device_id) === selectedKey);
    return exact || scopes[0] || null;
  });
  const effectiveSelectedKey = $derived(selectedScope
    ? pushPolicyScopeKey(selectedScope.relay_id, selectedScope.device_id)
    : '');
  const selectedPolicy = $derived(selectedScope
    ? localPolicies[effectiveSelectedKey] || selectedScope.policy
    : null);
  const selectedTestState = $derived<PushTestState>((selectedScope
    ? testStates[selectedScope.relay_id]
    : undefined) || { status: 'idle' });
  const blocked = $derived(!platform.supports_push || platform.permission === 'denied');
  const deliveryHint = $derived.by(() => {
    if (!platform.supports_push) return $i18n('notifications.hint_unsupported');
    if (platform.permission === 'denied') return $i18n('notifications.hint_denied');
    if (deliveryEnabled) return $i18n('notifications.hint_enabled');
    return $i18n('notifications.hint_disabled');
  });

  function chooseScope(event: Event): void {
    selectedKey = (event.currentTarget as HTMLSelectElement).value;
  }

  async function applyPolicy(policy: DevicePushPolicy): Promise<void> {
    if (!selectedScope || !selectedPolicy || saving) return;
    const key = effectiveSelectedKey;
    const previous = selectedPolicy;
    localPolicies = { ...localPolicies, [key]: policy };
    policyError = '';
    saving = true;
    try {
      await onpolicychange?.({
        relay_id: selectedScope.relay_id,
        device_id: selectedScope.device_id,
        policy,
      });
    } catch {
      localPolicies = { ...localPolicies, [key]: previous };
      policyError = $i18n('notifications.save_failed');
    } finally {
      saving = false;
    }
  }

  function changeCategory(category: PushCategory, checked: boolean): void {
    if (!selectedPolicy) return;
    applyPolicy({
      ...selectedPolicy,
      categories: { ...selectedPolicy.categories, [category]: checked },
    });
  }

  function changeMilliseconds(field: 'settle_ms' | 'cooldown_ms', event: Event): void {
    if (!selectedPolicy) return;
    const value = Number((event.currentTarget as HTMLSelectElement).value);
    applyPolicy({ ...selectedPolicy, [field]: value });
  }

  function changeSnooze(event: Event): void {
    if (!selectedPolicy) return;
    const duration = (event.currentTarget as HTMLSelectElement).value;
    if (duration === 'global') applyPolicy(withGlobalSnooze(selectedPolicy));
    else if (duration === 'off') applyPolicy(clearSnooze(selectedPolicy));
    else applyPolicy(withTimedSnooze(selectedPolicy, Number(duration)));
  }

  function snoozeSelection(policy: DevicePushPolicy): string {
    if (!policy.snoozed) return 'off';
    return policy.snooze_until ? 'timed' : 'global';
  }

  function sendTest(): void {
    if (!selectedScope?.current_device) return;
    void ontest?.({ relay_id: selectedScope.relay_id });
  }

  const testMessage = $derived.by(() => {
    if (selectedTestState.status === 'sending') return $i18n('notifications.test_sending');
    if (selectedTestState.status === 'accepted') {
      return $i18n(selectedTestState.result === 'queued' ? 'notifications.test_queued' : 'notifications.test_accepted');
    }
    if (selectedTestState.status === 'rejected') return $i18n('notifications.test_rejected', { code: selectedTestState.code });
    return $i18n('notifications.test_hint');
  });
</script>

<Card aria-labelledby="notification-settings-title">
  <h3 id="notification-settings-title">{$i18n('notifications.title')}</h3>
  <Button
    disabled={busy || !platform.supports_push}
    onclick={() => void ontoggle?.()}
  >{deliveryEnabled ? $i18n('notifications.stop') : $i18n('notifications.enable')}</Button>
  <p class="hint" role="status">{deliveryHint}</p>

  {#if deliveryEnabled}
    {#if scopes.length > 0 && selectedScope && selectedPolicy}
      <label class="field-label scope-label" for="notification-scope" data-settings-context>{$i18n('notifications.relay_device')}</label>
      <select id="notification-scope" value={effectiveSelectedKey} onchange={chooseScope} disabled={busy || saving}>
        {#each scopes as scope (pushPolicyScopeKey(scope.relay_id, scope.device_id))}
          <option value={pushPolicyScopeKey(scope.relay_id, scope.device_id)}>
            {scope.relay_label} — {scope.device_label}{scope.current_device ? ' (this device)' : ''}
          </option>
        {/each}
      </select>

      <fieldset aria-label={$i18n('notifications.categories')} disabled={busy || saving}>
        {#each CONFIGURABLE_CATEGORIES as category (category)}
          <div class="setting-row">
            <AppSwitch
              checked={selectedPolicy.categories[category]}
              label={CATEGORY_LABELS[category].label}
              descriptionId={`push-category-${category}`}
              onchange={checked => changeCategory(category, checked)}
            />
            <p id={`push-category-${category}`} class="hint">{CATEGORY_LABELS[category].detail}</p>
          </div>
        {/each}
      </fieldset>

      <div class="grid">
        <label>
          {$i18n('notifications.settle_delay')}
          <select value={String(selectedPolicy.settle_ms)} onchange={event => changeMilliseconds('settle_ms', event)} disabled={busy || saving}>
            <option value="0">{$i18n('notifications.immediately')}</option>
            <option value="2000">{$i18n('notifications.2_seconds')}</option>
            <option value="5000">{$i18n('notifications.5_seconds')}</option>
            <option value="15000">{$i18n('notifications.15_seconds')}</option>
          </select>
        </label>
        <label>
          {$i18n('notifications.cooldown')}
          <select value={String(selectedPolicy.cooldown_ms)} onchange={event => changeMilliseconds('cooldown_ms', event)} disabled={busy || saving}>
            <option value="0">{$i18n('notifications.none')}</option>
            <option value="30000">{$i18n('notifications.30_seconds')}</option>
            <option value="60000">{$i18n('notifications.1_minute')}</option>
            <option value="300000">{$i18n('notifications.5_minutes')}</option>
          </select>
        </label>
        <label>
          {$i18n('notifications.snooze')}
          <select value={snoozeSelection(selectedPolicy)} onchange={changeSnooze} disabled={busy || saving}>
            <option value="off">{$i18n('notifications.not_snoozed')}</option>
            {#if selectedPolicy.snoozed && selectedPolicy.snooze_until}<option value="timed">Until {new Date(selectedPolicy.snooze_until).toLocaleString()}</option>{/if}
            <option value="3600000">{$i18n('notifications.for_1_hour')}</option>
            <option value="28800000">{$i18n('notifications.for_8_hours')}</option>
            <option value="86400000">{$i18n('notifications.for_24_hours')}</option>
            <option value="global">{$i18n('notifications.until_enabled')}</option>
          </select>
        </label>
      </div>

      {#if policyError}<p class="hint error" role="alert">{policyError}</p>{/if}

      <div class="test-row">
        <Button
          variant="secondary"
          size="sm"
          disabled={busy || saving || selectedTestState.status === 'sending' || !selectedScope.current_device}
          onclick={sendTest}
        >{$i18n('notifications.send_neutral_test')}</Button>
        {#if !selectedScope.current_device}
          <p class="hint">{$i18n('notifications.test_hint')}</p>
        {/if}
      </div>
      <p class="hint" aria-live="polite">{testMessage}</p>
    {:else}
      <p class="hint">{$i18n('notifications.no_device')}</p>
    {/if}
  {/if}

  {#if platform.platform === 'ios' && !platform.installed}
    <section class="guidance" aria-labelledby="ios-install-title">
      <h4 id="ios-install-title">{$i18n('notifications.install_first')}</h4>
      <ol>
        <li>{$i18n('notifications.ios_step1')}</li>
        <li>{$i18n('notifications.ios_step2')}</li>
        <li>{$i18n('notifications.ios_step3')}</li>
      </ol>
      <p class="hint">{$i18n('notifications.ios_push_hint')}</p>
    </section>
  {/if}

  {#if blocked}
    <section class="guidance" aria-labelledby="manual-settings-title">
      <h4 id="manual-settings-title">{$i18n('notifications.allow')}</h4>
      {#if platform.platform === 'ios'}
        <p class="hint"><strong>{$i18n('notifications.iphone_ipad')}</strong> {$i18n('notifications.ios_settings_hint')}</p>
      {:else if platform.platform === 'android'}
        <p class="hint"><strong>{$i18n('notifications.android')}</strong> {$i18n('notifications.android_hint')}</p>
      {:else}
        <p class="hint">{$i18n('notifications.browser_hint')}</p>
      {/if}
    </section>
  {/if}
</Card>

<style>
  h4 { font-size: .82rem; margin: 0 0 .35rem; }
  .scope-label { display: block; margin: .9rem 0 .3rem; }
  fieldset { border: 0; margin: 1rem 0 0; padding: 0; }
  .setting-row { border-top: 1px solid var(--border); padding: .7rem 0 .45rem; }
  .setting-row .hint { margin: .25rem 0 0; }
  .grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(9rem, 1fr)); gap: .7rem; margin-top: 1rem; }
  .grid label { display: block; font-size: .78rem; font-weight: 650; }
  .grid select { margin-top: .3rem; }
  .test-row { display: flex; align-items: center; gap: .7rem; margin-top: .9rem; }
  .test-row .hint { margin: 0; }
  .guidance { border-top: 1px solid var(--border); margin-top: .9rem; padding-top: .9rem; }
  .guidance ol { font-size: .8rem; line-height: 1.5; margin: .35rem 0 .5rem; padding-left: 1.35rem; }
</style>
