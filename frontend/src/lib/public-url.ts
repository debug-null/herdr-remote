/**
 * The relay's public reachability, as configured with HERDR_PUBLIC_URL on the
 * relay and read back through the loopback-only admin status endpoint. The
 * answer is cached in local storage: invitations minted much later still carry
 * the public address, and a browser that never reaches the loopback API simply
 * has no public address to give out.
 */

const CACHE_KEY = 'herdr.public_url';

export function cachedPublicUrl(storage: Pick<Storage, 'getItem'> = localStorage): string {
  try {
    return storage.getItem(CACHE_KEY) ?? '';
  } catch {
    return '';
  }
}

export async function fetchPublicUrl(
  fetchImpl: typeof fetch = fetch,
  storage: Pick<Storage, 'getItem' | 'setItem'> = localStorage,
): Promise<string> {
  try {
    const response = await fetchImpl('/api/admin/status', { headers: { 'X-Herdr-Admin': '1' } });
    if (!response.ok) return cachedPublicUrl(storage);
    const data = await response.json();
    const url = typeof data?.public_url === 'string' ? data.public_url : '';
    if (url) {
      try { storage.setItem(CACHE_KEY, url); } catch { /* private mode: memory only */ }
      return url;
    }
  } catch {
    // Not a loopback browser or relay too old: fall through to whatever is cached.
  }
  return cachedPublicUrl(storage);
}

/** True when the relay URL only exists on this computer, so an invitation
 *  carrying it would be dead anywhere else. */
export function isLoopbackRelayUrl(url: string): boolean {
  try {
    const host = new URL(url.replace(/^ws/, 'http')).hostname;
    return host === 'localhost' || host === '127.0.0.1' || host === '[::1]' || host === '::1';
  } catch {
    return false;
  }
}

/** Derives the pair (web base, websocket relay URL) an invitation should carry
 *  for a public endpoint like `https://relay.example.com`. */
export function publicInvitationAddresses(publicUrl: string): { webBase: string; relayUrl: string } | null {
  try {
    const parsed = new URL(/^https?:\/\//.test(publicUrl) ? publicUrl : `https://${publicUrl}`);
    if (!parsed.host) return null;
    const webBase = `https://${parsed.host}`;
    return { webBase, relayUrl: `wss://${parsed.host}` };
  } catch {
    return null;
  }
}
