// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';
import type { ConfigApplyResult, ConfigPlan, ConfigPlanSummary } from './useConfigSync';

const BASE = '/config-sync/git-source';

export type ConfigGitMode = 'propose' | 'apply';

export type ConfigGitStatus = 'unchanged' | 'proposed' | 'applied' | 'needs_review' | 'refused' | 'failed';

export type ConfigGitSourceInput = {
  repoId: string;
  branch: string;
  path: string;
  mode: ConfigGitMode;
  prune: boolean;
  enabled: boolean;
  intervalMinutes: number;
};

export type ConfigGitSource = ConfigGitSourceInput & {
  ownerUserId: string;
  ownerName: string;
  lastCheckedAt?: string;
  lastCommit?: string;
  lastStatus?: ConfigGitStatus | '';
  lastError?: string;
  pendingCommit?: string;
  pendingFingerprint?: string;
  pendingSummary?: ConfigPlanSummary;
  appliedCommit?: string;
  updatedAt?: string;
};

export type ConfigGitPlan = { commit: string; plan: ConfigPlan };

export type ConfigGitApplyRequest = { commit: string; fingerprint: string; acceptWidening?: boolean };

export type ConfigGitApplyResult = { commit: string; result: ConfigApplyResult };

const KEY = ['config-sync', 'git-source'];

export function useConfigGitSource() {
  return useQuery({
    queryKey: KEY,
    queryFn: () =>
      api
        .get<{ source: ConfigGitSource | null }>(BASE)
        .then(assertSuccess)
        .then((d) => d.source),
  });
}

export function useSaveConfigGitSource() {
  const { t } = useTranslation('configsync');
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: ConfigGitSourceInput) =>
      api
        .put<{ source: ConfigGitSource | null }>(BASE, input)
        .then(assertSuccess)
        .then((d) => d.source),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
    meta: { error: t('git.saveFailed') },
  });
}

export function useRemoveConfigGitSource() {
  const { t } = useTranslation('configsync');
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api.del<{ source: null }>(BASE).then(assertSuccess),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
    meta: { error: t('git.removeFailed') },
  });
}

/** usePlanGitConfig plans the branch head, or a named commit such as the stored proposal. */
export function usePlanGitConfig() {
  const { t } = useTranslation('configsync');
  return useMutation({
    mutationFn: (commit: string) => api.post<ConfigGitPlan>(`${BASE}/plan`, { commit }).then(assertSuccess),
    meta: { error: t('git.planFailed') },
  });
}

export function useApplyGitConfig() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (request: ConfigGitApplyRequest) =>
      api.post<ConfigGitApplyResult>(`${BASE}/apply`, request).then(assertSuccess),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: KEY });
      void qc.invalidateQueries({ queryKey: ['config-sync', 'runs'] });
    },
  });
}
