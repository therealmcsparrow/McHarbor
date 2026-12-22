// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';

/** Mirrors `Status` in modules/unseal/service.go: public, so it carries no ids, paths or secrets. */
export type SealStatus = {
  state: 'disabled' | 'sealed' | 'unsealed';
  sealed: boolean;
  enabled: boolean;
  mode?: string;
  nodeId: string;
  lockedUntil?: string;
  /** Names this sealed node to an administrator on an unsealed one, when handovers need a code. */
  pairingCode?: string;
  /** The quorum being collected in share mode; it names no holder. */
  shares?: ShareProgress;
};

/** Mirrors `ShareProgress` in modules/unseal/shares.go; only the administrator who asked gets the id. */
export type ShareProgress = {
  id?: string;
  purpose: 'unseal' | 'approve';
  have: number;
  need: number;
  expiresAt: string;
  complete: boolean;
};

export type SealMode = 'passphrase' | 'shamir';

/** What people open the seal with; mirrors `Openers` in modules/unseal/master.go. */
export type SealOpeners = { mode?: SealMode; passphrase?: string; shareThreshold?: number; shareCount?: number };

export type AutoUnsealKey = {
  id: string;
  label: string;
  createdAt?: string;
  lastUsedAt?: string;
  fileContent?: string;
};

export type NewSealCredentials = {
  recoveryKey?: string;
  shares?: string[];
  autoUnsealKeys?: AutoUnsealKey[];
  rotationStarted: boolean;
};

/** Mirrors `NodeInfo` in modules/unseal/cluster.go; empty on a single-node database. */
export type SealNode = {
  id: string;
  state: SealStatus['state'];
  method?: string;
  since: string;
  alive: boolean;
  self: boolean;
};

export type SealEnvelopeInfo = { kind: string; createdAt: string; lastUsedAt?: string };

export type SealSettings = {
  peerHandover: 'automatic' | 'pairing';
  resetWithoutPassphrase: 'allowed' | 'disallowed';
};

/** Mirrors `ConfigView` in modules/unseal/service.go. */
export type SealConfig = {
  state: SealStatus['state'];
  enabled: boolean;
  mode?: string;
  since: string;
  method?: string;
  envelopes: SealEnvelopeInfo[];
  shareThreshold?: number;
  shareCount?: number;
  autoUnsealKeys: AutoUnsealKey[];
  nodes: SealNode[];
  hasRecoveryKey: boolean;
  settings: SealSettings;
  warnings: {
    keyMaterialConfigured: boolean;
    keyFilePresent: boolean;
    currentKeyExposed: boolean;
    previousMasterHeld: boolean;
    dsnOutsideSeal: boolean;
    autoUnsealProblem?: string;
    autoUnsealUnchecked: boolean;
  };
  failedAttempts: number;
  lockedUntil?: string;
  masterSource: string;
  sharedDatabase: boolean;
};

/** The proof a seal change or an unseal carries; sessionId is the caller's completed share quorum. */
export type SealCredential = { passphrase?: string; recoveryKey?: string; sessionId?: string };

export type EnableSealInput = SealOpeners & { skipRecoveryKey?: boolean; confirm?: string };
export type EnableSealResult = {
  recoveryKey?: string;
  shares?: string[];
  keyMaterialConfigured: boolean;
  keyFileRemoved: boolean;
  rotationStarted: boolean;
};

/** Must equal ConfirmDisable, ConfirmReset and ConfirmSkipRecovery in modules/unseal/service.go. */
export const CONFIRM_DISABLE = 'DISABLE';
export const CONFIRM_RESET = 'RESET';
export const CONFIRM_SKIP_RECOVERY = 'SKIP';
export const CONFIRM_REKEY = 'REKEY';

/** The server's bounds (core/unseal MinShares and MaxShares). */
export const MIN_SHARES = 2;
export const MAX_SHARES = 10;

/** The server's minimum (core/unseal MinPassphraseRunes); the form checks it before sending. */
export const MIN_PASSPHRASE_RUNES = 15;

export const SEAL_STATUS_KEY = ['seal', 'status'] as const;
const SEAL_CONFIG_KEY = ['seal', 'config'] as const;

const SEALED_POLL_MS = 10_000;
const IDLE_POLL_MS = 60_000;
const SHARES_POLL_MS = 3_000;

export function useSealStatus() {
  return useQuery({
    queryKey: SEAL_STATUS_KEY,
    queryFn: () => api.get<SealStatus>('/seal/status').then(assertSuccess),
    // A sealed node is unsealed by someone else (another admin, the CLI), so the banner follows it.
    refetchInterval: (query) =>
      query.state.data?.shares ? SHARES_POLL_MS : query.state.data?.sealed ? SEALED_POLL_MS : IDLE_POLL_MS,
  });
}

export function useSealConfig() {
  return useQuery({
    queryKey: SEAL_CONFIG_KEY,
    queryFn: () => api.get<SealConfig>('/seal/config').then(assertSuccess),
  });
}

function useSealMutation<TVariables, TData>(request: (variables: TVariables) => Promise<TData>) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: request,
    // Every seal dialog renders the server's refusal itself.
    meta: { inlineError: true },
    onSettled: async () => {
      await client.invalidateQueries({ queryKey: SEAL_STATUS_KEY });
      await client.invalidateQueries({ queryKey: SEAL_CONFIG_KEY });
    },
  });
}

/**
 * `asAdmin` sends a signed-in seal.manage user through the authenticated route, which the anonymous
 * cluster-wide lockout does not block (password sign-in works while sealed).
 */
export function useUnseal(asAdmin = false) {
  return useSealMutation((credential: SealCredential) =>
    api.post<{ state: string }>(asAdmin ? '/seal/unseal/admin' : '/seal/unseal', credential).then(assertSuccess),
  );
}

/** Enters one holder's share: toward an unseal, or toward the change an administrator asked approval for. */
export function useSubmitShare() {
  return useSealMutation((share: string) =>
    api.post<{ state: string; shares?: ShareProgress }>('/seal/unseal', { share }).then(assertSuccess),
  );
}

export function useStartShareSession() {
  return useSealMutation(() => api.post<ShareProgress>('/seal/sessions', {}).then(assertSuccess));
}

export function useCancelShareSession() {
  return useSealMutation(() => api.del<null>('/seal/sessions').then(assertSuccess));
}

export function useReshareSeal() {
  return useSealMutation((input: SealCredential & { new: SealOpeners }) =>
    api.post<NewSealCredentials>('/seal/reshare', input).then(assertSuccess),
  );
}

export function useRekeySeal() {
  return useSealMutation((input: SealCredential & { new: SealOpeners; confirm: string }) =>
    api.post<NewSealCredentials>('/seal/rekey', input).then(assertSuccess),
  );
}

export function useHandOverSeal() {
  return useSealMutation(({ node, code }: { node: string; code: string }) =>
    api.post<null>(`/seal/nodes/${encodeURIComponent(node)}/handover`, { code }).then(assertSuccess),
  );
}

export function useCreateAutoUnsealKey() {
  return useSealMutation((input: SealCredential & { label: string }) =>
    api.post<AutoUnsealKey>('/seal/auto-unseal', input).then(assertSuccess),
  );
}

export function useRevokeAutoUnsealKey() {
  return useSealMutation((id: string) =>
    api.del<null>(`/seal/auto-unseal/${encodeURIComponent(id)}`).then(assertSuccess),
  );
}

/** Opens the five-minute step-up window every seal change needs; the scope is SudoScopeManage. */
export function useSealStepUp() {
  return useMutation({
    mutationFn: (proof: { password?: string; totpCode?: string }) =>
      api.post<{ expiresAt: string }>('/auth/sudo', { scope: 'seal.manage', ...proof }).then(assertSuccess),
    meta: { inlineError: true },
  });
}

export function useEnableSeal() {
  return useSealMutation((input: EnableSealInput) =>
    api.post<EnableSealResult>('/seal/enable', input).then(assertSuccess),
  );
}

export function useDisableSeal() {
  return useSealMutation((input: SealCredential & { confirm: string }) =>
    api.post<{ masterKey?: string }>('/seal/disable', input).then(assertSuccess),
  );
}

export function useChangeSealPassphrase() {
  return useSealMutation((input: SealCredential & { newPassphrase: string }) =>
    api.post<null>('/seal/passphrase', input).then(assertSuccess),
  );
}

export function useSealNow() {
  return useSealMutation(() => api.post<{ state: string }>('/seal/seal', {}).then(assertSuccess));
}

export function useResetSealCredentials() {
  return useSealMutation((input: { newPassphrase: string; confirm: string }) =>
    api.post<{ recoveryKey: string }>('/seal/credentials/reset', input).then(assertSuccess),
  );
}

export function useUpdateSealSettings() {
  return useSealMutation((input: SealCredential & SealSettings) =>
    api.put<SealSettings>('/seal/settings', input).then(assertSuccess),
  );
}

/** Counts code points, as the server's 15-rune minimum does. */
export function passphraseLength(value: string): number {
  return Array.from(value.normalize('NFC')).length;
}
