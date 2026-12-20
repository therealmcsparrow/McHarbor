// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { api, type PaginatedData } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';

export const LEAK_FINDINGS_KEY = 'leakscan-findings';
const LEAK_RUNS_KEY = 'leakscan-runs';
const LEAK_SETTINGS_KEY = 'leakscan-settings';
const LEAK_COVERAGE_KEY = 'leakscan-coverage';

export type LeakClass = 'leak' | 'delivered' | 'old_value';
export type LeakStatus = 'open' | 'acknowledged' | 'resolved';
export type LeakKind = 'stack_env' | 'compose' | 'container_env' | 'container_logs' | 'build_logs' | 'stored_logs';

export const LEAK_KINDS: LeakKind[] = [
  'stack_env',
  'compose',
  'container_env',
  'container_logs',
  'build_logs',
  'stored_logs',
];

export type LeakLocation = { field?: string; path?: string; line?: number; timestamp?: string; offset: number };

/** One place a vault value was seen. There is no text field: the server never stores or returns one. */
export type LeakFinding = {
  id: string;
  /** Empty for an external source's copy, which is named by its reference instead. */
  secretId: string;
  sourceId?: string;
  externalRef?: string;
  secretName: string;
  secretVersion: number;
  variant: string;
  kind: LeakKind;
  environmentId: string;
  resourceType: string;
  resourceId: string;
  resourceName: string;
  location: LeakLocation;
  class: LeakClass;
  status: LeakStatus;
  history: boolean;
  firstSeen: string;
  lastSeen: string;
  ackBy?: string;
  ackReason?: string;
  ackAt?: string;
};

export type LeakRun = {
  id: string;
  trigger: string;
  startedBy?: string;
  startedAt: string;
  finishedAt?: string;
  status: 'queued' | 'running' | 'done' | 'failed';
  bytesScanned: number;
  findingsNew: number;
  partial: boolean;
  remainder: string[];
  failed: string[];
};

export type LeakSourceSetting = { kind: LeakKind; environmentId?: string; enabled: boolean; maxBytes: number };

export type LeakKindInfo = { kind: LeakKind; registered: boolean; defaultEnabled: boolean; defaultOverAgents: boolean };

export type LeakSettings = {
  cron: string;
  nextRunAt: string;
  sources: LeakSourceSetting[];
  kinds: LeakKindInfo[];
  budget: number;
};

export type WeakSecret = { id: string; name: string; scope: string; environmentId?: string };

export type NotScannableRef = { source: string; ref: string; mode: string; environmentId?: string };

/** What the scan cannot see: weak values, values that did not open (retried), fetch-only references. */
export type LeakCoverage = { weak: WeakSecret[]; unopenable: WeakSecret[]; notScannable: NotScannableRef[] };

export type LeakFindingFilter = {
  status?: LeakStatus | '';
  secretId?: string;
  envId?: string | null;
  page?: number;
  perPage?: number;
};

/** One page of the findings the caller may see; the server drops what they may not, it never masks. */
export function useLeakFindings(filter: LeakFindingFilter, enabled = true) {
  return useQuery({
    queryKey: [
      LEAK_FINDINGS_KEY,
      filter.envId ?? '',
      filter.status ?? '',
      filter.secretId ?? '',
      filter.page ?? 1,
      filter.perPage ?? 25,
    ],
    placeholderData: (previous) => previous,
    queryFn: () => {
      const params: Record<string, string> = { page: String(filter.page ?? 1), per_page: String(filter.perPage ?? 25) };
      if (filter.envId) params.env = filter.envId;
      if (filter.status) params.status = filter.status;
      if (filter.secretId) params.secretId = filter.secretId;
      return api.get<PaginatedData<LeakFinding>>('/leakscan/findings', params).then((r) => assertSuccess(r));
    },
    enabled,
  });
}

export function useLeakRuns() {
  return useQuery({
    queryKey: [LEAK_RUNS_KEY],
    queryFn: () => api.get<LeakRun[]>('/leakscan/runs').then((r) => assertSuccess(r) ?? []),
  });
}

export function useLeakSettings() {
  return useQuery({
    queryKey: [LEAK_SETTINGS_KEY],
    queryFn: () => api.get<LeakSettings>('/leakscan/settings').then((r) => assertSuccess(r)),
  });
}

export function useLeakCoverage() {
  return useQuery({
    queryKey: [LEAK_COVERAGE_KEY],
    queryFn: () =>
      api.get<LeakCoverage>('/leakscan/coverage').then((r) => {
        const data = assertSuccess(r);
        return { weak: data?.weak ?? [], unopenable: data?.unopenable ?? [], notScannable: data?.notScannable ?? [] };
      }),
  });
}

export function useRunLeakScan() {
  const { t } = useTranslation('leakscan');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => api.post<{ runId: string; queued?: boolean }>('/leakscan/run', {}).then((r) => assertSuccess(r)),
    meta: { error: t('toast.runFailed') },
    onSuccess: (data) => {
      // On a node that does not run scans the run waits for the elected one, so say so.
      toast.success(data?.queued ? t('toast.runQueued') : t('toast.runStarted'));
      void queryClient.invalidateQueries({ queryKey: [LEAK_RUNS_KEY] });
    },
  });
}

export function useAcknowledgeFinding() {
  const { t } = useTranslation('leakscan');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id, reason }: { id: string; reason: string }) =>
      api.post(`/leakscan/findings/${encodeURIComponent(id)}/acknowledge`, { reason }).then((r) => assertSuccess(r)),
    meta: { error: t('toast.ackFailed'), inlineError: true },
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: [LEAK_FINDINGS_KEY] }),
  });
}

export function useSaveLeakSchedule() {
  const { t } = useTranslation('leakscan');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (cron: string) => api.put('/leakscan/schedule', { cron }).then((r) => assertSuccess(r)),
    meta: { success: t('toast.saved'), error: t('toast.saveFailed') },
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: [LEAK_SETTINGS_KEY] }),
  });
}

export function useSaveLeakSources() {
  const { t } = useTranslation('leakscan');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (sources: LeakSourceSetting[]) =>
      api.put('/leakscan/sources', { sources }).then((r) => assertSuccess(r)),
    meta: { success: t('toast.saved'), error: t('toast.saveFailed') },
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: [LEAK_SETTINGS_KEY] }),
  });
}

/** The reference a stack variable is rewritten to. */
export function secretReference(secretName: string) {
  return '${secret:' + secretName + '}';
}

/**
 * Rewrites one stack variable to a vault reference through the stack's own save path, so the
 * server's reference approval runs. The other variables are sent back as the server returned them:
 * masked values are folded onto what is stored, so nothing else changes.
 */
export function useReplaceLiteral() {
  const { t } = useTranslation('leakscan');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ finding }: { finding: LeakFinding | null }) => {
      if (!finding) throw new Error(t('toast.replaceFailed'));
      const field = finding.location.field ?? '';
      const stack = encodeURIComponent(finding.resourceName);
      const query = finding.environmentId ? `?env=${encodeURIComponent(finding.environmentId)}` : '';
      const current = assertSuccess(
        await api.get<Record<string, string>>(
          `/stacks/${stack}/env-vars`,
          finding.environmentId ? { env: finding.environmentId } : {},
        ),
      );
      const next = { ...current, [field]: secretReference(finding.secretName) };
      return assertSuccess(await api.put(`/stacks/${stack}/env-vars${query}`, next));
    },
    meta: { success: t('toast.replaced'), error: t('toast.replaceFailed'), inlineError: true },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: [LEAK_FINDINGS_KEY] });
      void queryClient.invalidateQueries({ queryKey: ['stack-env-vars'] });
    },
  });
}
