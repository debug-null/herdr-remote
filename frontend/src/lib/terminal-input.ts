import { t } from './i18n';
import { agentNeedsInspection, agentNeedsResponse } from './agents';
import type { Agent } from './types';

export function promptDispatchRestriction(agent: Agent, screenPicker = false): string {
  return agentNeedsResponse(agent) || agentNeedsInspection(agent) || screenPicker
    ? t('input.draft_only')
    : '';
}
