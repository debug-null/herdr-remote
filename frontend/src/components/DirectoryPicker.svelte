<script lang="ts">
  import { i18n } from '$lib/i18n';
  import Button from '$components/ui/Button.svelte';
  import type { RelayConnectionView } from '$lib/types';

  let {
    connection,
    cwd,
    listId,
    labelId,
    element = $bindable(),
    open = $bindable(false),
    onselect,
    notice = '',
    emptyNotice = '',
  }: {
    connection: Pick<RelayConnectionView, 'directoryBrowser' | 'directoryLoading' | 'directoryError'> | undefined;
    cwd: string;
    listId: string;
    labelId: string;
    element?: HTMLDivElement;
    open?: boolean;
    onselect: (path: string) => void;
    notice?: string;
    emptyNotice?: string;
  } = $props();
</script>

<div bind:this={element} class:open class="directory-browser" aria-labelledby={labelId}>
  <div class="directory-toolbar">
    <Button
      size="icon"
      variant="secondary"
      aria-label={$i18n('directory.open_parent')}
      disabled={!connection?.directoryBrowser?.parent}
      onclick={() => connection?.directoryBrowser?.parent && onselect(connection.directoryBrowser.parent)}
    >↑</Button>
    <button
      class="directory-current"
      type="button"
      aria-expanded={open}
      aria-controls={listId}
      onclick={() => { open = !open; }}
    >
      <span>{connection?.directoryBrowser?.current.label || cwd || (connection?.directoryLoading ? 'Loading…' : 'Unavailable')}</span>
      <span aria-hidden="true">⌄</span>
    </button>
  </div>
  {#if open}
    <div id={listId} class="directory-list" aria-label={$i18n('directory.subdirectories')}>
      {#if notice}
        <p>{notice}</p>
      {:else if connection?.directoryLoading}
        <p>{$i18n('directory.loading')}</p>
      {:else if connection?.directoryError}
        <p role="alert">{connection.directoryError}</p>
      {:else}
        {#if connection?.directoryBrowser?.parent}
          <button type="button" onclick={() => onselect(connection.directoryBrowser?.parent || '')}>{$i18n('directory.parent')}</button>
        {/if}
        {#each connection?.directoryBrowser?.directories || [] as directory (directory.path)}
          <button type="button" onclick={() => onselect(directory.path)}>📁 {directory.name}</button>
        {/each}
        {#if emptyNotice && connection?.directoryBrowser && !connection.directoryBrowser.directories.length}
          <p>{emptyNotice}</p>
        {/if}
      {/if}
    </div>
  {/if}
</div>
