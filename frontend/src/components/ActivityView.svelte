<script lang="ts">
  import { i18n } from '$lib/i18n';
  import { onMount } from 'svelte';
  import AppDialog from '$components/ui/AppDialog.svelte';
  import StatusMark from '$components/StatusMark.svelte';
  import Button from '$components/ui/Button.svelte';
  import { activityMatchesSearch, activityMark, activityMetadata } from '$lib/activity';
  import { dailyActivitySummary, formatWorkingDuration } from '$lib/daily-activity';
  import { navigate } from '$lib/router';
  import { relayStore } from '$lib/store';
  import type { Activity } from '$lib/types';

  const activities = relayStore.activities;
  const agents = relayStore.agents;
  let search = $state('');
  let confirmOpen = $state(false);
  let deleting = $state(false);
  let now = $state(Date.now());
  function activityIsDisplayable(activity: Activity): boolean {
    return String(activity.kind || '').toLocaleLowerCase() !== 'working';
  }
  const displayedActivities = $derived($activities.filter(activityIsDisplayable));
  const visible = $derived(displayedActivities.filter((activity) => activityMatchesSearch(activity, search.trim())));
  const daily = $derived(dailyActivitySummary($activities, $agents, now));

  onMount(() => {
    relayStore.requestActivities();
    const timer = setInterval(() => { now = Date.now(); }, 60_000);
    return () => clearInterval(timer);
  });

  function open(activity: Activity) {
    navigate({ view: 'activity_detail', key: activity.activity_key });
  }

  async function deleteAll() {
    if (deleting) return;
    deleting = true;
    try {
      await relayStore.clearActivities();
      confirmOpen = false;
      relayStore.showToast($i18n('activity.deleted'));
    } catch (error) {
      confirmOpen = false;
      relayStore.showToast((error as Error).message, true);
    } finally {
      deleting = false;
    }
  }
</script>

<main class="page activity-page" aria-labelledby="activity-title">
  <div class="activity-detail-head activity-toolbar">
    <h2 id="activity-title">{$i18n('activity.title')}</h2>
    <Button variant="danger" size="sm" disabled={!$activities.length || deleting} onclick={() => { confirmOpen = true; }}>{$i18n('activity.delete_all')}</Button>
  </div>
  <section class="activity-summary" aria-labelledby="activity-summary-title">
    <header>
      <div>
        <h3 id="activity-summary-title">{$i18n('activity.last_24h')}</h3>
        <p>Across {daily.relays} {daily.relays === 1 ? 'relay' : 'relays'} · retained activity</p>
      </div>
      <time datetime={new Date(daily.since).toISOString()}>Since {new Date(daily.since).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' })}</time>
    </header>
    <div class="activity-summary-metrics">
      <div><strong>{formatWorkingDuration(daily.workingMs)}</strong><span>{$i18n('activity.working')}</span></div>
      <div><strong>{daily.attention}</strong><span>{$i18n('activity.needed_you')}</span></div>
      <div><strong>{daily.completions}</strong><span>{$i18n('activity.completed')}</span></div>
      <div><strong>{daily.actions}</strong><span>{$i18n('activity.actions')}</span></div>
    </div>
    {#if daily.agents.length}
      <details>
        <summary>{$i18n('activity.by_agent')} <span>{daily.agents.length}</span></summary>
        <div class="activity-summary-agents">
          {#each daily.agents as item (item.key)}
            <div>
              <span><strong>{item.label}</strong><small>@{item.host}</small></span>
              <span>{formatWorkingDuration(item.workingMs)} · {item.attention} needs · {item.completions} done</span>
            </div>
          {/each}
        </div>
      </details>
    {/if}
  </section>
  <label class="sr-only" for="activity-search">{$i18n('activity.search')}</label>
  <input id="activity-search" class="activity-search" bind:value={search} type="search" placeholder={$i18n('activity.search_placeholder')} />
  <div class="activity-list" aria-live="polite">
    {#if !displayedActivities.length}
      <div class="empty-state">{$i18n('activity.empty')}</div>
    {:else if !visible.length}
      <div class="empty-state">{$i18n('activity.no_matches')}</div>
    {/if}
    {#each visible as activity (activity.activity_key)}
      <button type="button" class="agent-card activity-item" onclick={() => open(activity)}>
        <span class="activity-title">
          <StatusMark {...activityMark(activity.status)} />
          <strong class="agent-project">{activity.summary || activity.kind || 'Activity'}</strong>
          <time datetime={new Date(Number(activity.timestamp)).toISOString()}>{new Date(Number(activity.timestamp)).toLocaleString([], { dateStyle: 'short', timeStyle: 'short' })}</time>
          <span class="activity-chevron" aria-hidden="true">›</span>
        </span>
        <span class="activity-meta">{activityMetadata(activity)}</span>
      </button>
    {/each}
  </div>
</main>

<AppDialog
  id="delete-activities-dialog"
  bind:open={confirmOpen}
  title={$i18n('activity.delete_all_title')}
  description={$i18n('activity.delete_all_desc')}
  dismissible={!deleting}
>
  <p class="hint">{$i18n('activity.delete_safe')}</p>
  <div class="dialog-actions">
    <Button variant="danger" disabled={deleting} onclick={deleteAll}>{deleting ? $i18n('activity.deleting') : $i18n('activity.delete_all')}</Button>
    <Button variant="ghost" disabled={deleting} onclick={() => { confirmOpen = false; }}>{$i18n('common.cancel')}</Button>
  </div>
</AppDialog>
