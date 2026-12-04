// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { useEnvironmentStore } from '@resources/stores/environment';
import { assertSuccess } from '@resources/utils/api-mutation';

/** Mirrors `composegen.Note`; `code` is one of the closed set translated under composeConvert.notes. */
export type ComposeNote = {
  code: string;
  severity: 'info' | 'warning';
  service?: string;
  detail?: string;
};

/** Mirrors `composeconvert.Preview`; the variables arrive as names only, never values. */
export type ComposePreview = {
  yaml: string;
  services: string[];
  variableNames: string[];
  secretFileMode: boolean;
  notes: ComposeNote[];
  containerNames: Record<string, string>;
};

export type AdoptStackVariables = {
  containerIds: string[];
  stackName: string;
  dryRun: boolean;
};

/** Mirrors `composeconvert.AdoptResult`. */
export type AdoptStackResult = {
  stackName: string;
  dryRun: boolean;
  services: string[];
  notes: ComposeNote[];
  leftovers: string[];
};

const scopeQuery = (envId: string | null | undefined) => (envId ? `?env=${envId}` : '');

/** The preview is a POST because the container list can be long, but it changes nothing. */
export function useComposePreview(containerIds: string[], enabled: boolean) {
  const envId = useEnvironmentStore((s) => s.currentId);
  return useQuery({
    queryKey: ['compose-convert', 'preview', envId, containerIds],
    queryFn: () =>
      api.post<ComposePreview>(`/compose-convert/preview${scopeQuery(envId)}`, { containerIds }).then(assertSuccess),
    enabled: enabled && containerIds.length > 0,
    staleTime: 0,
    gcTime: 0,
    retry: false,
  });
}

export function useAdoptAsStack() {
  const queryClient = useQueryClient();
  const envId = useEnvironmentStore((s) => s.currentId);
  const { t } = useTranslation('containers');
  return useMutation({
    mutationFn: (vars: AdoptStackVariables) =>
      api.post<AdoptStackResult>(`/compose-convert/adopt${scopeQuery(envId)}`, vars).then(assertSuccess),
    meta: {
      error: t('composeConvert.toast.failed'),
      success: (data: unknown) => {
        const result = data as AdoptStackResult;
        if (result.dryRun) return t('composeConvert.toast.saved', { name: result.stackName });
        if (result.leftovers.length > 0) {
          return t('composeConvert.toast.adoptedLeftovers', {
            name: result.stackName,
            count: result.leftovers.length,
            names: result.leftovers.join(', '),
          });
        }
        return t('composeConvert.toast.adopted', { name: result.stackName });
      },
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['containers'] });
      void queryClient.invalidateQueries({ queryKey: ['container'] });
      void queryClient.invalidateQueries({ queryKey: ['stacks'] });
    },
  });
}
