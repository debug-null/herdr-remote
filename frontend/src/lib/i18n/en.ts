import type { Dictionary } from './index';

const en: Dictionary = {
  'admin.title': 'Admin',
  'admin.status': 'Status',
  'admin.version_line': 'Version {version}',
  'admin.loading': 'Loading…',
  'admin.load_failed': 'Failed to load status',
  'admin.retry': 'Retry',
  'admin.status.version': 'Version',
  'admin.status.revision': 'Revision',
  'admin.status.instance': 'Instance',
  'admin.status.backend': 'Backend',
  'admin.status.readiness': 'Readiness',
  'admin.status.devices_paired': 'Paired devices',
  'admin.status.transport_hint': 'Transport mode',
  'admin.readiness.ready': 'Ready',
  'admin.readiness.starting': 'Starting',
  'admin.readiness.degraded': 'Degraded',
  'admin.transport.local': 'Local only',
  'admin.m1_notice': 'This is the M1 skeleton page. More management features are coming.',

  // Agent status labels
  'agents.status.needs_input': 'Needs input',
  'agents.status.needs_inspection': 'Needs inspection',
  'agents.status.working': 'Working',
  'agents.status.new_result': 'New result',
  'agents.status.idle': 'Idle',
  'agents.status.status_unknown': 'Status unknown',
  'agents.status.done': 'Done',

  // Connection states
  'conn.connecting': 'connecting',
  'conn.disconnected': 'disconnected',
  'conn.connected': 'connected',
  'conn.inventory_loading': 'connected; agent inventory loading',
  'conn.inventory_unavailable': 'connected; agent inventory unavailable',

  // Home
  'home.agents_aria': 'Agents',
  'home.show_servers': 'Show servers',
  'home.hidden_attention': '{count} need attention while hidden',
  'home.inventory_unavailable': '{label} is connected, but its Herdr agent inventory is unavailable.',
  'home.inventory_refresh_hint': 'Refresh after checking Herdr on that computer.',
  'home.inventory_stale': 'Previously reported agents are shown as stale.',
  'home.all_hidden': 'All servers are hidden.',
  'home.tagline': 'Monitor and approve agents from your phone.',
  'home.setup_step1': 'Run a relay on each computer.',
  'home.setup_step2a': 'Give each computer its own ',
  'home.setup_step2b': ' URL.',
  'home.setup_step3': 'Use each computer’s setup QR code or add the relay in Settings.',
  'home.loading_agents': 'Loading agents…',
  'home.no_chat_agents': 'No chat agents are running.',
  'home.deferred_step1': 'Add Herdr to the Home Screen, then open it there to finish pairing.',
  'home.deferred_step2': 'This browser tab keeps the setup link unused so the installed app can redeem it.',
  'home.waiting_relays': 'Waiting for relays…',
  'home.workspaces_aria': 'Workspaces',
  'shell.nav.home': 'Home',
  'shell.nav.settings': 'Settings',
  'shell.relays': '{connected}/{total} relays connected',
};

export default en;
