// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';

export type DigestSeverity = 'critical' | 'high' | 'medium' | 'low';

export type DigestResult = {
  sent: number;
  vulnerabilities: number;
  new: number;
  failed?: string[];
  error?: string;
  skipped?: string;
  /** When the attempt ran; lastRunAt moves only when a channel received the digest. */
  at?: string;
};

export type ScanDigest = {
  id: string;
  name: string;
  enabled: boolean;
  /** Empty means every environment. */
  environments: string[];
  channels: string[];
  severityFloor: DigestSeverity;
  includeNew: boolean;
  fixableOnly: boolean;
  includeTotals: boolean;
  includeTopImages: boolean;
  topN: number;
  sendWhenEmpty: boolean;
  cron: string;
  lastRunAt: string;
  lastResult: DigestResult | null;
  nextRunAt: string;
  createdAt: string;
  updatedAt: string;
};

export type ScanDigestInput = Omit<
  ScanDigest,
  'id' | 'lastRunAt' | 'lastResult' | 'nextRunAt' | 'createdAt' | 'updatedAt'
>;

/** A channel as the digest picker sees it: no config, only what is needed to choose it. */
export type DigestChannel = { id: string; name: string; type: string };

export const DIGEST_SEVERITIES: readonly DigestSeverity[] = ['critical', 'high', 'medium', 'low'];

export function emptyDigestInput(): ScanDigestInput {
  return {
    name: '',
    enabled: true,
    environments: [],
    channels: [],
    severityFloor: 'high',
    includeNew: true,
    fixableOnly: false,
    includeTotals: true,
    includeTopImages: true,
    topN: 10,
    sendWhenEmpty: false,
    cron: '0 8 * * 1',
  };
}

export function digestInputOf(digest: ScanDigest): ScanDigestInput {
  return {
    name: digest.name,
    enabled: digest.enabled,
    environments: digest.environments,
    channels: digest.channels,
    severityFloor: digest.severityFloor,
    includeNew: digest.includeNew,
    fixableOnly: digest.fixableOnly,
    includeTotals: digest.includeTotals,
    includeTopImages: digest.includeTopImages,
    topN: digest.topN,
    sendWhenEmpty: digest.sendWhenEmpty,
    cron: digest.cron,
  };
}

const DIGESTS_KEY = ['scan-digests'] as const;

export function useScanDigests() {
  return useQuery({
    queryKey: DIGESTS_KEY,
    queryFn: () => api.get<ScanDigest[]>('/scans/digests').then(assertSuccess),
    refetchInterval: 30_000,
  });
}

/** The enabled channels a digest can be sent to, from the digest's own route so the manage key is enough. */
export function useDigestChannels() {
  return useQuery({
    queryKey: ['scan-digests', 'channels'],
    queryFn: () => api.get<DigestChannel[]>('/scans/digests/channels').then(assertSuccess),
  });
}

export function useSaveScanDigest() {
  const queryClient = useQueryClient();
  const { t } = useTranslation('security');
  return useMutation({
    mutationFn: ({ id, input }: { id: string | null; input: ScanDigestInput }) =>
      (id
        ? api.put<ScanDigest>(`/scans/digests/${encodeURIComponent(id)}`, input)
        : api.post<ScanDigest>('/scans/digests', input)
      ).then(assertSuccess),
    meta: { success: t('scanDigests.toast.saved') },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: DIGESTS_KEY });
    },
  });
}

export function useDeleteScanDigest() {
  const queryClient = useQueryClient();
  const { t } = useTranslation('security');
  return useMutation({
    mutationFn: ({ id }: { id: string }) => api.del(`/scans/digests/${encodeURIComponent(id)}`).then(assertSuccess),
    meta: { success: t('scanDigests.toast.deleted') },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: DIGESTS_KEY });
    },
  });
}
