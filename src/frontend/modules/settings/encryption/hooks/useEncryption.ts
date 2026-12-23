// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { assertSuccess, errorDetailsOf } from '@resources/utils/api-mutation';

export type EncryptionKey = {
  kid: string;
  kind: string;
  state: string;
  createdAt: string;
  activatedAt?: string;
  retiredAt?: string;
};

export type EncryptionRun = {
  id: string;
  status: string;
  reason: string;
  total: number;
  done: number;
  failed: number;
  pluginUnconverted: number;
  skippedTables: number;
  startedAt: string;
  finishedAt?: string;
  firstFailedColumn?: string;
};

export type PreviousMaster = {
  configured: boolean;
  /** McHarbor keeps the old key itself; no variable names it. */
  managed?: boolean;
  needed: boolean;
  reasons: string[];
  blockingColumn?: string;
  reencryptAvailable: boolean;
};

/** Mirrors `LocationCopy` in core/contracts/instancebackup: one storage location's copy of the backup. */
export type BackupCopy = {
  locationId: string;
  name: string;
  ok: boolean;
  error?: string;
};

export type SwitchJob = {
  id: string;
  status: string;
  withBackup: boolean;
  backupId?: string;
  alreadySwitched?: boolean;
  backupNotPreSwitch?: boolean;
  copies?: BackupCopy[];
  keptLocal?: boolean;
  code?: string;
  startedAt: string;
  finishedAt?: string;
};

export type MasterNode = { id: string; name: string; alive: boolean; done: boolean };

/** Mirrors `MasterChangeStatus` in modules/encryptionkeys/master_change.go. */
export type MasterChange = {
  supported: boolean;
  live: boolean;
  pending: boolean;
  startedAt?: string;
  nodes: MasterNode[];
};

export type StepUpProof = { password: string; totpCode: string };

/** Mirrors `Status` in modules/encryptionkeys/service.go; it never carries key material. */
export type EncryptionStatus = {
  ringLoaded: boolean;
  pendingSwitch: boolean;
  ringReason?: string;
  activeKid?: string;
  keys: EncryptionKey[];
  masterSource: string;
  runActive: boolean;
  latestRun?: EncryptionRun;
  failedCount: number;
  pluginUnconverted: number;
  legacyFingerprints: Record<string, number>;
  previousMaster: PreviousMaster;
  canRotate: boolean;
  canReencrypt: boolean;
  switch?: SwitchJob;
  masterChange?: MasterChange;
};

export type SwitchInput = { withBackup: boolean; passphrase?: string };

export const PASSPHRASE_REQUIRED_CODE = 'err.encryption.backup_passphrase_required';

const STATUS_KEY = ['encryption', 'status'] as const;
const BUSY_REFRESH_MS = 2_000;
const IDLE_REFRESH_MS = 30_000;

export function useEncryptionStatus() {
  return useQuery({
    queryKey: STATUS_KEY,
    queryFn: () => api.get<EncryptionStatus>('/encryption/status').then(assertSuccess),
    // A run or a switch moves on its own, so the page follows it; idle it only catches another node's change.
    refetchInterval: (query) =>
      query.state.data?.runActive ||
      query.state.data?.switch?.status === 'running' ||
      query.state.data?.switch?.status === 'copying'
        ? BUSY_REFRESH_MS
        : IDLE_REFRESH_MS,
  });
}

/** `inline` means the confirm dialog renders the refusal itself, so the cache must not toast it as well. */
function useEncryptionMutation<TVariables, TData>(
  request: (variables: TVariables) => Promise<TData>,
  successKey:
    | 'toast.rotated'
    | 'toast.reencryptStarted'
    | 'toast.switchStarted'
    | 'toast.masterChanged'
    | 'toast.masterCancelled',
  failedKey:
    | 'toast.rotateFailed'
    | 'toast.reencryptFailed'
    | 'toast.switchFailed'
    | 'toast.masterChangeFailed'
    | 'toast.masterCancelFailed',
  inline: boolean,
) {
  const { t } = useTranslation('encryption');
  const client = useQueryClient();
  return useMutation({
    mutationFn: request,
    meta: { success: t(successKey), error: t(failedKey), inlineError: inline },
    onSettled: () => client.invalidateQueries({ queryKey: STATUS_KEY }),
  });
}

export function useRotateKey() {
  return useEncryptionMutation(
    () => api.post<{ kid: string; complete: boolean }>('/encryption/rotate', {}).then(assertSuccess),
    'toast.rotated',
    'toast.rotateFailed',
    true,
  );
}

export function useReencrypt() {
  return useEncryptionMutation(
    () => api.post<EncryptionRun>('/encryption/reencrypt', {}).then(assertSuccess),
    'toast.reencryptStarted',
    'toast.reencryptFailed',
    false,
  );
}

export function useSwitchKeyRing() {
  return useEncryptionMutation(
    (input: SwitchInput) => api.post<SwitchJob>('/encryption/switch', input).then(assertSuccess),
    'toast.switchStarted',
    'toast.switchFailed',
    true,
  );
}

/** The password and code never reach the master-key route: they open the short window it asks for. */
async function confirmIdentity({ password, totpCode }: StepUpProof) {
  const res = await api.post('/auth/sudo', {
    scope: 'secrets.reveal',
    password: password || undefined,
    totpCode: totpCode || undefined,
  });
  assertSuccess(res);
}

export function useChangeMasterKey() {
  return useEncryptionMutation(
    async ({ acceptOffline, ...proof }: StepUpProof & { acceptOffline: boolean }) => {
      await confirmIdentity(proof);
      return api
        .post<{ live: boolean; masterKey?: string }>('/encryption/master-key', { acceptOffline })
        .then(assertSuccess);
    },
    'toast.masterChanged',
    'toast.masterChangeFailed',
    true,
  );
}

export function useCancelMasterKey() {
  return useEncryptionMutation(
    async (proof: StepUpProof) => {
      await confirmIdentity(proof);
      return api.del<{ cancelled: boolean }>('/encryption/master-key').then(assertSuccess);
    },
    'toast.masterCancelled',
    'toast.masterCancelFailed',
    true,
  );
}

/** True when the backend refused a switch because no schedule key is usable and a passphrase must be given. */
export function needsPassphrase(error: unknown): boolean {
  return error !== null && error !== undefined && errorDetailsOf(error).code === PASSPHRASE_REQUIRED_CODE;
}
