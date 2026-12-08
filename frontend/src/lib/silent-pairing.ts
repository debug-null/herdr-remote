import type { RelayConfig } from './types';

/**
 * Silent local pairing. A browser that talks to the relay over loopback is
 * already inside the trust boundary, so instead of making the user scan a QR
 * code the relay mints a one-use invitation through a loopback-only endpoint
 * and the normal enrollment machinery redeems it in the background. Remote
 * browsers get a 403 and fall back to the manual pairing flow unchanged.
 */
export interface PairingOffer {
  pairing_required: boolean;
  label?: string;
  invitation_id?: string;
  version?: number;
  secret?: string;
  expires_at?: string;
}

export interface SilentInvitation {
  id: string;
  version: number;
  secret: string;
  expiresAt: number;
}

export function shouldAttemptSilentPairing(
  relays: RelayConfig[],
  locationValue: Pick<Location, 'hash'>,
): boolean {
  if (relays.length > 0) return false;
  const params = new URLSearchParams(String(locationValue.hash || '').replace(/^#/, ''));
  return !params.get('setup') && !params.get('invite');
}

export async function fetchPairingOffer(fetchImpl: typeof fetch): Promise<PairingOffer | null> {
  try {
    const response = await fetchImpl('/api/admin/pairing-offer', {
      method: 'POST',
      headers: { 'X-Herdr-Admin': '1' },
      cache: 'no-store',
    });
    if (!response.ok) return null;
    const payload = (await response.json()) as PairingOffer;
    if (typeof payload?.pairing_required !== 'boolean') return null;
    return payload;
  } catch {
    return null;
  }
}

export function relayConfigFromOffer(
  offer: PairingOffer,
  locationValue: Pick<Location, 'protocol' | 'host'>,
): Omit<RelayConfig, 'id'> | null {
  if (!['http:', 'https:'].includes(locationValue.protocol)) return null;
  const label = (offer.label ?? '').trim().slice(0, 48) || 'This computer';
  return {
    label,
    url: `${locationValue.protocol === 'https:' ? 'wss:' : 'ws:'}//${locationValue.host}`,
    token: '',
  };
}

export function invitationFromOffer(offer: PairingOffer): SilentInvitation | null {
  if (!offer.pairing_required) return null;
  const expiresAt = new Date(offer.expires_at ?? '').getTime();
  if (!offer.invitation_id || !offer.secret || !offer.version || !Number.isFinite(expiresAt)) return null;
  return {
    id: offer.invitation_id,
    version: offer.version,
    secret: offer.secret,
    expiresAt,
  };
}
