// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api } from '@core/api/client';
import { postFormWithProgress } from '@resources/hooks/containerBackups/uploadWithProgress';
import type { EnvImportRow } from '@resources/hooks/useStacks';
import { assertSuccess } from '@resources/utils/api-mutation';

export type SourceKind = 'dockge' | 'arcane' | 'portainer' | 'portainer-backup';
export type Severity = 'info' | 'warning' | 'blocking';
export type ItemState = 'ready' | 'warning' | 'blocked' | 'skipped' | 'applied' | 'failed';
export type MountChoice = 'keep' | 'copy' | 'fresh';

export type Finding = { code: string; severity: Severity; service?: string; detail?: string };

export type ImportSession = {
  id: string;
  sourceKind: SourceKind;
  sourceLabel: string;
  sourceEnvironmentId?: string;
  version: string;
  warnings: Finding[] | null;
  toolRunning: boolean;
  endpoints: { id: string; name: string }[];
  status: 'staged' | 'applied' | 'discarded' | 'expired';
  expiresAt: string;
  createdAt: string;
  itemCount: number;
};

export type BindMount = {
  id: string;
  service: string;
  source: string;
  target: string;
  hostPath?: string;
  sizeKiB: number;
  inUse: number;
  choice: MountChoice;
  keepAllowed: boolean;
  copyAllowed: boolean;
  copyBlocked?: string;
};

/** A loaded plugin that can record a Swarm or Kubernetes stack, found through the stack-import capability. */
export type ImportProvider = {
  plugin: string;
  labelKey: string;
  labelNs: string;
  /** The key the plugin's import route enforces, and whether the caller holds it at the item's target. */
  permission: string;
  allowed: boolean;
  /** A Kubernetes provider records the stack for a cluster picked from its own targets route. */
  needsTarget: boolean;
  targetsPath?: string;
  targetsPermission?: string;
};

export type ImportItem = {
  id: string;
  kind: 'stack' | 'registry';
  name: string;
  sourceRef: string;
  portainerEndpoint?: string;
  targetEnvironmentId: string;
  decision: 'pending' | 'approved' | 'skipped' | 'applied';
  state: ItemState;
  findings: Finding[];
  meta: {
    stackType: 'compose' | 'swarm' | 'kubernetes';
    skipReason?: string;
    originalDir?: string;
    git?: { url: string; branch: string; path: string; commit?: string; hasCredentials: boolean; username?: string };
    registry?: { url: string; username: string; needsPassword: boolean };
    mounts: BindMount[];
    overrideNames?: string[];
    namespace?: string;
  };
  choices: {
    vault: { key: string; name: string; link: boolean }[] | null;
    mounts: Record<string, MountChoice> | null;
    gitMode: 'plain' | 'gitops';
    provider?: string;
    cluster?: string;
    namespace?: string;
  };
  providers: ImportProvider[];
  compose?: string;
  overrides?: { name: string; content: string }[];
  env: (EnvImportRow & { shared: boolean })[];
  vaultAllowed: boolean;
  resultStack?: string;
  resultSecrets: string[];
  lastError?: string;
  lastErrorMessage?: string;
  lastErrorDetail?: string;
  hasPassword: boolean;
  gitOpsAvailable: boolean;
};

export type ImportDetail = ImportSession & { items: ImportItem[] };

export type ItemUpdate = Partial<{
  decision: 'approved' | 'skipped';
  targetEnvironmentId: string;
  name: string;
  vault: { key: string; name: string; link: boolean }[];
  mounts: Record<string, MountChoice>;
  gitMode: 'plain' | 'gitops';
  registryPassword: string;
  gitPassword: string;
  provider: string;
  cluster: string;
  namespace: string;
}>;

export type ApplyResult = {
  results: {
    itemId: string;
    name: string;
    kind: string;
    ok: boolean;
    code?: string;
    message?: string;
    detail?: string;
    stack?: string;
    secrets: string[];
    gitRepo?: string;
    provider?: string;
  }[];
};

export type Detection = {
  found: boolean;
  container?: string;
  image?: string;
  version?: string;
  running: boolean;
  roots: string[];
  depth: number;
  unsupported?: string;
};

export type ScanInput =
  | { kind: 'dockge' | 'arcane'; envId: string; roots?: string[]; depth?: number; hostFolder?: boolean }
  | { kind: 'portainer'; url: string; token: string; caPem?: string }
  | { kind: 'portainer-backup'; file: File; password: string; secretKey: string };

const sessionsKey = ['imports'] as const;
const sessionKey = (id: string) => ['imports', id] as const;

/** A session is pinned to the environment it was read from; every call on it names that environment. */
export function envQuery(envId: string | undefined): string {
  return envId ? `?env=${encodeURIComponent(envId)}` : '';
}

/** The review page's address for a session, carrying its environment. */
export function sessionPath(session: Pick<ImportSession, 'id' | 'sourceEnvironmentId'>): string {
  return `/stacks/import/${session.id}${envQuery(session.sourceEnvironmentId)}`;
}

export function useImportSessions(envId: string) {
  return useQuery({
    queryKey: [...sessionsKey, 'list', envId],
    queryFn: () => api.get<ImportSession[]>(`/imports${envQuery(envId)}`).then(assertSuccess),
  });
}

export function useImportSession(id: string, envId: string) {
  return useQuery({
    queryKey: sessionKey(id),
    queryFn: () => api.get<ImportDetail>(`/imports/${id}${envQuery(envId)}`).then(assertSuccess),
    enabled: id !== '',
  });
}

export function useDetectTool(kind: 'dockge' | 'arcane', envId: string, enabled: boolean) {
  return useQuery({
    queryKey: ['imports', 'detect', kind, envId],
    queryFn: () => api.get<Detection>(`/imports/detect/${kind}?env=${encodeURIComponent(envId)}`).then(assertSuccess),
    enabled: enabled && envId !== '',
    retry: false,
  });
}

/** Runs one scan; the token, password and secret key leave the browser once and are not kept. */
export function useScan() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (input: ScanInput): Promise<ImportSession> => {
      if (input.kind === 'portainer-backup') {
        const form = new FormData();
        if (input.password) form.append('password', input.password);
        if (input.secretKey) form.append('secretKey', input.secretKey);
        form.append('file', input.file, input.file.name);
        return postFormWithProgress<ImportSession>('/api/imports/scan/portainer-backup', form);
      }
      if (input.kind === 'portainer') {
        return api
          .post<ImportSession>('/imports/scan/portainer', { url: input.url, token: input.token, caPem: input.caPem })
          .then(assertSuccess);
      }
      return api
        .post<ImportSession>(`/imports/scan/${input.kind}?env=${encodeURIComponent(input.envId)}`, {
          roots: input.roots,
          depth: input.depth,
          hostFolder: input.hostFolder,
        })
        .then(assertSuccess);
    },
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: sessionsKey }),
  });
}

export function useUpdateItem(sessionId: string, envId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ itemId, update }: { itemId: string; update: ItemUpdate }) =>
      api
        .put<{ updated: boolean }>(`/imports/${sessionId}/items/${itemId}${envQuery(envId)}`, update)
        .then(assertSuccess),
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: sessionKey(sessionId) }),
  });
}

export function useApplyImport(sessionId: string, envId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (items: string[]) =>
      api.post<ApplyResult>(`/imports/${sessionId}/apply${envQuery(envId)}`, { items }).then(assertSuccess),
    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: sessionKey(sessionId) });
      void queryClient.invalidateQueries({ queryKey: sessionsKey });
      void queryClient.invalidateQueries({ queryKey: ['stacks'] });
    },
  });
}

export function useDiscardImport(envId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (sessionId: string) => api.del<unknown>(`/imports/${sessionId}${envQuery(envId)}`).then(assertSuccess),
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: sessionsKey }),
  });
}

/** Deploys an imported stack through the stack's own deploy route, with its own gate and audit. */
export function useDeployImported() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (stacks: { name: string; envId: string }[]) => {
      for (const s of stacks) {
        await api
          .post<unknown>(`/stacks/${encodeURIComponent(s.name)}/up?env=${encodeURIComponent(s.envId)}`)
          .then(assertSuccess);
      }
    },
    onSettled: () => void queryClient.invalidateQueries({ queryKey: ['stacks'] }),
  });
}
/** One target a stack-import provider offers, such as a Kubernetes cluster. */
export type ImportTarget = { id: string; name: string };

/**
 * The targets a provider lists (its declared targets route, read from the registry, never named
 * here), at the item's target environment, through the provider's own gate.
 */
export function useProviderTargets(path: string | undefined, envId: string, enabled: boolean) {
  return useQuery({
    queryKey: ['imports', 'targets', path, envId],
    queryFn: () =>
      api
        .get<ImportTarget[]>((path ?? '').replace(/^\/api(?=\/)/, ''), envId ? { env: envId } : undefined)
        .then((r) => assertSuccess(r) ?? []),
    enabled: enabled && Boolean(path),
    retry: false,
  });
}
