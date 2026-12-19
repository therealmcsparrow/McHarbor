// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useEffect } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';

export type MigrationStatus = 'planned' | 'running' | 'paused' | 'done' | 'rolled_back' | 'failed' | 'cancelled';
export type MigrationMode = 'per_stack' | 'window';

export type Finding = { code: string; severity: 'blocking' | 'warning'; subject?: string; detail?: string };
export type PlanVolume = { name: string; files: number; bytes: number };
export type PlanFolder = {
  path: string;
  stacks: string[];
  dataRoot: boolean;
  selected: boolean;
  refused: boolean;
  files: number;
  bytes: number;
};
export type PlanStack = {
  id: string;
  name: string;
  group: string;
  volumes: PlanVolume[];
  folders: string[];
  ports: string[];
  services: number;
  running: boolean;
  bytes: number;
  files: number;
  downtimeSeconds: number;
  blocked: boolean;
};
export type PlanContainer = {
  id: string;
  name: string;
  image: string;
  volumes: PlanVolume[];
  bytes: number;
  blocked: boolean;
};
export type PlanSecret = {
  id: string;
  name: string;
  action: 'copy' | 'exists' | 'moves_with_stack' | 'global';
  stacks: string[];
};
export type NotMoved = { kind: string; name: string; reason: string };

export type Plan = {
  sourceEnv: string;
  targetEnv: string;
  sourceName: string;
  targetName: string;
  mode: MigrationMode;
  route: string;
  copyAvailable: boolean;
  stacks: PlanStack[];
  containers: PlanContainer[];
  secrets: PlanSecret[];
  folders: PlanFolder[];
  notMoved: NotMoved[];
  findings: Finding[];
  totalBytes: number;
  throughputBps: number;
};

export type VolumeCheck = {
  name: string;
  srcFiles: number;
  dstFiles: number;
  srcBytes: number;
  dstBytes: number;
  checksum?: boolean;
  ok: boolean;
};

export type MigrationItem = {
  id: string;
  kind: 'stack' | 'container' | 'secret';
  ref: string;
  groupKey: string;
  status: string;
  bytesTotal: number;
  bytesDone: number;
  srcFiles: number;
  dstFiles: number;
  verify: {
    volumes?: VolumeCheck[];
    servicesOk?: boolean;
    portsOk?: boolean;
    detail?: string;
    commitError?: string;
    sourceRemoved?: boolean;
  };
  error?: string;
};

export type Migration = {
  id: string;
  sourceEnv: string;
  targetEnv: string;
  mode: MigrationMode;
  status: MigrationStatus;
  autoRollback: boolean;
  deepVerify: boolean;
  plan: Plan;
  createdAt: string;
  startedAt?: string;
  finishedAt?: string;
  committedContainers?: string;
  committedVolumes?: string;
  lastError?: string;
  items: MigrationItem[];
};

export type PlanInput = {
  sourceEnv: string;
  targetEnv: string;
  mode: MigrationMode;
  folders: string[];
  autoRollback: boolean;
  deepVerify: boolean;
};

const listKey = (envId: string) => ['envmigrate', 'list', envId] as const;
const migrationKey = (id: string) => ['envmigrate', id] as const;

export const ACTIVE: MigrationStatus[] = ['running'];

/** stuckItems are the stacks and containers that ended rolled back or failed; they block retiring. */
export function stuckItems(m: Pick<Migration, 'items'>): MigrationItem[] {
  return m.items.filter((i) => i.kind !== 'secret' && (i.status === 'rolled_back' || i.status === 'failed'));
}

/** blockingFindings is what stops the start: the server refuses a plan that has blockers. */
export function blockingFindings(plan: Plan): Finding[] {
  return plan.findings.filter((f) => f.severity === 'blocking');
}

export function useMigrations(envId: string) {
  return useQuery({
    queryKey: listKey(envId),
    queryFn: () => api.get<Migration[]>(`/envmigrate?env=${encodeURIComponent(envId)}`).then(assertSuccess),
    enabled: envId !== '',
  });
}

export function useMigration(id: string) {
  return useQuery({
    queryKey: migrationKey(id),
    queryFn: () => api.get<Migration>(`/envmigrate/${encodeURIComponent(id)}`).then(assertSuccess),
    enabled: id !== '',
    refetchInterval: (query) => (query.state.data?.status === 'running' ? 5000 : false),
  });
}

/** useMigrationEvents re-reads the migration on every progress event the run streams. */
export function useMigrationEvents(id: string, enabled: boolean) {
  const queryClient = useQueryClient();
  useEffect(() => {
    if (!enabled || id === '') return undefined;
    const source = new EventSource(`/api/envmigrate/${encodeURIComponent(id)}/events`);
    source.onmessage = () => void queryClient.invalidateQueries({ queryKey: migrationKey(id) });
    return () => source.close();
  }, [enabled, id, queryClient]);
}

export function usePlanMigration() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: PlanInput) => api.post<Migration>('/envmigrate/plan', input).then(assertSuccess),
    onSuccess: (m) => void queryClient.invalidateQueries({ queryKey: listKey(m.sourceEnv) }),
  });
}

function useStep<TVars>(id: string, path: (vars: TVars) => string, body: (vars: TVars) => unknown) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (vars: TVars) => api.post<unknown>(path(vars), body(vars)).then(assertSuccess),
    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: migrationKey(id) });
      void queryClient.invalidateQueries({ queryKey: ['envmigrate', 'list'] });
    },
  });
}

const base = (id: string) => `/envmigrate/${encodeURIComponent(id)}`;

export function useStartMigration(id: string) {
  return useStep<void>(
    id,
    () => `${base(id)}/start`,
    () => ({}),
  );
}

export function usePauseMigration(id: string) {
  return useStep<void>(
    id,
    () => `${base(id)}/pause`,
    () => ({}),
  );
}

export function useResumeMigration(id: string) {
  return useStep<void>(
    id,
    () => `${base(id)}/resume`,
    () => ({}),
  );
}

export function useCancelMigration(id: string) {
  return useStep<void>(
    id,
    () => `${base(id)}/cancel`,
    () => ({ confirm: true }),
  );
}

export function useRollbackItem(id: string) {
  return useStep<{ itemId: string }>(
    id,
    ({ itemId }) => `${base(id)}/items/${encodeURIComponent(itemId)}/rollback`,
    () => ({ confirm: true }),
  );
}

export function useCommitContainers(id: string) {
  return useStep<void>(
    id,
    () => `${base(id)}/commit/containers`,
    () => ({ confirm: true }),
  );
}

export function useCommitVolumes(id: string) {
  return useStep<{ confirmName: string }>(
    id,
    () => `${base(id)}/commit/volumes`,
    (v) => ({ confirmName: v.confirmName }),
  );
}

export type RetireInput = { backup: boolean; passphrase: string };

/**
 * useRetireSource takes the offered instance backup (when asked) and then folds the old environment
 * into the new one through the existing environment merge, so the new environment's id survives.
 */
export function useRetireSource(migration: Pick<Migration, 'id' | 'sourceEnv' | 'targetEnv'>) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ backup, passphrase }: RetireInput) => {
      // The server re-checks that nothing of a moved workload still runs, or failed to move, on the old host.
      await api.post<unknown>(`${base(migration.id)}/retire-check`, {}).then(assertSuccess);
      if (backup) {
        await api.post<unknown>(`${base(migration.id)}/backup`, { passphrase }).then(assertSuccess);
      }
      return api
        .post<unknown>(`/environments/${encodeURIComponent(migration.targetEnv)}/merge`, {
          sourceId: migration.sourceEnv,
        })
        .then(assertSuccess);
    },
    onSettled: () => void queryClient.invalidateQueries({ queryKey: ['environments'] }),
  });
}

/** formatBytes renders a byte count in binary units for the plan and the progress rows. */
export function formatBytes(n: number): string {
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB'];
  let v = n;
  let i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return i === 0 ? `${n} B` : `${v.toFixed(1)} ${units[i]}`;
}

/** formatSeconds renders an estimated downtime as minutes and seconds. */
export function formatSeconds(s: number): string {
  if (s <= 0) return '–';
  const m = Math.floor(s / 60);
  return m > 0 ? `${m}m ${s % 60}s` : `${s}s`;
}
