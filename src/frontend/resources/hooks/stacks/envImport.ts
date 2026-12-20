// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQueryClient } from '@tanstack/react-query';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';
import { useEnvironmentStore } from '@resources/stores/environment';

export type EnvImportMode = 'merge' | 'replace';
export type EnvImportStatus = 'new' | 'changed' | 'unchanged';

export type EnvImportRow = {
  key: string;
  line: number;
  status: EnvImportStatus;
  secret: boolean;
  /** True when the server withheld the value; it is never returned for a credential-looking row. */
  masked: boolean;
  value: string;
  suggestedName: string;
  /** The value already holds a ${secret:NAME} reference. */
  reference: boolean;
  empty: boolean;
  vaultExists: boolean;
  vaultExistsLinkable: boolean;
};

export type EnvImportIssue = { line: number; code: string; key?: string };

export type EnvImportPreview = {
  rows: EnvImportRow[];
  warnings: EnvImportIssue[];
  errors: EnvImportIssue[];
  /** Every finding counted; the lists above hold the first 100 of each. */
  errorsTotal: number;
  warningsTotal: number;
  removed: string[];
  vaultAllowed: boolean;
};

export type EnvImportVaultRow = { key: string; name: string; link: boolean; acceptDifferent?: boolean };

export type EnvImportRequest = {
  text: string;
  mode: EnvImportMode;
  vaultScope: 'stack' | 'environment';
  vault: EnvImportVaultRow[];
};

export type EnvImportResult = {
  mode: EnvImportMode;
  added: number;
  changed: number;
  unchanged: number;
  removed: number;
  vaulted: string[];
  linked: string[];
};

function envQuery(envId: string | null): string {
  return envId ? `?env=${envId}` : '';
}

/** Parses .env text on the server and returns each row against the stack; nothing is stored. */
export function useEnvImportPreview(stackName: string) {
  const envId = useEnvironmentStore((s) => s.currentId);
  return useMutation({
    mutationFn: (text: string) =>
      api
        .post<EnvImportPreview>(`/stacks/${stackName}/env-vars/import/preview${envQuery(envId)}`, { text })
        .then(assertSuccess),
  });
}

/** Applies the import; vault rows are created server-side and removed again if the save fails. */
export function useEnvImportApply(stackName: string) {
  const queryClient = useQueryClient();
  const envId = useEnvironmentStore((s) => s.currentId);
  return useMutation({
    mutationFn: (request: EnvImportRequest) =>
      api.post<EnvImportResult>(`/stacks/${stackName}/env-vars/import${envQuery(envId)}`, request).then(assertSuccess),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['stack-env-vars'] });
      void queryClient.invalidateQueries({ queryKey: ['stacks'] });
      void queryClient.invalidateQueries({ queryKey: ['secrets'] });
    },
  });
}
