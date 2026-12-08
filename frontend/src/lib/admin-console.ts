import type { AdminStatus, AdminTransportKind, AdminTransportOption } from './admin-client';

/**
 * Pure helpers behind the admin console.
 *
 * The console answers one question first: "what should I do right now?". The
 * answer is derived from the relay status here, so it can be unit tested
 * without rendering anything.
 */

export type AdminConclusionKind = 'stopped' | 'unreachable' | 'ready';
export type AdminConclusionAction = 'start' | 'pairing';

export interface AdminConclusion {
  kind: AdminConclusionKind;
  titleKey: string;
  bodyKey: string;
  action: AdminConclusionAction;
}

const STOPPED: AdminConclusion = {
  kind: 'stopped',
  titleKey: 'admin.console.stopped.title',
  bodyKey: 'admin.console.stopped.body',
  action: 'start',
};

const UNREACHABLE: AdminConclusion = {
  kind: 'unreachable',
  titleKey: 'admin.console.unreachable.title',
  bodyKey: 'admin.console.unreachable.body',
  action: 'pairing',
};

const READY: AdminConclusion = {
  kind: 'ready',
  titleKey: 'admin.console.ready.title',
  bodyKey: 'admin.console.ready.body',
  action: 'pairing',
};

/** The address the phone opens, preferring the explicit public url. */
export function publicUrlFor(status: AdminStatus | null | undefined): string {
  if (!status) return '';
  const direct = (status.public_url ?? '').trim();
  if (direct) return direct;
  return (status.tunnel?.public_url ?? '').trim();
}

/**
 * The one thing the user should do next.
 *
 * A relay that is not running comes first, then a relay the phone cannot
 * reach, and only then the happy path.
 */
export function conclusionFor(status: AdminStatus | null | undefined): AdminConclusion {
  if (!status) return STOPPED;
  // A relay that never reported a service is assumed to be running: the
  // status endpoint of an older backend simply does not know about it.
  if (status.service && status.service.running !== true) return STOPPED;
  if (!publicUrlFor(status)) return UNREACHABLE;
  return READY;
}

/** The remote access options the server offers, in the order it sent them. */
export function transportOptionsFor(status: AdminStatus | null | undefined): AdminTransportOption[] {
  return status?.transport?.options ?? [];
}

/** True when the option is the one in use right now. */
export function isCurrentOption(
  status: AdminStatus | null | undefined,
  option: AdminTransportOption,
): boolean {
  if (option.active === true) return true;
  // The status type lists the transport kinds as switch requests, but the
  // server also reports "tailscale" as the transport in use.
  const current = status?.transport?.current as string | undefined;
  if (!current || current === 'none') return false;
  if (current === option.kind) return true;
  // The server reports Tailscale as one transport, but offers it as two
  // switches: turning it on and turning it off.
  return current === 'tailscale' && option.kind === 'tailscale-on';
}

/** The i18n key that names a transport option. */
export function transportTitleKey(kind: string): string {
  switch (kind) {
    case 'temporary':
      return 'admin.transport.option.temporary';
    case 'stable':
      return 'admin.transport.option.stable';
    case 'community':
      return 'admin.transport.option.community';
    case 'tailscale-on':
      return 'admin.transport.option.tailscale-on';
    case 'tailscale-off':
      return 'admin.transport.option.tailscale-off';
    default:
      return 'admin.transport.option.none';
  }
}

/** The i18n key that names a transport kind, for the summary lines. */
export function transportKindKey(kind: string | undefined): string {
  if (!kind || kind === 'none') return 'admin.transport.option.none';
  return transportTitleKey(kind === 'tailscale' ? 'tailscale-on' : kind);
}

export type RelativeTime = { key: string; params?: Record<string, number> };

/**
 * A coarse "last seen" label. Coarse on purpose: a phone that was online ten
 * minutes ago does not need second precision.
 */
export function relativeTime(
  value: string | number | Date | undefined | null,
  now: Date = new Date(),
): RelativeTime {
  if (value === undefined || value === null || value === '') return { key: 'admin.time.never' };
  const then = value instanceof Date ? value : new Date(value);
  if (Number.isNaN(then.getTime())) return { key: 'admin.time.never' };
  const seconds = Math.floor((now.getTime() - then.getTime()) / 1000);
  if (seconds < 60) return { key: 'admin.time.just_now' };
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return { key: 'admin.time.minutes', params: { count: minutes } };
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return { key: 'admin.time.hours', params: { count: hours } };
  const days = Math.floor(hours / 24);
  return { key: 'admin.time.days', params: { count: days } };
}

/** The wall clock time of a refresh, as "HH:MM:SS". */
export function formatClock(at: Date): string {
  const pad = (value: number) => String(value).padStart(2, '0');
  return `${pad(at.getHours())}:${pad(at.getMinutes())}:${pad(at.getSeconds())}`;
}

/** The transport kinds a switch request may carry. */
export function isSwitchableKind(kind: string): kind is AdminTransportKind {
  return (
    kind === 'temporary' ||
    kind === 'stable' ||
    kind === 'community' ||
    kind === 'tailscale-on' ||
    kind === 'tailscale-off'
  );
}
