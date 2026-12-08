import { describe, expect, it } from 'vitest';
import { cachedPublicUrl, fetchPublicUrl, isLoopbackRelayUrl, publicInvitationAddresses } from '../../src/lib/public-url';

function memoryStorage(initial: Record<string, string> = {}) {
  const data = new Map(Object.entries(initial));
  return {
    getItem: (k: string) => data.get(k) ?? null,
    setItem: (k: string, v: string) => { data.set(k, v); },
  };
}

describe('isLoopbackRelayUrl', () => {
  it('detects loopback variants', () => {
    expect(isLoopbackRelayUrl('ws://127.0.0.1:8377')).toBe(true);
    expect(isLoopbackRelayUrl('ws://localhost:8377')).toBe(true);
    expect(isLoopbackRelayUrl('ws://[::1]:8377')).toBe(true);
    expect(isLoopbackRelayUrl('wss://herdr.weilai.info')).toBe(false);
    expect(isLoopbackRelayUrl('')).toBe(false);
  });
});

describe('publicInvitationAddresses', () => {
  it('derives web base and wss relay url', () => {
    expect(publicInvitationAddresses('https://herdr.weilai.info')).toEqual({
      webBase: 'https://herdr.weilai.info',
      relayUrl: 'wss://herdr.weilai.info',
    });
  });
  it('accepts bare hosts and strips paths', () => {
    expect(publicInvitationAddresses('herdr.weilai.info')?.relayUrl).toBe('wss://herdr.weilai.info');
  });
  it('rejects garbage', () => {
    expect(publicInvitationAddresses('')).toBeNull();
  });
});

describe('fetchPublicUrl', () => {
  it('caches a configured public url', async () => {
    const storage = memoryStorage();
    const fetchImpl = async () => new Response(JSON.stringify({ public_url: 'https://herdr.weilai.info' }), { status: 200 });
    const url = await fetchPublicUrl(fetchImpl as typeof fetch, storage as Storage);
    expect(url).toBe('https://herdr.weilai.info');
    expect(cachedPublicUrl(storage as Storage)).toBe('https://herdr.weilai.info');
  });
  it('falls back to cache when the endpoint is unreachable', async () => {
    const storage = memoryStorage({ 'herdr.public_url': 'https://cached.example.com' });
    const fetchImpl = async () => { throw new Error('tunnel browser cannot reach loopback api'); };
    const url = await fetchPublicUrl(fetchImpl as typeof fetch, storage as Storage);
    expect(url).toBe('https://cached.example.com');
  });
  it('returns empty when nothing is configured anywhere', async () => {
    const storage = memoryStorage();
    const fetchImpl = async () => new Response('{}', { status: 200 });
    expect(await fetchPublicUrl(fetchImpl as typeof fetch, storage as Storage)).toBe('');
  });
});
