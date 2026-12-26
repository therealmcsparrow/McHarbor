// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api, envelopeStatus } from '@core/api/client';
import type { Allowance, AllowanceFigure } from '@resources/utils/allowance';
import { assertSuccess } from '@resources/utils/api-mutation';

/** `stack`, `container`, or a subject type a loaded plugin declares as an availability source. */
export type StatusItemKind = string;

/** Must stay in sync with `Source` in modules/statuspages/sources.go. */
export type StatusSourceKind = { kind: string; labelKey: string; labelNs: string; allowed: boolean };

/** Must stay in sync with `SourceSubject` in modules/statuspages/sources.go. */
export type StatusSourceSubject = { id: string; name: string };

/** Must stay in sync with `Item` in modules/statuspages/model.go. */
export type StatusPageItem = {
  id: string;
  kind: StatusItemKind;
  environmentId: string;
  ref: string;
  displayName: string;
};

export type HostnameStatus = 'pending' | 'active' | 'failed';

export type StatusPageItemInput = Omit<StatusPageItem, 'id'>;

/** Must stay in sync with `Page` in modules/statuspages/model.go. */
export type StatusPage = {
  id: string;
  slug: string;
  title: string;
  description: string;
  published: boolean;
  showIncidents: boolean;
  /** The SLA targets, and what is left of them, are on the public page. */
  showTargets: boolean;
  items: StatusPageItem[];
  customHostname: string;
  hostnameStatus: HostnameStatus | '';
  hostnameDetail: string;
  /** Items in environments the caller cannot view; the server keeps them on every update. */
  hiddenItems: number;
  createdBy: string;
  createdAt: string;
  updatedAt: string;
};

export type StatusPageInput = {
  slug: string;
  title: string;
  description: string;
  published: boolean;
  showIncidents: boolean;
  showTargets: boolean;
  items: StatusPageItemInput[];
};

export type PublicState = 'operational' | 'degraded' | 'outage' | 'unknown';

/** Minutes are null where only samples exist, as for a stack. */
export type PublicDay = {
  date: string;
  state: PublicState;
  uptimePercent: number | null;
  downMinutes: number | null;
  degradedMinutes: number | null;
};

export type PublicComponent = {
  name: string;
  state: PublicState;
  uptimePercent: number | null;
  days: PublicDay[];
  /** Null unless the operator shows targets on this page and the service has one. */
  sla: Record<AllowanceFigure, Allowance | null> | null;
};

/** Must stay in sync with `PublicPage` in modules/statuspages/model.go. */
export type PublicStatus = {
  title: string;
  description: string;
  state: PublicState;
  components: PublicComponent[];
  incidents: { component: string; resolved: boolean; startedAt: string; resolvedAt?: string }[];
  generatedAt: string;
};

export const STATUS_PAGES_KEY = ['status-pages'] as const;

export function useStatusPages() {
  return useQuery({
    queryKey: [...STATUS_PAGES_KEY, 'list'],
    queryFn: () => api.get<StatusPage[]>('/status-pages').then(assertSuccess),
  });
}

/** The plugin item kinds the caller may pick in an environment; empty while no history reader is installed. */
export function useStatusSourceKinds(envId: string) {
  return useQuery({
    queryKey: [...STATUS_PAGES_KEY, 'sources', envId],
    queryFn: () => api.get<StatusSourceKind[]>('/status-pages/sources', { env: envId }).then(assertSuccess),
    enabled: envId !== '',
  });
}

/** The services of one plugin kind in an environment, for the editor's picker. */
export function useStatusSourceSubjects(envId: string, kind: string, enabled: boolean) {
  return useQuery({
    queryKey: [...STATUS_PAGES_KEY, 'sources', envId, kind, 'subjects'],
    queryFn: () =>
      api
        .get<StatusSourceSubject[]>(`/status-pages/sources/${encodeURIComponent(kind)}/subjects`, { env: envId })
        .then(assertSuccess),
    enabled: enabled && envId !== '' && kind !== '',
  });
}

export function useStatusPagePreview(id: string | null) {
  return useQuery({
    queryKey: [...STATUS_PAGES_KEY, 'preview', id],
    queryFn: () => api.get<PublicStatus>(`/status-pages/${encodeURIComponent(id ?? '')}/preview`).then(assertSuccess),
    enabled: id !== null,
  });
}

/** Thrown for the one 404 the public route gives, whether the page is unknown or unpublished. */
export class StatusPageNotFoundError extends Error {}

/** Anonymous read:the route needs no session, so a 404 is an ordinary answer, not a login redirect. */
export function usePublicStatus(slug: string) {
  return useQuery({
    queryKey: ['public-status', slug],
    queryFn: async () => {
      const res = await api.get<PublicStatus>(`/public/status/${encodeURIComponent(slug)}`);
      if (!res.success && envelopeStatus(res) === 404) throw new StatusPageNotFoundError();
      return assertSuccess(res);
    },
    refetchInterval: 60_000,
    retry: false,
  });
}

/** Whether any installed plugin can publish a hostname; the field is disabled without one. */
export function useHostnameSupport() {
  return useQuery({
    queryKey: [...STATUS_PAGES_KEY, 'hostname-support'],
    queryFn: () => api.get<{ available: boolean }>('/status-pages/hostname-support').then(assertSuccess),
  });
}

export type DnsCheckStatus = 'resolved' | 'unresolved' | 'private' | 'unknown';
export type DnsCheck = { hostname: string; status: DnsCheckStatus; addresses: string[]; pointsHere: boolean };

/** Resolves a hostname on the server (DNS only) so a wrong record is visible before saving; runs only once a host is set. */
export function useHostnameDnsCheck(hostname: string | null) {
  return useQuery({
    queryKey: [...STATUS_PAGES_KEY, 'hostname-check', hostname],
    queryFn: () =>
      api
        .get<DnsCheck>(`/status-pages/hostname-check?hostname=${encodeURIComponent(hostname ?? '')}`)
        .then(assertSuccess),
    enabled: hostname !== null && hostname !== '',
    staleTime: 0,
    gcTime: 0,
  });
}

/** Re-reads the provisioning state from the provider while the dialog is open. */
export function useStatusPageHostname(id: string | null, enabled: boolean) {
  return useQuery({
    queryKey: [...STATUS_PAGES_KEY, 'hostname', id],
    queryFn: () => api.get<StatusPage>(`/status-pages/${encodeURIComponent(id ?? '')}/hostname`).then(assertSuccess),
    enabled: enabled && id !== null,
    refetchInterval: 15_000,
  });
}

function useStatusPageMutation<TVariables, TData>(
  request: (variables: TVariables) => Promise<TData>,
  successKey: string,
) {
  const { t } = useTranslation('statuspages');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: request,
    meta: { success: t(successKey) },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: STATUS_PAGES_KEY });
    },
  });
}

export function useSaveStatusPage() {
  return useStatusPageMutation(
    ({ id, input }: { id: string | null; input: StatusPageInput }) =>
      (id
        ? api.put<StatusPage>(`/status-pages/${encodeURIComponent(id)}`, input)
        : api.post<StatusPage>('/status-pages', input)
      ).then(assertSuccess),
    'toast.saved',
  );
}

export function useSetStatusPageHostname() {
  return useStatusPageMutation(
    ({ id, hostname }: { id: string; hostname: string }) =>
      api.put<StatusPage>(`/status-pages/${encodeURIComponent(id)}/hostname`, { hostname }).then(assertSuccess),
    'toast.hostnameSet',
  );
}

export function useClearStatusPageHostname() {
  return useStatusPageMutation(
    ({ id }: { id: string }) =>
      api.del<StatusPage>(`/status-pages/${encodeURIComponent(id)}/hostname`).then(assertSuccess),
    'toast.hostnameCleared',
  );
}

export function useDeleteStatusPage() {
  return useStatusPageMutation(
    (page: Pick<StatusPage, 'id'>) =>
      api.del<StatusPage>(`/status-pages/${encodeURIComponent(page.id)}`).then(assertSuccess),
    'toast.deleted',
  );
}

export function usePublishStatusPage() {
  const { t } = useTranslation('statuspages');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id, published }: { id: string; published: boolean }) =>
      api.post<StatusPage>(`/status-pages/${encodeURIComponent(id)}/publish`, { published }).then(assertSuccess),
    meta: {
      success: (data: unknown) => ((data as StatusPage).published ? t('toast.published') : t('toast.unpublished')),
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: STATUS_PAGES_KEY });
    },
  });
}
