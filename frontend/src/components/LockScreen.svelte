<script lang="ts">
  import { i18n } from '$lib/i18n';
  import AppDialog from '$components/ui/AppDialog.svelte';
  import Button from '$components/ui/Button.svelte';
  import { securityState, unlockWithDevice } from '$lib/security';
</script>

<AppDialog
  id="unlock-dialog"
  open={$securityState.locked}
  dismissible={false}
  title={$i18n('lock.title')}
  description={$securityState.reason === 'resume'
    ? $i18n('lock.verify_resume')
    : $i18n('lock.verify_method')}
>
  <Button disabled={$securityState.busy} onclick={() => unlockWithDevice($securityState.reason)}>{$i18n('lock.unlock')}</Button>
  {#if $securityState.status}<p class="form-status" role="status">{$securityState.status}</p>{/if}
</AppDialog>
