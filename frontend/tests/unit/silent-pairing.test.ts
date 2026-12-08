import { describe, expect, it } from 'vitest';
import {
  shouldAttemptSilentPairing,
  fetchPairingOffer,
  relayConfigFromOffer,
  invitationFromOffer,
} from '../../src/lib/silent-pairing';
import type { RelayConfig } from '../../src/lib/types';

const noHash = { hash: '' } as Pick<Location, 'hash'>;
const localLocation = {
  hash: '',
  protocol: 'http:',
  host: '127.0.0.1:8399',
} as Pick<Location, 'hash' | 'protocol' | 'host'>;

function fakeRelay(id: string): RelayConfig {
  return { id, label: 'x', url: 'ws://example', token: '' };
}

describe('shouldAttemptSilentPairing', () => {
  it('is true when no relays are configured and the URL carries no setup', () => {
    expect(shouldAttemptSilentPairing([], noHash)).toBe(true);
  });

  it('is false when relays already exist', () => {
    expect(shouldAttemptSilentPairing([fakeRelay('a')], noHash)).toBe(false);
  });

  it('is false when the URL carries setup material', () => {
    expect(shouldAttemptSilentPairing([], { hash: '#setup=abcdefghijklmnop' } as Pick<Location, 'hash'>)).toBe(false);
    expect(shouldAttemptSilentPairing([], { hash: '#invite=abc' } as Pick<Location, 'hash'>)).toBe(false);
  });
});

describe('fetchPairingOffer', () => {
  const offer = {
    pairing_required: true,
    invitation_id: 'inv1',
    version: 1,
    secret: 's3cr3t',
    expires_at: '2026-12-04T10:18:34Z',
    label: 'host',
  };

  it('parses a 200 response and sends the admin header', async () => {
    let seenHeader = '';
    const fetchImpl = async (_url: string, init?: RequestInit) => {
      seenHeader = String((init?.headers as Record<string, string>)?.['X-Herdr-Admin'] ?? '');
      return new Response(JSON.stringify(offer), { status: 200 });
    };
    const result = await fetchPairingOffer(fetchImpl as typeof fetch);
    expect(seenHeader).toBe('1');
    expect(result?.invitation_id).toBe('inv1');
    expect(result?.pairing_required).toBe(true);
  });

  it('returns null on 403', async () => {
    const fetchImpl = async () => new Response('no', { status: 403 });
    expect(await fetchPairingOffer(fetchImpl as typeof fetch)).toBeNull();
  });

  it('returns null on network failure', async () => {
    const fetchImpl = async () => {
      throw new Error('offline');
    };
    expect(await fetchPairingOffer(fetchImpl as typeof fetch)).toBeNull();
  });

  it('returns null on malformed JSON', async () => {
    const fetchImpl = async () => new Response('not json', { status: 200 });
    expect(await fetchPairingOffer(fetchImpl as typeof fetch)).toBeNull();
  });
});

describe('relayConfigFromOffer', () => {
  it('derives the websocket url from the location for http', () => {
    const config = relayConfigFromOffer({ pairing_required: false, label: 'My Box' }, localLocation);
    expect(config).not.toBeNull();
    expect(config?.url).toBe('ws://127.0.0.1:8399');
    expect(config?.label).toBe('My Box');
    expect(config?.token).toBe('');
  });

  it('uses wss for https locations', () => {
    const config = relayConfigFromOffer(
      { pairing_required: false, label: 'x' },
      { ...localLocation, protocol: 'https:' },
    );
    expect(config?.url).toBe('wss://127.0.0.1:8399');
  });
});

describe('invitationFromOffer', () => {
  it('extracts invitation fields with expiry in milliseconds', () => {
    const invitation = invitationFromOffer({
      pairing_required: true,
      invitation_id: 'inv1',
      version: 2,
      secret: 's3cr3t',
      expires_at: '2026-12-04T10:18:34Z',
    });
    expect(invitation).not.toBeNull();
    expect(invitation?.id).toBe('inv1');
    expect(invitation?.version).toBe(2);
    expect(invitation?.secret).toBe('s3cr3t');
    expect(invitation?.expiresAt).toBe(new Date('2026-12-04T10:18:34Z').getTime());
  });

  it('is null when pairing is not required', () => {
    expect(invitationFromOffer({ pairing_required: false })).toBeNull();
  });

  it('is null when required fields are missing', () => {
    expect(invitationFromOffer({ pairing_required: true, invitation_id: 'x' })).toBeNull();
  });
});
