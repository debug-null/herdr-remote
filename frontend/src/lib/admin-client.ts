import { base64UrlDecode, base64UrlEncode } from './base64url';
import { BrowserDeviceCredentialStore, type RelayDeviceCredential } from './device-auth';
import { loadRelayConfigs } from './config';

/**
 * Client for the relay's admin console API.
 *
 * Two ways to be allowed in:
 *
 * - A browser on this computer reaches the relay over loopback. The relay
 *   recognises that on its own and no token is needed.
 * - A browser on a phone reaches the relay through a tunnel. The relay then
 *   wants proof that this browser paired with a controller device, so the
 *   credential secret is used to derive a scoped admin token. The derivation
 *   is domain separated from the end-to-end encryption secret, so holding the
 *   admin token never reveals the encryption key, and revoking the device
 *   credential invalidates the token immediately.
 */

/**
 * Domain separation label. It is a public constant, not a secret: the
 * credential secret stays the key, and this label keeps the admin token
 * derived from it distinct from every end-to-end encryption tag.
 */
export const ADMIN_TOKEN_LABEL = 'herdr-admin-v1';

export type AdminTransportKind = 'temporary' | 'stable' | 'community' | 'tailscale-on' | 'tailscale-off';

export interface AdminTransportOption {
  kind: AdminTransportKind;
  active: boolean;
  available: boolean;
  hint: string;
}

export interface AdminStatus {
  version?: string;
  revision?: string;
  instance?: string;
  backend?: string;
  readiness?: string;
  devices_paired?: number;
  transport_hint?: string;
  public_url?: string;
  transport?: {
    current?: AdminTransportKind | 'none';
    options?: AdminTransportOption[];
    blocked_reason?: string;
  };
  service?: {
    installed?: boolean;
    running?: boolean;
    label?: string;
  };
  tunnel?: {
    temporary?: boolean;
    public_url?: string;
  };
  components?: Record<string, boolean>;
}

export interface AdminDevice {
  credential_id: string;
  device_id: string;
  name: string;
  role: 'controller' | 'reader';
  paired_at?: string;
  last_seen_at?: string;
  current?: boolean;
}

export interface AdminActionResult {
  ok: boolean;
  message?: string;
  current?: string;
  running?: boolean;
}

export interface AdminPairingLink {
  link: string;
  host?: string;
  expires_in_minutes?: number;
}

export class AdminError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.name = 'AdminError';
    this.status = status;
    this.code = code;
  }
}

/** The paired credential for the relay this page is talking to, if any. */
export function currentCredential(): RelayDeviceCredential | null {
  const store = new BrowserDeviceCredentialStore(localStorage);
  const relays = loadRelayConfigs();
  const host = location.host;
  let fallback: RelayDeviceCredential | null = null;
  for (const relay of relays) {
    const entry = store.get(relay.id, false);
    if (!entry || entry.kind !== 'credential') continue;
    if (relay.url.includes(host)) return entry;
    if (!fallback) fallback = entry;
  }
  return fallback;
}

/**
 * Derives the admin bearer token for a paired credential.
 *
 * The credential secret stays the key; the label keeps this derivation
 * distinct from every end-to-end encryption tag made with the same secret.
 */
export async function deriveAdminToken(
  credentialId: string,
  version: number,
  secretBase64Url: string,
): Promise<string> {
  const message = `${ADMIN_TOKEN_LABEL}|${credentialId}|${version}`;
  const key = await crypto.subtle.importKey(
    'raw',
    base64UrlDecode(secretBase64Url),
    { name: 'HMAC', hash: 'SHA-256' },
    false,
    ['sign'],
  );
  const mac = await crypto.subtle.sign('HMAC', key, new TextEncoder().encode(message));
  return `${credentialId}.${version}.${base64UrlEncode(mac)}`;
}

/** The bearer token for this browser, or null when it has no credential. */
export async function adminToken(): Promise<string | null> {
  const credential = currentCredential();
  if (!credential) return null;
  try {
    return await deriveAdminToken(credential.id, credential.version, credential.secret);
  } catch {
    return null;
  }
}

export async function adminFetch<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  headers.set('X-Herdr-Admin', '1');
  const token = await adminToken();
  if (token) headers.set('Authorization', `Bearer ${token}`);
  const response = await fetch(path, { ...init, headers, cache: 'no-store' });
  const payload = await response.json().catch(() => null);
  if (!response.ok) {
    const code = typeof payload?.error === 'string' ? payload.error : `http_${response.status}`;
    const message = typeof payload?.message === 'string' ? payload.message : code;
    throw new AdminError(response.status, code, message);
  }
  return payload as T;
}

export async function loadAdminStatus(): Promise<AdminStatus> {
  return adminFetch<AdminStatus>('/api/admin/status');
}

export async function loadAdminDevices(): Promise<AdminDevice[]> {
  const payload = await adminFetch<{ devices?: AdminDevice[] }>('/api/admin/devices');
  return payload?.devices ?? [];
}

export async function switchTransport(kind: AdminTransportKind): Promise<AdminActionResult> {
  return adminFetch<AdminActionResult>('/api/admin/transport', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ kind }),
  });
}

export async function controlService(action: 'start' | 'stop' | 'restart'): Promise<AdminActionResult> {
  return adminFetch<AdminActionResult>('/api/admin/service', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ action }),
  });
}

export async function createPairingLink(host?: string): Promise<AdminPairingLink> {
  return adminFetch<AdminPairingLink>('/api/admin/pairing-link', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(host ? { host } : {}),
  });
}
