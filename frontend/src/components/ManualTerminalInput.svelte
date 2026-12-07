<script lang="ts">
  import { i18n } from '$lib/i18n';
  import { onDestroy, onMount, tick, untrack } from 'svelte';
  import Button from '$components/ui/Button.svelte';
  import { relayStore } from '$lib/store';
  import { dispatchFlag } from '$lib/composer';
  import { piPromptDelivery } from '$lib/pi-prompt.svelte';
  import { terminalTextError } from '$lib/terminal-input-policy';
  import { keyResultMessage } from '$lib/terminal-key-messages';
  import { freshAgentStatus } from '$lib/input-target-state';
  import { guardReload } from '$lib/reload-guard';
  import { paneActive, pollPane } from '$lib/pane-activity.svelte';
  import { terminalDraftState } from '$lib/terminal-draft-state.svelte';
  import { stripAnsi } from '$lib/terminal';
  import type { Agent, TerminalFrame } from '$lib/types';
  import type { TerminalInputDelivery } from '$lib/terminal-input-delivery.svelte';

  let { agent, frame, active, readOnly, delivery, onexit, returnFocus }:
    { agent: Agent; frame?: TerminalFrame; active: boolean; readOnly: boolean; delivery: TerminalInputDelivery; onexit: () => void; returnFocus?: () => void } = $props();
  const sending = $derived(delivery.pending);
  const uncertain = $derived(delivery.uncertain);
  let input = $state<HTMLInputElement>();
  const connections = relayStore.connections;
  const inputState = terminalDraftState(() => agent, () => frame);
  const connection = $derived($connections.get(agent.relay_id));
  const canRead = $derived(active && !readOnly && freshAgentStatus(connection) && paneActive.current);
  const ready = $derived(canRead && inputState.ready && Boolean(connection?.capabilities.includes('manual_terminal_input')));
  $effect(() => {
    if (!canRead) return;
    return untrack(() => pollPane(agent));
  });
  let text = $state('');
  let feedback = $state('');
  let mounted = true;
  const masked = $derived(frame?.noEcho !== false);
  const piDelivery = $derived(piPromptDelivery(agent));
  const disabled = $derived(!active || !ready || sending || uncertain || piDelivery.pending || piDelivery.uncertain);
  $effect(() => {
    if (!active) { text = ''; return; }
    void tick().then(() => { if (mounted && active) input?.focus(); });
  });
  onDestroy(() => { mounted = false; });
  onMount(() => guardReload(() => (active && text ? 'draft' : null)));
  onMount(() => {
    const changed = () => { if (document.visibilityState === 'hidden') onexit(); };
    document.addEventListener('visibilitychange', changed);
    return () => document.removeEventListener('visibilitychange', changed);
  });

  async function leave() {
    if (sending) return;
    onexit();
    await tick();
    if (mounted && !active && paneActive.current) returnFocus?.();
  }

  function paste(event: ClipboardEvent) {
    const error = terminalTextError(event.clipboardData?.getData('text/plain') || '');
    if (error) { event.preventDefault(); feedback = error; }
  }

  async function send(enter = false) {
    if (disabled) return;
    const submitted = text;
    const error = enter ? '' : terminalTextError(submitted);
    if (error) { feedback = error; return; }
    const attempt = delivery;
    if (!attempt.begin()) return;
    let unconfirmed = true;
    feedback = '';
    try {
      const result = await relayStore.sendToAgent({ ...agent }, enter
        ? { type: 'send_keys', keys: ['Enter'], activity_label: 'Manual Enter' }
        : { type: 'send_terminal_text', text: submitted });
      unconfirmed = result.phase !== 'completed' || !result.ok;
      if (!mounted) return;
      if (!unconfirmed) {
        if (!enter && text === submitted) text = '';
        const message = keyResultMessage?.(result);
        feedback = enter
          ? `${$i18n('terminal.enter_delivered')}${message ? ` ${message}` : ''}`
          : $i18n('terminal.text_delivered_no_enter');
      }
    } catch (error) {
      unconfirmed = !dispatchFlag(error, 'not_started');
      if (mounted) feedback = $i18n('terminal.delivery_unconfirmed');
    } finally {
      attempt.finish(unconfirmed);
    }
  }
</script>

<section hidden={!active} aria-label={$i18n('common.keyboard')}>
  <p id="terminal-input-effect" class="hint">{$i18n('terminal.write_hint')}</p>
  <details>
    <summary>{$i18n('terminal.current_context')}</summary>
    <pre style="max-height:12rem;overflow:auto;white-space:pre-wrap;overflow-wrap:anywhere">{frame ? stripAnsi(frame.content).slice(-12_000) : $i18n('terminal.waiting_context')}</pre>
  </details>
  <label>
    {$i18n('terminal.text')}
    <input bind:this={input} aria-describedby="terminal-input-effect" style="width:100%;min-height:44px" type={masked ? 'password' : 'text'} bind:value={text} autocomplete="off" autocorrect="off" autocapitalize="none" spellcheck="false"
      onpaste={paste}
      onbeforeinput={(event) => { if (event.data && terminalTextError(event.data)) { event.preventDefault(); feedback = $i18n('terminal.one_line_hint'); } }}
      onkeydown={(event) => { if (event.key === 'Enter') event.preventDefault(); }} />
  </label>
  {#if masked}<p class="hint">{$i18n('terminal.visibility_hidden')}</p>{/if}
  <div class="quick-actions">
    <Button disabled={disabled || !text} onclick={() => send()}>{$i18n('terminal.send_text')}</Button>
    <Button disabled={disabled} onclick={() => send(true)}>{$i18n('terminal.enter')}</Button>
    <Button variant="secondary" disabled={sending} onclick={leave}>{$i18n('common.close')}</Button>
  </div>
  {#if !connection?.capabilities.includes('manual_terminal_input')}
    <p role="status">{$i18n('terminal.manual_unsupported')}</p>
  {:else if !ready}<p role="status">{$i18n('terminal.fresh_context_needed')}</p>{/if}
  {#if uncertain}
    <p role="alert">{$i18n('terminal.delivery_uncertain')}</p>
    <Button variant="secondary" disabled={!ready || !delivery.canInspect(frame?.readStartedAt)} onclick={() => { if (ready && delivery.inspect(frame?.readStartedAt)) feedback = ''; }}>{$i18n('terminal.checked')}</Button>
  {/if}
  {#if feedback}<p role="status">{feedback}</p>{/if}
</section>
