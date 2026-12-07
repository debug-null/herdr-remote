<script lang="ts">
  import { i18n } from '$lib/i18n';
  import Button from '$components/ui/Button.svelte';
  import CopyIcon from '$components/ui/CopyIcon.svelte';
  import { copyText } from '$lib/clipboard';
  import { fencedCodeText } from '$lib/markdown';
  import { securityState } from '$lib/security';
  import {
    toggleSpeech as toggleResponseSpeech,
    speechEnabled,
    speechLanguage,
    speechLanguageLabel,
    speechState,
  } from '$lib/speech';
  import { relayStore } from '$lib/store';
  import type { Agent, ConversationEntry } from '$lib/types';

  let { entry, agent, agentName }: { entry: ConversationEntry; agent: Agent; agentName: string } = $props();
  const connections = relayStore.connections;
  const code = $derived(fencedCodeText(entry.text));

  function toggleSpeech(text: string): void {
    void toggleResponseSpeech(
      text,
      $connections.get(agent.relay_id)?.speechLanguages ?? [],
      (chunk, language) => relayStore.speakToAgent(agent, chunk, language),
      (message) => relayStore.showToast(message, true),
    );
  }

  async function copyMarkdown(entry: ConversationEntry) {
    if (!entry.text || !navigator.clipboard?.writeText) {
      relayStore.showToast($i18n('settings.clipboard_unavailable'), true);
      return;
    }
    if (await copyText(entry.text)) {
      relayStore.showToast($i18n('conversation.markdown_copied'));
    } else {
      relayStore.showToast($i18n('settings.copy_failed'), true);
    }
  }
  async function copyCode(code: string) {
    if ($securityState.locked || !navigator.clipboard?.writeText) {
      relayStore.showToast($i18n('conversation.clipboard_locked'), true);
      return;
    }
    if (await copyText(code)) {
      relayStore.showToast($i18n('conversation.code_copied'));
    } else {
      relayStore.showToast($i18n('settings.copy_failed'), true);
    }
  }
</script>

{#if entry.role === 'assistant' && entry.text && $speechEnabled}
  <Button
    variant="ghost"
    size="sm"
    aria-label={$speechState === 'speaking' ? $i18n('speech.stop_reading_response') : $i18n('speech.read_aloud')}
    title={$speechState === 'speaking' ? $i18n('speech.stop_reading') : $i18n('speech.read_in', { lang: speechLanguageLabel($speechLanguage) })}
    onclick={() => toggleSpeech(entry.text)}
  >{$speechState === 'speaking' ? $i18n('speech.stop') : $i18n('speech.speak')}</Button>
{/if}
{#if entry.text}
  <Button
    class="copy-conversation-markdown"
    variant="ghost"
    size="icon"
    aria-label={`Copy ${entry.role === 'user' ? 'your' : agentName} message as Markdown`}
    title={$i18n('message.copy_markdown')}
    onclick={() => copyMarkdown(entry)}
  >
    <CopyIcon />
  </Button>
{/if}
{#if code}
  <Button
    class="copy-conversation-code"
    variant="ghost"
    size="icon"
    disabled={$securityState.locked}
    aria-label={`Copy code from ${entry.role === 'user' ? 'your' : agentName} message`}
    title={$i18n('message.copy_code')}
    onclick={() => copyCode(code)}
  >&lt;/&gt;</Button>
{/if}
