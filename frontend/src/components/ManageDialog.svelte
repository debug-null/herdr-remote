<script lang="ts">
  import { i18n } from '$lib/i18n';
  import { tick } from 'svelte';
  import AppDialog from '$components/ui/AppDialog.svelte';
  import Button from '$components/ui/Button.svelte';
  import ManageKeyRow from '$components/ManageKeyRow.svelte';
  import { agentOpeningRoute } from '$lib/agent-navigation';
  import { isAgentView, paneViewPreferenceKey } from '$lib/agent-view';
  import { agentKind, displayName, hostLabel, sessionName, tabName } from '$lib/agents';
  import { defaultAgentView, paneAgentViewOverrides, setPaneAgentView } from '$lib/preferences';
  import { replaceView } from '$lib/router';
  import { relayStore } from '$lib/store';
  import type { Agent } from '$lib/types';

  let { open = $bindable(false), agent, readOnly = false }: { open?: boolean; agent: Agent | null; readOnly?: boolean } = $props();
  let name = $state('');
  let renameMode = $state<'tab' | 'session' | ''>('');
  let confirming = $state<'clear' | 'stop' | ''>('');
  let busy = $state(false);
  let initializedPaneId = '';
  let nameInput = $state<HTMLInputElement | null>(null);
  let actionMenu = $state<HTMLDivElement | null>(null);
  let confirmPanel = $state<HTMLDivElement | null>(null);

  const connections = relayStore.connections;
  const capabilities = $derived(agent ? $connections.get(agent.relay_id)?.capabilities || [] : []);
  const panePreferenceKey = $derived(agent ? paneViewPreferenceKey(agent) : null);
  const paneViewSelection = $derived.by(() => {
    const override = panePreferenceKey ? $paneAgentViewOverrides[panePreferenceKey] : undefined;
    return isAgentView(override) ? override : 'default';
  });
  const inheritedPaneViewLabel = $derived(`Use default (${$defaultAgentView === 'conversation' ? 'Conversation' : 'Terminal'})`);

  const sessionRenameAvailable = $derived(Boolean(
    agent && agentKind(agent.agent) !== 'opencode',
  ));

  $effect(() => {
    if (!open) {
      initializedPaneId = '';
      renameMode = '';
      confirming = '';
      return;
    }
    if (!agent || initializedPaneId === agent.pane_id) return;
    initializedPaneId = agent.pane_id;
    name = '';
    renameMode = '';
    confirming = '';
  });

  $effect(() => {
    if (renameMode === 'session' && !sessionRenameAvailable) renameMode = '';
  });

  async function beginRename(mode: 'tab' | 'session') {
    if (!agent || readOnly || (mode === 'session' && !sessionRenameAvailable)) return;
    confirming = '';
    renameMode = mode;
    name = mode === 'tab'
      ? tabName(agent) || String(agent.project || '')
      : sessionName(agent);
    await tick();
    nameInput?.focus();
    nameInput?.select();
  }

  async function cancelRename() {
    const mode = renameMode;
    renameMode = '';
    name = '';
    await tick();
    actionMenu?.querySelector<HTMLButtonElement>(`[data-rename-action="${mode}"]`)?.focus();
  }

  // The confirmation replaces the menu, so the destructive button cannot be hit
  // by muscle memory. Focus lands on Cancel: it is the safe answer, and Enter
  // must never be what clears or stops an agent.
  async function beginConfirm(mode: 'clear' | 'stop') {
    if (readOnly) return;
    confirming = mode;
    await tick();
    confirmPanel?.querySelector<HTMLButtonElement>('[data-confirm-cancel]')?.focus();
  }

  async function cancelConfirm() {
    const mode = confirming;
    confirming = '';
    await tick();
    actionMenu?.querySelector<HTMLButtonElement>(`[data-confirm-action="${mode}"]`)?.focus();
  }

  function changePaneView(event: Event): void {
    const select = event.currentTarget as HTMLSelectElement;
    const previous = paneViewSelection;
    const selected = select.value;
    if (!agent || (selected !== 'default' && !isAgentView(selected))) {
      select.value = previous;
      return;
    }
    const result = setPaneAgentView(agent, selected === 'default' ? null : selected);
    if (result === 'saved') return;
    select.value = previous;
    relayStore.showToast(result === 'invalid-target'
      ? $i18n('manage.no_stable_identity')
      : $i18n('manage.view_save_failed'), true);
  }

  function nextName(): string | null {
    const value = name.trim();
    if (!value) {
      relayStore.showToast($i18n('manage.enter_name'), true);
      return null;
    }
    return value;
  }

  async function renameTab() {
    if (!agent || readOnly) return;
    const value = nextName();
    if (!value) return;
    busy = true;
    try {
      await relayStore.sendToAgent(agent, { type: 'agent_rename', name: value });
      open = false;
      relayStore.showToast(`Tab renamed to ${value}.`);
    } catch (error) {
      relayStore.showToast((error as Error).message, true);
    } finally {
      busy = false;
    }
  }

  async function renameSession() {
    if (!agent || readOnly || !sessionRenameAvailable) return;
    const value = nextName();
    if (!value) return;
    busy = true;
    try {
      await relayStore.sendToAgent(agent, { type: 'submit_prompt', text: `/rename ${value}` });
      open = false;
      relayStore.showToast(`Session rename sent for ${value}.`);
    } catch (error) {
      relayStore.showToast((error as Error).message, true);
    } finally {
      busy = false;
    }
  }

  async function clearAgent() {
    if (!agent || readOnly) return;
    if (confirming !== 'clear') {
      void beginConfirm('clear');
      return;
    }
    const { relay_id: relayId, cwd } = agent;
    busy = true;
    try {
      const result = await relayStore.sendToAgent(agent, { type: 'agent_clear' }, 45_000);
      const warning = String(result.data?.warning || '');
      relayStore.showToast(warning || 'Agent cleared.', Boolean(warning));
      const rawPaneId = String(result.data?.pane_id || '');
      const replacement = await relayStore.waitForAgent(relayId, {
        rawPaneId,
        name: String(result.data?.name || ''),
        cwd: String(result.data?.cwd || cwd || ''),
      });
      open = false;
      if (replacement) {
        replaceView(agentOpeningRoute(replacement));
      }
    } catch (error) {
      relayStore.showToast((error as Error).message, true);
    } finally {
      busy = false;
    }
  }

  async function stopAgent() {
    if (!agent || readOnly) return;
    if (confirming !== 'stop') {
      void beginConfirm('stop');
      return;
    }
    busy = true;
    try {
      await relayStore.sendToAgent(agent, { type: 'agent_stop' });
      open = false;
      relayStore.showToast('Agent stopped.');
      replaceView({ view: 'agents' });
    } catch (error) {
      relayStore.showToast((error as Error).message, true);
    } finally {
      busy = false;
    }
  }
</script>

<AppDialog id="manage-agent-dialog" bind:open title={$i18n('manage.title')} description={agent ? `${displayName(agent)} @${hostLabel(agent)}` : $i18n('manage.agent_unavailable')}>
  {#if renameMode}
    <form class="form-stack" onsubmit={(event) => {
      event.preventDefault();
      if (renameMode === 'tab') void renameTab();
      else void renameSession();
    }}>
      <label for="manage-name">{$i18n('manage.new_name', { kind: $i18n(renameMode === 'tab' ? 'manage.kind_tab' : 'manage.kind_session') })}</label>
      <input bind:this={nameInput} id="manage-name" bind:value={name} required autocomplete="off" />
      <div class="dialog-actions">
        <Button type="submit" disabled={busy || readOnly}>{$i18n('common.rename')}</Button>
        <Button variant="ghost" disabled={busy} onclick={cancelRename}>{$i18n('common.cancel')}</Button>
      </div>
    </form>
  {:else if confirming}
    <div bind:this={confirmPanel} class="form-stack">
      <p class="warning" role="alert">
        {confirming === 'stop'
          ? $i18n('manage.stop_confirm')
          : $i18n('manage.clear_confirm')}
      </p>
      <div class="dialog-actions">
        <Button
          variant={confirming === 'stop' ? 'danger' : 'secondary'}
          disabled={busy || readOnly}
          onclick={confirming === 'stop' ? stopAgent : clearAgent}
        >{confirming === 'stop' ? 'Confirm Stop' : 'Confirm Clear'}</Button>
        <Button variant="ghost" data-confirm-cancel="true" disabled={busy} onclick={cancelConfirm}>{$i18n('common.cancel')}</Button>
      </div>
    </div>
  {:else}
    <ManageKeyRow>
      {#snippet children(editKeyRow)}
        <div bind:this={actionMenu} class="form-stack">
          <label for="pane-default-view">{$i18n('settings.default_view')}</label>
          <select
            id="pane-default-view"
            aria-describedby="pane-default-view-help"
            value={paneViewSelection}
            disabled={busy || !panePreferenceKey}
            onchange={changePaneView}
          >
            <option value="default">{inheritedPaneViewLabel}</option>
            <option value="terminal">{$i18n('common.terminal')}</option>
            <option value="conversation">{$i18n('common.conversation')}</option>
          </select>
          <p id="pane-default-view-help" class="hint">
            {#if panePreferenceKey}
              Only affects this pane on this device. Applied the next time you open it.
            {:else}
              A stable pane identity is unavailable, so this preference cannot be saved yet.
            {/if}
          </p>
          <div class="dialog-actions">
            {#if capabilities.includes('tab_rename')}
              <Button data-rename-action="tab" disabled={busy || readOnly} onclick={() => beginRename('tab')}>{$i18n('manage.rename_tab')}</Button>
            {/if}
            {#if sessionRenameAvailable}
              <Button data-rename-action="session" variant="secondary" disabled={busy || readOnly} onclick={() => beginRename('session')}>{$i18n('manage.rename_session')}</Button>
            {/if}
            {#if capabilities.includes('agent_launch')}
              <Button data-confirm-action="clear" variant="secondary" disabled={busy || readOnly} onclick={clearAgent}>{$i18n('manage.clear_agent')}</Button>
            {/if}
            <Button data-confirm-action="stop" variant="danger" disabled={busy || readOnly} onclick={stopAgent}>{$i18n('manage.stop_agent')}</Button>
            {@render editKeyRow()}
            <Button variant="ghost" disabled={busy} onclick={() => { open = false; }}>{$i18n('common.close')}</Button>
          </div>
        </div>
      {/snippet}
    </ManageKeyRow>
  {/if}
</AppDialog>
