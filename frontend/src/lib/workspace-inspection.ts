import { t } from './i18n';
import { CommandError } from './command-error';
import type { FileTarget } from './file-links';
import { relayStore } from './store';
import type { Agent, WorkspaceFile, WorkspaceGitDiff, WorkspaceGitStatus, WorkspaceTree } from './types';

export type WorkspaceFileTarget = FileTarget & Pick<Agent, 'pane_id' | 'cwd'>;

function workspaceInspectionAvailable(agent: Agent): void {
  const connection = relayStore.connection(agent.relay_id);
  if (!connection?.capabilities.includes('workspace_inspection')) {
    throw new CommandError(t('workspace.no_inspection_support'));
  }
  if (!String(agent.cwd || '').trim()) {
    throw new CommandError(t('workspace.no_path'));
  }
}

export async function loadWorkspaceTree(agent: Agent): Promise<WorkspaceTree> {
  workspaceInspectionAvailable(agent);
  const result = await relayStore.sendToAgent(agent, { type: 'workspace_tree' }, 20_000);
  const data = result.data as unknown as WorkspaceTree;
  if (!data || typeof data.root !== 'string' || !Array.isArray(data.entries)) {
    throw new CommandError(t('workspace.invalid_tree'));
  }
  return data;
}

export async function loadWorkspaceFile(agent: Agent, path: string): Promise<WorkspaceFile> {
  workspaceInspectionAvailable(agent);
  const result = await relayStore.sendToAgent(agent, { type: 'workspace_file', path }, 20_000);
  const data = result.data as unknown as WorkspaceFile;
  if (!data || data.path !== path || (data.kind === 'text'
    ? typeof data.text !== 'string' && !(data.text === undefined && data.size === 0)
    : data.kind !== 'image')) {
    throw new CommandError(t('workspace.invalid_preview'));
  }
  return data;
}

export async function loadWorkspaceGitStatus(agent: Agent): Promise<WorkspaceGitStatus> {
  workspaceInspectionAvailable(agent);
  const result = await relayStore.sendToAgent(agent, { type: 'workspace_git_status' }, 20_000);
  const data = result.data as unknown as WorkspaceGitStatus;
  if (!data || typeof data.available !== 'boolean' || !Array.isArray(data.files)) {
    throw new CommandError(t('workspace.invalid_git_status'));
  }
  return data;
}

export async function loadWorkspaceGitDiff(agent: Agent, path: string): Promise<WorkspaceGitDiff> {
  workspaceInspectionAvailable(agent);
  const result = await relayStore.sendToAgent(agent, { type: 'workspace_git_diff', path }, 20_000);
  const data = result.data as unknown as WorkspaceGitDiff;
  if (!data || data.path !== path || typeof data.diff !== 'string') {
    throw new CommandError(t('workspace.invalid_git_diff'));
  }
  return data;
}
