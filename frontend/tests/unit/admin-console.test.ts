import { describe, expect, it } from 'vitest';
import { base64UrlDecode, base64UrlEncode } from '$lib/base64url';
import { deriveAdminToken } from '$lib/admin-client';
import {
  conclusionFor,
  isCurrentOption,
  publicUrlFor,
  relativeTime,
  transportOptionsFor,
} from '$lib/admin-console';
import type { AdminStatus } from '$lib/admin-client';

/**
 * The admin token derivation is checked against a fixed vector. The key is
 * written as bytes so no base64 text can be rewritten by a tool, and the
 * expected MAC is written the same way.
 */
const KEY_BYTES = new Uint8Array([
  1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27,
  28, 29, 30, 31, 32,
]);

const EXPECTED_MAC = [
  138, 68, 235, 75, 207, 156, 57, 172, 36, 234, 2, 240, 69, 151, 40, 182, 221, 122, 116, 63, 130, 219,
  237, 114, 181, 66, 207, 183, 182, 62, 222, 62,
];

function statusWith(overrides: Partial<AdminStatus> = {}): AdminStatus {
  return {
    version: 'dev',
    revision: '8da515f1',
    instance: 'mac-mini',
    backend: 'hc',
    readiness: 'ready',
    public_url: 'https://herdr.weilai.info',
    service: { installed: true, running: true, label: 'com.herdr-mobile-relay-hc.service' },
    ...overrides,
  };
}

describe('deriveAdminToken', () => {
  it('produces credential.version.mac for a known vector', async () => {
    const token = await deriveAdminToken('cred_test_1', 3, base64UrlEncode(KEY_BYTES));

    const parts = token.split('.');
    expect(parts).toHaveLength(3);
    expect(parts[0]).toBe('cred_test_1');
    expect(parts[1]).toBe('3');

    const mac = base64UrlDecode(parts[2]);
    expect(Array.from(mac)).toEqual(EXPECTED_MAC);
  });

  it('keeps the mac base64url encoded without padding', async () => {
    const token = await deriveAdminToken('cred_test_1', 3, base64UrlEncode(KEY_BYTES));
    const mac = token.split('.')[2];
    expect(mac).toMatch(/^[A-Za-z0-9_-]+$/);
    expect(mac).toBe(base64UrlEncode(new Uint8Array(EXPECTED_MAC)));
  });
});

describe('conclusionFor', () => {
  it('asks the user to start the relay when the service is down', () => {
    const conclusion = conclusionFor(statusWith({ service: { installed: true, running: false } }));

    expect(conclusion.kind).toBe('stopped');
    expect(conclusion.titleKey).toBe('admin.console.stopped.title');
    expect(conclusion.bodyKey).toBe('admin.console.stopped.body');
    expect(conclusion.action).toBe('start');
  });

  it('asks for a remote access mode when there is no public url', () => {
    const conclusion = conclusionFor(statusWith({ public_url: '' }));

    expect(conclusion.kind).toBe('unreachable');
    expect(conclusion.titleKey).toBe('admin.console.unreachable.title');
    expect(conclusion.bodyKey).toBe('admin.console.unreachable.body');
    expect(conclusion.action).toBe('pairing');
  });

  it('shows the address once the relay is running and reachable', () => {
    const conclusion = conclusionFor(statusWith());

    expect(conclusion.kind).toBe('ready');
    expect(conclusion.titleKey).toBe('admin.console.ready.title');
    expect(conclusion.bodyKey).toBe('admin.console.ready.body');
    expect(conclusion.action).toBe('pairing');
  });

  it('treats a relay without service information as running', () => {
    const conclusion = conclusionFor(statusWith({ service: undefined }));

    expect(conclusion.kind).toBe('ready');
  });

  it('falls back to the tunnel url when the top level url is empty', () => {
    const status = statusWith({ public_url: '', tunnel: { temporary: true, public_url: 'https://x.test' } });

    expect(publicUrlFor(status)).toBe('https://x.test');
    expect(conclusionFor(status).kind).toBe('ready');
  });
});

describe('transport helpers', () => {
  const status = statusWith({
    transport: {
      current: 'stable',
      blocked_reason: '',
      options: [
        { kind: 'stable', active: true, available: true, hint: '固定域名' },
        { kind: 'temporary', active: false, available: true, hint: '临时隧道' },
      ],
    },
  });

  it('keeps the option order the server sent', () => {
    expect(transportOptionsFor(status).map((option) => option.kind)).toEqual(['stable', 'temporary']);
  });

  it('marks the active option as the one in use', () => {
    const options = transportOptionsFor(status);
    expect(isCurrentOption(status, options[0])).toBe(true);
    expect(isCurrentOption(status, options[1])).toBe(false);
  });

  it('treats tailscale as the tailscale-on option', () => {
    const tailscale = statusWith({
      transport: {
        current: 'tailscale',
        options: [{ kind: 'tailscale-on', active: false, available: true, hint: '' }],
      } as unknown as AdminStatus['transport'],
    });

    expect(isCurrentOption(tailscale, tailscale.transport!.options![0])).toBe(true);
  });
});

describe('relativeTime', () => {
  const now = new Date('2026-12-07T12:00:00Z');

  it('reports a missing timestamp as never', () => {
    expect(relativeTime(undefined, now)).toEqual({ key: 'admin.time.never' });
  });

  it('counts minutes, hours and days', () => {
    expect(relativeTime('2026-12-07T11:59:30Z', now)).toEqual({ key: 'admin.time.just_now' });
    expect(relativeTime('2026-12-07T11:30:00Z', now)).toEqual({
      key: 'admin.time.minutes',
      params: { count: 30 },
    });
    expect(relativeTime('2026-12-07T09:00:00Z', now)).toEqual({
      key: 'admin.time.hours',
      params: { count: 3 },
    });
    expect(relativeTime('2026-12-05T12:00:00Z', now)).toEqual({
      key: 'admin.time.days',
      params: { count: 2 },
    });
  });
});
