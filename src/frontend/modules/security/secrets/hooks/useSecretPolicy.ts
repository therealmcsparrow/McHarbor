// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api, type PaginatedData } from '@core/api/client';
import { PERM } from '@core/auth/permissionKeys';
import { SECRETS_QUERY_KEY } from '@resources/hooks/useSecretsList';
import { assertSuccess } from '@resources/utils/api-mutation';
import type {
  RevealRequestResult,
  SecretPolicy,
  SecretPolicyResult,
  SecretPolicySpec,
} from '@core/types/secrets';
import type { ApprovalRequest } from '../../hooks/useApprovals';

/** The reveal gate's keys: a reveal request needs the same authority as the reveal itself. */
export const REVEAL_KEYS = [PERM.SECRETS_REVEAL, PERM.SECRETS_MANAGE_GLOBAL];

/** How long after the last approval the requester may reveal (core/secrets approvalRedeemWindow). */
export const REVEAL_REDEEM_WINDOW_MS = 15 * 60 * 1000;

const POLICY_KEY = [SECRETS_QUERY_KEY, 'policy'] as const;
const REQUESTS_KEY = ['approvals', 'secret-reveal'] as const;

export function useSecretPolicy(id: string | null) {
  return useQuery({
    queryKey: [...POLICY_KEY, id],
    queryFn: () => api.get<SecretPolicy>(`/secrets/${id}/policy`).then(assertSuccess),
    enabled: Boolean(id),
  });
}

export function useUpdateSecretPolicy() {
  const { t } = useTranslation('secrets');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id, spec }: { id: string; spec: SecretPolicySpec }) =>
      api.put<SecretPolicyResult>(`/secrets/${id}/policy`, spec).then(assertSuccess),
    meta: {
      success: (data: unknown) =>
        (data as SecretPolicyResult).applied ? t('policy.toast.saved') : t('policy.toast.held'),
      inlineError: true,
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: [SECRETS_QUERY_KEY] });
    },
  });
}

export function useApplySecretPolicy() {
  const { t } = useTranslation('secrets');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id, approvalId }: { id: string; approvalId: string }) =>
      api.post<SecretPolicy>(`/secrets/${id}/policy/apply`, { approvalId }).then(assertSuccess),
    meta: { success: t('policy.toast.applied'), inlineError: true },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: [SECRETS_QUERY_KEY] });
    },
  });
}

/** The caller's newest open reveal request for secretId, polled while the dialog is open. */
export function useMyRevealRequest(secretId: string | null) {
  return useQuery({
    queryKey: [...REQUESTS_KEY, secretId],
    enabled: Boolean(secretId),
    refetchInterval: 10_000,
    queryFn: () =>
      api
        .get<PaginatedData<ApprovalRequest>>('/approvals/mine', { per_page: '100' })
        .then(assertSuccess)
        .then((page) => {
          const path = `subject:secret.reveal/${secretId}`;
          const live = (page.items ?? []).filter(
            (r) => r.path === path && (r.status === 'pending' || r.status === 'approved'),
          );
          return live[0] ?? null;
        }),
  });
}

export function useRequestReveal() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id, reason }: { id: string; reason: string }) =>
      api.post<RevealRequestResult>(`/secrets/${id}/reveal-requests`, { reason }).then(assertSuccess),
    meta: { inlineError: true },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: REQUESTS_KEY });
    },
  });
}

export function useCancelRevealRequest() {
  const { t } = useTranslation('secrets');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id, approvalId }: { id: string; approvalId: string }) =>
      api.del<RevealRequestResult>(`/secrets/${id}/reveal-requests/${approvalId}`).then(assertSuccess),
    meta: { success: t('policy.request.cancelled'), inlineError: true },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: REQUESTS_KEY });
    },
  });
}
