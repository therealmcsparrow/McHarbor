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

const KEY = ['approvals'] as const;

/** Matches `MethodSubject` in src/backend/modules/approvals/subject.go: a held subject, never a replayable route. */
export const SUBJECT_METHOD = 'SUBJECT';

/** Subject categories whose decision needs the approver's own step-up window (a secret disclosure or policy). */
export function needsStepUp(request: Pick<ApprovalRequest, 'method' | 'category'> | null): boolean {
  return request?.method === SUBJECT_METHOD && request.category.startsWith('secret.');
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

export function useDecideApproval() {
  const { t } = useTranslation('security');
  const invalidate = useInvalidate();
  return useMutation({
    // stepUp opens the approver's own sudo window first: deciding a secret request needs one, and
    // the proof is sent once and kept nowhere.
    mutationFn: async ({
      id,
      approve,
      note,
      stepUp,
    }: {
      id: string;
      approve: boolean;
      note: string;
      stepUp?: { password?: string; totpCode?: string };
    }) => {
      if (stepUp) {
        assertSuccess(await api.post('/auth/sudo', { scope: 'secrets.reveal', ...stepUp }));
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
