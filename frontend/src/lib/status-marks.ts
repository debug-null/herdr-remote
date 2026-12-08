import type { RelayConnectionView } from './types';
import { t } from './i18n';

export type StatusAppearance = {
  shape: 'square' | 'triangle' | 'chevron' | 'check' | 'ring' | 'dash';
  tone: 'danger' | 'warning' | 'success' | 'muted';
};

export const connectionMarks = {
  connected: { shape: 'check', tone: 'success' },
  loading: { shape: 'chevron', tone: 'warning' },
  degraded: { shape: 'triangle', tone: 'warning' },
  disconnected: { shape: 'square', tone: 'danger' },
} as const satisfies Record<string, StatusAppearance>;

export function relayStatusMark(connection?: RelayConnectionView | null) {
  if (connection?.status === 'connecting') {
    return { ...connectionMarks.loading, label: t('conn.connecting') };
  }
  if (connection?.status !== 'connected') {
    return { ...connectionMarks.disconnected, label: t('conn.disconnected') };
  }
  if (connection.inventory.state === 'starting') {
    return { ...connectionMarks.loading, label: t('conn.inventory_loading') };
  }
  if (connection.inventory.state === 'error') {
    return { ...connectionMarks.degraded, label: t('conn.inventory_unavailable') };
  }
  return { ...connectionMarks.connected, label: t('conn.connected') };
}
