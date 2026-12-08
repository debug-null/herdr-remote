<script lang="ts">
  import { i18n } from '$lib/i18n';
  import { tick } from 'svelte';
  import Button from '$components/ui/Button.svelte';

  let { relayId, onPair }: { relayId: string; onPair: (relayId: string) => boolean } = $props();
  let confirming = $state(false);
  let panel = $state<HTMLDivElement | null>(null);

  async function beginConfirm() {
    confirming = true;
    await tick();
    panel?.querySelector<HTMLButtonElement>('[data-pair-cancel]')?.focus();
  }

  async function cancelConfirm() {
    confirming = false;
    await tick();
    panel?.querySelector<HTMLButtonElement>('button')?.focus();
  }
</script>

<div bind:this={panel} data-settings-pinned={confirming || undefined}>
  {#if confirming}
    <p class="warning" role="alert">
      {$i18n('pair.deferred_hint')}
    </p>
    <div class="dialog-actions">
      <Button onclick={() => { onPair(relayId); confirming = false; }}>{$i18n('common.confirm')}</Button>
      <Button variant="secondary" data-pair-cancel onclick={() => void cancelConfirm()}>{$i18n('common.cancel')}</Button>
    </div>
  {:else}
    <Button variant="secondary" onclick={() => void beginConfirm()}>{$i18n('pair.use_this_browser')}</Button>
  {/if}
</div>
