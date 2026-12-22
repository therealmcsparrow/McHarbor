// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api, type PaginatedData } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';

export type ApprovalStatus = 'pending' | 'approved' | 'denied' | 'expired' | 'cancelled' | 'executing' | 'executed';

export type ApprovalDecision = {
  id: string;
  approverId: string;
  approverName: string;
  decision: 'approve' | 'deny';
  note: string;
  createdAt: string;
  /** The service principal that carried this decision for approverName; absent when they decided themselves. */
  via?: string;
  viaId?: string;
};

export type ApprovalRequest = {
  id: string;
  ruleId: string;
  category: string;
  requesterId: string;
  requesterName: string;
  environmentId: string | null;
  method: string;
  path: string;
  routePattern: string;
  resourceName: string;
  bodyRedacted: string;
  sourcePlugin?: string;
  sourceSubject?: string;
  status: ApprovalStatus;
  requiredApprovers: number;
  approvalsCount: number;
  approverPermission: string;
  expiresAt: string;
  decidedAt: string | null;
  executedAt: string | null;
  resultStatus: number | null;
  resultCode: string;
  createdAt: string;
  decisions: ApprovalDecision[];
  /** Who withdrew a cancelled request: the requester, or whoever's newer change replaced it. */
  cancelledBy?: string;
  cancelledByName?: string;
  /** Set on a call parked because its API-key caller could not step up; approving it needs the approver's own step-up for this scope. */
  stepUpScope?: string;
};

export type ApprovalRule = {
  id: string;
  category: string;
  environmentId: string | null;
  enabled: boolean;
  requiredApprovers: number;
  approverPermission: string;
  expiryMinutes: number;
  description: string;
  /** A service account may carry at most one approval per request. */
  oneVotePerServiceAccount: boolean;
  createdAt: string;
};

export type ApprovalRuleInput = {
  category: string;
  environmentId: string | null;
  enabled: boolean;
  requiredApprovers: number;
  approverPermission: string;
  expiryMinutes: number;
  description: string;
  oneVotePerServiceAccount: boolean;
};

export type ApprovalCategory = {
  key: string;
  routes: { method: string; pattern: string }[];
  permissions: string[];
};

export type ExecuteResult = {
  approval: ApprovalRequest;
  resultStatus: number;
};

export type ApprovalScope = 'all' | 'mine';

/** The approvals module's own settings, with the bounds the server enforces. */
export type ApprovalSettings = {
  stepUpParkExpiryMinutes: number;
  defaultMinutes: number;
  minMinutes: number;
  maxMinutes: number;
};

const KEY = ['approvals'] as const;

/** Matches `MethodSubject` in src/backend/modules/approvals/subject.go: a held subject, never a replayable route. */
export const SUBJECT_METHOD = 'SUBJECT';

/** The scope a secret subject decision steps up for, matching `SudoScopeSecretsReveal` in core/auth/sudo.go. */
export const SECRETS_STEP_UP_SCOPE = 'secrets.reveal';

/**
 * Whether deciding needs the approver's own step-up window: any decision on a secret subject, and
 * approving (not denying) a call parked because its API-key caller could not step up.
 */
export function needsStepUp(
  request: Pick<ApprovalRequest, 'method' | 'category' | 'stepUpScope'> | null,
  approve = true,
): boolean {
  if (request?.stepUpScope) return approve;
  return request?.method === SUBJECT_METHOD && request.category.startsWith('secret.');
}

/** The scope the approver steps up for before deciding request. */
export function stepUpScopeOf(request: Pick<ApprovalRequest, 'stepUpScope'> | null): string {
  return request?.stepUpScope || SECRETS_STEP_UP_SCOPE;
}

export function useApprovalRequests(scope: ApprovalScope, statusValue: string, enabled = true) {
  return useQuery({
    queryKey: [...KEY, 'requests', scope, statusValue],
    enabled,
    queryFn: () =>
      api
        .get<PaginatedData<ApprovalRequest>>(scope === 'mine' ? '/approvals/mine' : '/approvals', {
          ...(statusValue ? { status: statusValue } : {}),
          per_page: '100',
        })
        .then(assertSuccess)
        .then((page) => page.items ?? []),
  });
}

export function useApprovalRules(enabled = true) {
  return useQuery({
    queryKey: [...KEY, 'rules'],
    enabled,
    queryFn: () => api.get<ApprovalRule[]>('/approvals/rules').then(assertSuccess),
  });
}

export function useApprovalCategories(enabled = true) {
  return useQuery({
    queryKey: [...KEY, 'categories'],
    enabled,
    staleTime: 300_000,
    queryFn: () => api.get<ApprovalCategory[]>('/approvals/categories').then(assertSuccess),
  });
}

function useInvalidate() {
  const client = useQueryClient();
  return () => client.invalidateQueries({ queryKey: KEY });
}

export function useSaveApprovalRule() {
  const { t } = useTranslation('security');
  const invalidate = useInvalidate();
  return useMutation({
    mutationFn: ({ id, input }: { id?: string; input: ApprovalRuleInput }) =>
      (id
        ? api.put<ApprovalRule>(`/approvals/rules/${id}`, input)
        : api.post<ApprovalRule>('/approvals/rules', input)
      ).then(assertSuccess),
    meta: { success: () => t('governance.rules.saved') },
    onSuccess: invalidate,
  });
}

export function useDeleteApprovalRule() {
  const { t } = useTranslation('security');
  const invalidate = useInvalidate();
  return useMutation({
    mutationFn: (id: string) => api.del(`/approvals/rules/${id}`).then(assertSuccess),
    meta: { success: () => t('governance.rules.deleted') },
    onSuccess: invalidate,
  });
}

export function useApprovalSettings(enabled = true) {
  return useQuery({
    queryKey: [...KEY, 'settings'],
    enabled,
    queryFn: () => api.get<ApprovalSettings>('/approvals/settings').then(assertSuccess),
  });
}

export function useSaveApprovalSettings() {
  const { t } = useTranslation('security');
  const invalidate = useInvalidate();
  return useMutation({
    mutationFn: (input: { stepUpParkExpiryMinutes: number }) =>
      api.put<ApprovalSettings>('/approvals/settings', input).then(assertSuccess),
    meta: { success: () => t('governance.approvalSettings.saved') },
    onSuccess: invalidate,
  });
}

export function useDecideApproval() {
  const { t } = useTranslation('security');
  const invalidate = useInvalidate();
  return useMutation({
    // stepUp opens the approver's own sudo window for its scope first: deciding a secret request, or
    // approving a parked step-up call, needs one, and the proof is sent once and kept nowhere.
    mutationFn: async ({
      id,
      approve,
      note,
      stepUp,
    }: {
      id: string;
      approve: boolean;
      note: string;
      stepUp?: { scope: string; password?: string; totpCode?: string };
    }) => {
      if (stepUp) {
        assertSuccess(await api.post('/auth/sudo', stepUp));
      }
      return api.post<ApprovalRequest>(`/approvals/${id}/decide`, { approve, note }).then(assertSuccess);
    },
    meta: {
      success: (_data: unknown, vars: unknown) =>
        (vars as { approve: boolean }).approve ? t('governance.approvals.approved') : t('governance.approvals.denied'),
    },
    onSuccess: invalidate,
  });
}

export function useExecuteApproval() {
  const { t } = useTranslation('security');
  const invalidate = useInvalidate();
  return useMutation({
    mutationFn: (id: string) => api.post<ExecuteResult>(`/approvals/${id}/execute`).then(assertSuccess),
    meta: { success: () => t('governance.approvals.executed') },
    onSuccess: invalidate,
  });
}

export function useCancelApproval() {
  const { t } = useTranslation('security');
  const invalidate = useInvalidate();
  return useMutation({
    mutationFn: (id: string) => api.post<ApprovalRequest>(`/approvals/${id}/cancel`).then(assertSuccess),
    meta: { success: () => t('governance.approvals.cancelled') },
    onSuccess: invalidate,
  });
}
