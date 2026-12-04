// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api, type ApiResponse } from '@core/api/client';
import { apiErrorOf, assertSuccess } from '@resources/utils/api-mutation';
import { filenameFromDisposition, saveBlob } from '@resources/utils/download';

const BASE = '/config-sync';

export type ConfigKind = {
  name: string;
  dir: string;
  exportOnly: boolean;
  viewPermission: string;
  managePermission?: string;
  deletePermission?: string;
};

export type ConfigStepAction = 'create' | 'change' | 'delete' | 'unmanaged' | 'invalid' | 'readonly';

export type ConfigFieldDiff = { path: string; before?: string; after?: string };

export type ConfigStep = {
  action: ConfigStepAction;
  kind: string;
  name: string;
  id?: string;
  environmentId?: string;
  diff?: ConfigFieldDiff[];
  reason?: string;
  field?: string;
  detail?: string;
  permission?: string;
  allowed: boolean;
  /** The step grants access someone lacks today; apply refuses it unless widening is accepted. */
  widens?: boolean;
  /** Keys the caller must also hold, so an import never hands out a permission its author lacks. */
  alsoRequires?: string[];
};

export type ConfigPlanSummary = {
  create: number;
  change: number;
  delete: number;
  unmanaged: number;
  invalid: number;
  readonly: number;
  unchanged: number;
  denied: number;
  widening?: number;
};

export type ConfigPlan = {
  fingerprint: string;
  prune: boolean;
  kinds: string[];
  steps: ConfigStep[];
  summary: ConfigPlanSummary;
  skippedKinds: { kind: string; permission: string }[];
  /** Findings that never block an apply, such as a secret reference nothing answers yet. */
  warnings?: { code: string; kind: string; name: string; field?: string; secret?: string }[];
};

/** The uploaded bundle; plan and apply send the same one, apply adds the fingerprint. */
export type ConfigBundle = { format: 'yaml' | 'zip'; content: string; prune: boolean };

export type ConfigApplyRequest = ConfigBundle & { fingerprint: string; acceptWidening?: boolean };

export type ConfigApplyResult = {
  fingerprint: string;
  applied: number;
  skipped: number;
  failed: number;
  results: (ConfigStep & { status: string; entityId?: string; error?: string })[];
};

export type ConfigRunStatus = 'success' | 'failed' | 'refused' | 'error';

export type ConfigRun = {
  id: string;
  startedAt: string;
  finishedAt: string;
  user: string;
  mode: 'plan' | 'apply';
  prune: boolean;
  created: number;
  changed: number;
  deleted: number;
  skipped: number;
  failed: number;
  status: ConfigRunStatus;
  error?: string;
};

export type ConfigRunPage = { items: ConfigRun[]; total: number };

/** useConfigRuns lists the recorded applies newest first; limit grows as the operator asks for more. */
export function useConfigRuns(limit: number) {
  return useQuery({
    queryKey: ['config-sync', 'runs', limit],
    queryFn: () => api.get<ConfigRunPage>(`${BASE}/runs?per_page=${limit}`).then(assertSuccess),
  });
}

export function useConfigKinds() {
  return useQuery({
    queryKey: ['config-sync', 'kinds'],
    queryFn: () => api.get<ConfigKind[]>(`${BASE}/kinds`).then(assertSuccess),
  });
}

export function useExportConfig() {
  const { t } = useTranslation('configsync');
  return useMutation({
    mutationFn: async ({ kinds, format }: { kinds: string[]; format: 'yaml' | 'zip' }) => {
      const params = new URLSearchParams({ format });
      for (const kind of kinds) params.append('kind', kind);
      const res = await api.download(`${BASE}/export?${params.toString()}`);
      if (!res.ok) {
        const body = (await res.json().catch(() => ({ success: false }))) as ApiResponse<unknown>;
        throw apiErrorOf(body, res.status);
      }
      const fallback = format === 'zip' ? 'mcharbor-config.zip' : 'mcharbor-config.yaml';
      saveBlob(await res.blob(), filenameFromDisposition(res.headers.get('content-disposition'), fallback));
    },
    meta: { error: t('export.failed') },
  });
}

export function usePlanConfig() {
  const { t } = useTranslation('configsync');
  return useMutation({
    mutationFn: (bundle: ConfigBundle) => api.post<ConfigPlan>(`${BASE}/plan`, bundle).then(assertSuccess),
    meta: { error: t('import.planFailed') },
  });
}

export function useApplyConfig() {
  const { t } = useTranslation('configsync');
  return useMutation({
    mutationFn: (request: ConfigApplyRequest) =>
      api.post<ConfigApplyResult>(`${BASE}/apply`, request).then(assertSuccess),
    meta: { error: t('apply.failed') },
  });
}

/** The kinds this build has labels for; a kind a newer server adds shows its own name. */
const LABELLED_KINDS = new Set(['UpdatePolicy', 'AlertRule', 'Stack', 'Role', 'Environment', 'Workflow', 'AbacPolicy']);

/** kindLabel returns the translated label of a kind, or its raw name when unlabelled. */
export function kindLabel(t: (key: string) => string, kind: string): string {
  return LABELLED_KINDS.has(kind) ? t(`kinds.${kind}`) : kind;
}

/** readBundle turns a chosen file into a request body: a zip travels as base64. */
export async function readBundle(file: File, prune: boolean): Promise<ConfigBundle> {
  if (file.name.toLowerCase().endsWith('.zip')) {
    const bytes = new Uint8Array(await file.arrayBuffer());
    let binary = '';
    // Spreading a whole zip into fromCharCode overflows the engine's argument limit, so 32 KiB at a time.
    for (let i = 0; i < bytes.length; i += 0x8000) {
      binary += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
    }
    return { format: 'zip', content: btoa(binary), prune };
  }
  return { format: 'yaml', content: await file.text(), prune };
}
