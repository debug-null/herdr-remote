import { t } from './i18n';
import { pathBase } from './paths';

export const launchAbandoned = () => t('launch.abandoned');
export const launchConfirmed = () => t('launch.confirmed');
export const launchError = (error: Error) => t('launch.error', { message: error.message });
export const launchWorkspaceSuffix = () => t('launch.workspace_suffix');
export const launchDirectoryUnavailable = () => t('launch.directory_unavailable');
export const launchTaskHint = () => t('launch.task_hint');

export function validAgentName(value: unknown): boolean {
  return /^[a-z][a-z0-9_-]{0,31}$/.test(String(value || ''));
}

export function launchNamePart(value: unknown, fallback: string): string {
  const normalized = String(value || '').normalize('NFKD').replace(/[\u0300-\u036f]/g, '').toLowerCase();
  const cleaned = normalized.replace(/[^a-z0-9_-]+/g, '-').replace(/^[-_]+|[-_]+$/g, '');
  if (!cleaned) return fallback;
  return /^[a-z]/.test(cleaned) ? cleaned : `${fallback}-${cleaned}`;
}

export function suggestedLaunchName(cwd: string, profileId: string): string {
  const directory = launchNamePart(pathBase(String(cwd || '')), 'project');
  const agent = launchNamePart(profileId, 'agent');
  const suffix = `-${agent.slice(0, 12)}`;
  return `${directory.slice(0, Math.max(1, 32 - suffix.length))}${suffix}`;
}
