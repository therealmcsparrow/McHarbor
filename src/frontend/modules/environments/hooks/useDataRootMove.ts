// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useEffect, useState } from 'react';
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api, envelopeStatus } from '@core/api/client';
import { PERM } from '@core/auth/permissionKeys';
import { usePermission } from '@core/auth/usePermission';
import { dataRootQueryKey } from '@resources/hooks/useDataRoot';
import { assertSuccess } from '@resources/utils/api-mutation';
import type { DataRootCheck } from './useDataRootSettings';

/** Must equal dataroot.SudoScopeMove in core/contracts/dataroot, which the moves route checks. */
export const DATA_ROOT_MOVE_SCOPE = 'data_root.move';

/** The plan items arrive with null lists when empty, as every Go slice does. */
export type MovePlanItem = {
  kind: string;
  ref: string;
  name: string;
  oldPath: string;
  newPath: string;
  bytes: number;
  allocBytes: number;
  entries: number;
  downtimeSeconds: number;
  warnings: DataRootCheck[] | null;
  skipped: string[] | null;
  movable: boolean;
  /** Why a workload cannot move, as a code (compose_project, target_exists, an agent code, ...); set only when `movable` is false. */
  notMovable?: string;
  /** The single folder under the root the workload owns. */
  folder: string;
  paths: string[] | null;
  targetExists: boolean;
  /** Whether the server counted it in `requiredBytes`; the sheet still starts with nothing ticked. */
  ticked: boolean;
  hasBackupPlan: boolean;
  /** A plugin that moves its own data: no folder is measured and the plugin reports its progress. */
  delegate?: boolean;
  /** A plugin workload's kind label, resolved in the plugin's own i18n namespace. */
  labelNs?: string;
  labelKey?: string;
};

/** A plugin participant the plan could not list; its workloads are left out and the rest of the plan stands. */
export type UnavailableParticipant = {
  kind: string;
  /** participant_forbidden or participant_unavailable; any other code reads as unavailable. */
  reason: string;
  labelNs?: string;
  labelKey?: string;
};

export type MovePlanVolume = { name: string; workload?: string };

export type MovePlanAllocation = {
  name: string;
  kind: string;
  ref: string;
  path: string;
  released: boolean;
};

/** Mirrors the POST /api/data-root/{envId}/move-plan body. */
export type MovePlan = {
  environmentId: string;
  fromRoot: string;
  toRoot: string;
  freeBytes: number;
  requiredBytes: number;
  spaceOk: boolean;
  downtimeSeconds: number;
  sameFs: boolean;
  fsType: string;
  throughputBps: number;
  warnings: DataRootCheck[] | null;
  items: MovePlanItem[] | null;
  volumes: MovePlanVolume[] | null;
  allocations: MovePlanAllocation[] | null;
  unavailable?: UnavailableParticipant[] | null;
};

export type MoveSelection = { kind: string; ref: string };

export type StartMoveInput = {
  toRoot: string;
  items: MoveSelection[];
  graceHours?: number;
  password?: string;
  totpCode?: string;
};

export type StartedMove = { id: string };

/** Measures what moving the existing workloads to `toRoot` would take; read-only, so never cached. */
export function useMovePlan(envId: string, toRoot: string, enabled: boolean) {
  return useQuery({
    queryKey: [...dataRootQueryKey(envId), 'move-plan', toRoot] as const,
    queryFn: () => api.post<MovePlan>(`/data-root/${envId}/move-plan`, { toRoot }).then(assertSuccess),
    enabled: enabled && envId !== '' && toRoot !== '',
    retry: false,
    gcTime: 0,
    staleTime: 0,
  });
}

/**
 * Starts the move. It opens the step-up window for the move scope and then posts the move in one
 * mutation, so a failed password and a refused move both reach the dialog as one message and a
 * double click cannot start two.
 */
export function useStartMove(envId: string) {
  const { t } = useTranslation('environments');
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: async ({ password, totpCode, ...body }: StartMoveInput) => {
      assertSuccess(
        await api.post('/auth/sudo', {
          scope: DATA_ROOT_MOVE_SCOPE,
          password: password || undefined,
          totpCode: totpCode || undefined,
        }),
      );
      return assertSuccess(await api.post<StartedMove>(`/data-root/${envId}/moves`, body));
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: dataRootQueryKey(envId) });
    },
    meta: { success: t('dataRoot.move.startedToast'), error: t('dataRoot.move.startFailed') },
  });
}

/** Mirrors one item of GET /api/data-root/{envId}/moves; times are RFC 3339 and empty or absent when unset. */
export type DataRootMoveItem = {
  id: string;
  moveId: string;
  seq?: number;
  kind: string;
  ref: string;
  name: string;
  oldPath: string;
  newPath: string;
  bytes: number;
  phase: string;
  healthUntil?: string;
  deleteAfter?: string;
  hasBackupPlan?: boolean;
  backupRunId?: string;
  manifestSha256?: string;
  errorCode?: string;
  /** The server's translation of `errorCode`; the row text. */
  errorMessage?: string;
  /** The redacted cause; shown behind a status error, never inline. */
  errorDetail?: string;
  /** Files the copy took a file capability or a setuid/setgid bit from; the server sends an empty list when none. */
  stripped?: string[];
  /** What else the copy warned about, as check codes. */
  copyWarnings?: DataRootCheck[];
  /** What a delegate plugin last reported for its own item; absent for every other item. */
  delegate?: DelegateStatus;
  /** A plugin item's kind label, in the plugin's own namespace. */
  labelNs?: string;
  labelKey?: string;
  updatedAt?: string;
};

export type DelegateStatus = { state: string; message?: string; progress?: number };

export type DataRootMove = {
  id: string;
  environmentId: string;
  fromRoot: string;
  toRoot: string;
  state: string;
  graceHours: number;
  requestedBy?: string;
  createdAt: string;
  updatedAt?: string;
  finishedAt?: string;
  /** requester_inactive while the move waits because its requester is gone; pausedMessage is the server's translation. */
  pausedReason?: string;
  pausedMessage?: string;
  items: DataRootMoveItem[] | null;
};

const ACTIVE_STATES = new Set(['running', 'waiting']);
const SETTLED_PHASES = new Set(['healthy', 'grace', 'done', 'rolled_back', 'kept', 'failed']);

export const MOVE_POLL_MS = 3000;

/** Moves and old copies are served only to a global environments.manage grant, so the views ask for it before querying. */
export function useCanViewMoves(): boolean {
  return usePermission(PERM.ENVIRONMENTS_MANAGE);
}

const isActive = (move: DataRootMove) =>
  ACTIVE_STATES.has(move.state) || (move.items ?? []).some((item) => !SETTLED_PHASES.has(item.phase));

export const movesQueryKey = (envId: string) => [...dataRootQueryKey(envId), 'moves'] as const;

/**
 * Lists the environment's moves, newest first. It polls only while a move is still working,
 * because the agent drives the phases and nothing pushes them to the browser.
 */
export function useDataRootMoves(envId: string, enabled = true) {
  return useQuery({
    queryKey: movesQueryKey(envId),
    queryFn: () =>
      api
        .get<DataRootMove[]>(`/data-root/${envId}/moves`, { per_page: '20' })
        .then(assertSuccess)
        .then((moves) => [...(moves ?? [])].sort((a, b) => b.createdAt.localeCompare(a.createdAt))),
    enabled: enabled && envId !== '',
    refetchInterval: (query) => (query.state.data?.some(isActive) ? MOVE_POLL_MS : false),
  });
}

export const OLD_COPIES_PAGE_SIZE = 20;

export const oldCopiesQueryKey = (envId: string) => [...dataRootQueryKey(envId), 'old-copies'] as const;

/**
 * Lists every item that still holds an old copy, newest first, a page at a time. The server does
 * not send a total through the client, so a full page means there may be another. It polls while
 * a delete is running, because that runs in the background after the 202.
 */
export function useOldCopies(envId: string, enabled = true) {
  return useInfiniteQuery({
    queryKey: oldCopiesQueryKey(envId),
    initialPageParam: 1,
    queryFn: ({ pageParam }) =>
      api
        .get<DataRootMoveItem[]>(`/data-root/${envId}/old-copies`, {
          page: String(pageParam),
          per_page: String(OLD_COPIES_PAGE_SIZE),
        })
        .then(assertSuccess)
        .then((items) => items ?? []),
    getNextPageParam: (last, pages) => (last.length >= OLD_COPIES_PAGE_SIZE ? pages.length + 1 : undefined),
    enabled: enabled && envId !== '',
    refetchInterval: (query) =>
      query.state.data?.pages.some((page) => page.some((item) => item.phase === 'deleting')) ? MOVE_POLL_MS : false,
  });
}

export type MoveItemRef = { moveId: string; itemId: string };

export type DeleteCopyInput = MoveItemRef & { password?: string; totpCode?: string };

/** Cancels the pending delete of an old copy; it stays on disk until someone deletes it. */
export function useKeepCopy(envId: string) {
  const { t } = useTranslation('environments');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ moveId, itemId }: MoveItemRef) =>
      assertSuccess(await api.post(`/data-root/${envId}/moves/${moveId}/items/${itemId}/keep`, {})),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: dataRootQueryKey(envId) }),
    meta: { success: t('dataRoot.cleanup.keptToast'), error: t('dataRoot.cleanup.keepFailed') },
  });
}

/** Starts deleting an old copy now (the server answers 202 and works in the background), opening the step-up window first so a wrong password and a refusal reach the dialog alike. */
export function useDeleteCopyNow(envId: string) {
  const { t } = useTranslation('environments');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ moveId, itemId, password, totpCode }: DeleteCopyInput) => {
      assertSuccess(
        await api.post('/auth/sudo', {
          scope: DATA_ROOT_MOVE_SCOPE,
          password: password || undefined,
          totpCode: totpCode || undefined,
        }),
      );
      const res = await api.post<DataRootMoveItem>(
        `/data-root/${envId}/moves/${moveId}/items/${itemId}/delete-now`,
        {},
      );
      // A 409 whose item is already deleting means the delete this click wanted is running.
      if (envelopeStatus(res) === 409 && res.data?.phase === 'deleting') return res.data;
      return assertSuccess(res);
    },
    onSettled: () => queryClient.invalidateQueries({ queryKey: dataRootQueryKey(envId) }),
    meta: {
      success: t('dataRoot.cleanup.deletedToast'),
      error: t('dataRoot.cleanup.deleteFailed'),
    },
  });
}

/** The current time, refreshed every `intervalMs` while `active`, for countdowns that must keep moving between polls. */
export function useNow(active: boolean, intervalMs = 1000): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (!active) return;
    const timer = window.setInterval(() => setNow(Date.now()), intervalMs);
    return () => window.clearInterval(timer);
  }, [active, intervalMs]);
  return now;
}

/** Whole seconds from `now` to an RFC 3339 deadline, or null when it is unset or unparsable. */
export function secondsUntil(deadline: string | undefined, now: number): number | null {
  if (!deadline) return null;
  const at = Date.parse(deadline);
  return Number.isNaN(at) ? null : Math.max(0, Math.round((at - now) / 1000));
}
