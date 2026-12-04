// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';

/** Must match `MCPSettings` in modules/ai_assistant/mcp_handler.go. */
export type McpSettings = { enabled: boolean };

/** The fields of `Action` (modules/ai_assistant/actions.go) the approval list shows. */
export type McpAction = {
  id: string;
  tool: string;
  argsJson?: string;
  planJson?: string;
  status: string;
  executedAt: string;
  error?: string;
};

const mcpKeys = {
  settings: ['ai', 'mcp', 'settings'] as const,
  actions: ['ai', 'mcp', 'actions'] as const,
};

export function useMcpSettings() {
  return useQuery({
    queryKey: mcpKeys.settings,
    queryFn: () => api.get<McpSettings>('/ai-assistant/mcp/settings').then(assertSuccess),
  });
}

export function useSetMcpEnabled() {
  const queryClient = useQueryClient();
  const { t } = useTranslation('settings');
  return useMutation({
    mutationFn: (enabled: boolean) =>
      api.put<McpSettings>('/ai-assistant/mcp/settings', { enabled }).then(assertSuccess),
    meta: { error: t('mcp.saveFailed') },
    onSuccess: (data) => queryClient.setQueryData(mcpKeys.settings, data),
  });
}

export function useMcpActions(enabled: boolean) {
  return useQuery({
    queryKey: mcpKeys.actions,
    queryFn: () => api.get<McpAction[]>('/mcp/actions').then(assertSuccess),
    enabled,
    // An agent's request should reach the operator without a reload.
    refetchInterval: 15_000,
  });
}

export function useDecideMcpAction(decision: 'approve' | 'deny') {
  const queryClient = useQueryClient();
  const { t } = useTranslation('settings');
  return useMutation({
    mutationFn: (id: string) => api.post<McpAction>(`/mcp/actions/${id}/${decision}`, {}).then(assertSuccess),
    meta:
      decision === 'approve'
        ? { success: t('mcp.approved'), error: t('mcp.approveFailed') }
        : { success: t('mcp.denied'), error: t('mcp.denyFailed') },
    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: mcpKeys.actions });
    },
  });
}
