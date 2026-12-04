// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';

export type ExplainTarget = {
  kind: 'container';
  envId: string;
  id: string;
  /** The failure text the user is looking at; it joins the evidence. */
  error?: string;
};

export type ExplainEvidence = { id: string; label: string; text: string; cited: boolean };
export type ExplainSuggestion = { action: string; label: string; permission: string };
export type ExplainResult = {
  summary: string;
  evidence: ExplainEvidence[];
  suggestions: ExplainSuggestion[];
  incidentId?: string;
};

function envQuery(envId: string): string {
  return envId ? `?env=${encodeURIComponent(envId)}` : '';
}

/**
 * Whether the server has an AI provider configured. Explain is hidden entirely when it does not, so
 * a failed status read is treated as unavailable rather than offering a button that cannot work.
 */
export function useAIExplainAvailable(): boolean {
  const { data } = useQuery({
    queryKey: ['ai-explain', 'status'],
    queryFn: () => api.get<{ available: boolean }>('/ai/explain/status').then(assertSuccess),
    staleTime: 60_000,
    retry: false,
  });
  return data?.available === true;
}

export function useAIExplain() {
  const { t } = useTranslation('common');
  return useMutation({
    mutationFn: (target: ExplainTarget) =>
      api
        .post<ExplainResult>(`/ai/explain${envQuery(target.envId)}`, {
          kind: target.kind,
          id: target.id,
          error: target.error,
        })
        .then(assertSuccess),
    meta: { error: t('explain.failed') },
  });
}

/** Runs one suggested container action through the normal, permission-gated container route. */
export function useExplainAction(target: ExplainTarget) {
  const { t } = useTranslation('common');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (action: string) =>
      api.post(`/containers/${encodeURIComponent(target.id)}/${action}${envQuery(target.envId)}`).then(assertSuccess),
    meta: { success: t('explain.actionDone'), error: t('explain.actionFailed') },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['containers'] });
      void queryClient.invalidateQueries({ queryKey: ['container'] });
    },
  });
}
