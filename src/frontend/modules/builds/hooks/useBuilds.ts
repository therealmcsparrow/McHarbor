// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';

/** How a definition becomes an image; mirrors the Builder* constants in modules/builds/model.go. */
export type BuildBuilderKind = 'dockerfile' | 'railpack' | 'nixpacks';

/** Must stay in sync with `DefinitionInput` in modules/builds/model.go. */
export type BuildDefinitionInput = {
  name: string;
  repoUrl: string;
  ref: string;
  gitUsername: string;
  gitTokenRef: string;
  contextPath: string;
  dockerfilePath: string;
  builder: BuildBuilderKind;
  planNetwork: boolean;
  target: string;
  buildArgs: Record<string, string>;
  platforms: string[];
  tagTemplates: string[];
  repository: string;
  push: boolean;
  noCache: boolean;
  builderEnvironmentId: string;
  schedule: string;
  scheduleEnabled: boolean;
  redeployStacks: boolean;
};

export type BuildDefinition = BuildDefinitionInput & {
  id: string;
  webhookConfigured: boolean;
  lastRunAt?: string;
  lastStatus: string;
  createdBy: string;
  createdAt: string;
  updatedAt: string;
};

export type BuildRunStatus = 'queued' | 'running' | 'succeeded' | 'failed' | 'cancelled';

/** Mirrors `RedeployOutcome` in modules/builds/postbuild.go; a skip's reason is a stable key, a failure's is text. */
export type BuildRedeployOutcome = {
  environmentId: string;
  stack: string;
  status: 'redeployed' | 'skipped' | 'failed';
  reason?: string;
};

export type BuildRun = {
  id: string;
  definitionId: string;
  definitionName?: string;
  environmentId: string;
  status: BuildRunStatus;
  trigger: 'manual' | 'schedule' | 'webhook';
  ref: string;
  commitSha: string;
  imageRefs: string[];
  imageDigest: string;
  sbomId: string;
  sbomError: string;
  spdxSbomId?: string;
  spdxSbomError?: string;
  redeploys: BuildRedeployOutcome[] | null;
  error: string;
  cancelRequested: boolean;
  startedBy: string;
  startedAt?: string;
  finishedAt?: string;
  createdAt: string;
};

export type BuildRunLog = {
  runId: string;
  status: BuildRunStatus;
  offset: number;
  next: number;
  text: string;
  done: boolean;
};

/** Mirrors the `MultiPlatform*` constants in modules/builds/buildx.go. */
export type BuilderMultiPlatform = 'ready' | 'unsupported' | 'connection';

export type Builder = {
  id: string;
  environmentId: string;
  createdBy: string;
  createdAt: string;
  multiPlatform?: BuilderMultiPlatform;
};

export type BuildWebhookSecret = { definitionId: string; secret: string; path: string };

type Paginated<T> = { items: T[]; total: number; page: number; perPage: number; totalPages: number };

export const BUILDS_KEY = ['builds'] as const;
const BUILDERS_KEY = ['builds', 'builders'] as const;

// The builds.manage gate on POST /builds reads its scope from ?env=, so a save names the builder's
// environment. The create and update handlers also re-check the key against the body's environment.
const envQuery = (envId: string) => `?env=${encodeURIComponent(envId)}`;

export function useBuildDefinitions() {
  return useQuery({
    queryKey: [...BUILDS_KEY, 'list'],
    queryFn: () => api.get<BuildDefinition[]>('/builds').then(assertSuccess),
    refetchInterval: 15_000,
  });
}

export function useBuilders() {
  return useQuery({
    queryKey: BUILDERS_KEY,
    queryFn: () => api.get<Builder[]>('/builds/builders').then(assertSuccess),
  });
}

export function useBuildRuns(definitionId: string | null) {
  return useQuery({
    queryKey: [...BUILDS_KEY, 'runs', definitionId],
    queryFn: () =>
      api
        .get<Paginated<BuildRun>>(`/builds/${encodeURIComponent(definitionId ?? '')}/runs`, { perPage: '50' })
        .then(assertSuccess),
    enabled: definitionId !== null,
    // Polls only while a run is still moving, so an idle history costs nothing.
    refetchInterval: (query) =>
      query.state.data?.items.some((run) => run.status === 'queued' || run.status === 'running') ? 3000 : false,
  });
}

export function useBuildRunLog(runId: string | null) {
  return useQuery({
    queryKey: [...BUILDS_KEY, 'log', runId],
    queryFn: () => api.get<BuildRunLog>(`/builds/runs/${encodeURIComponent(runId ?? '')}/log`).then(assertSuccess),
    enabled: runId !== null,
    refetchInterval: (query) => (query.state.data?.done ? false : 2000),
  });
}

function useBuildMutation<TVariables, TData>(request: (variables: TVariables) => Promise<TData>, successKey?: string) {
  const { t } = useTranslation('images');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: request,
    meta: successKey ? { success: t(successKey) } : undefined,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: BUILDS_KEY });
    },
  });
}

export function useSaveBuildDefinition() {
  return useBuildMutation(
    ({ id, input }: { id: string | null; input: BuildDefinitionInput }) =>
      (id
        ? api.put<BuildDefinition>(`/builds/${encodeURIComponent(id)}${envQuery(input.builderEnvironmentId)}`, input)
        : api.post<BuildDefinition>(`/builds${envQuery(input.builderEnvironmentId)}`, input)
      ).then(assertSuccess),
    'builds.toast.saved',
  );
}

export function useDeleteBuildDefinition() {
  return useBuildMutation(
    (definition: Pick<BuildDefinition, 'id'>) =>
      api.del<BuildDefinition>(`/builds/${encodeURIComponent(definition.id)}`).then(assertSuccess),
    'builds.toast.deleted',
  );
}

export function useRunBuild() {
  return useBuildMutation(
    (id: string) => api.post<{ run: BuildRun }>(`/builds/${encodeURIComponent(id)}/run`, {}).then(assertSuccess),
    'builds.toast.started',
  );
}

export function useCancelBuildRun() {
  return useBuildMutation(
    (runId: string) => api.post<BuildRun>(`/builds/runs/${encodeURIComponent(runId)}/cancel`, {}).then(assertSuccess),
    'builds.toast.cancelled',
  );
}

export function useGenerateBuildWebhook() {
  return useBuildMutation((id: string) =>
    api.post<BuildWebhookSecret>(`/builds/${encodeURIComponent(id)}/webhook-secret`, {}).then(assertSuccess),
  );
}

export function useSetBuilder() {
  return useBuildMutation(
    ({ envId, flagged }: { envId: string; flagged: boolean }) =>
      (flagged
        ? api.put<Builder>(`/builds/builders/${encodeURIComponent(envId)}`, {})
        : api.del<unknown>(`/builds/builders/${encodeURIComponent(envId)}`)
      ).then(assertSuccess),
    'builds.toast.builderSaved',
  );
}

export function usePruneBuildCache() {
  return useBuildMutation(
    (envId: string) =>
      api
        .post<{ cachesDeleted: number; spaceReclaimed: number }>(
          `/builds/builders/${encodeURIComponent(envId)}/prune-cache`,
          {},
        )
        .then(assertSuccess),
    'builds.toast.pruned',
  );
}
