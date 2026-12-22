// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery } from '@tanstack/react-query';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';
import { passkeysSupported, signWithPasskey, type RequestOptionsJSON } from '@resources/utils/webauthn';

/** What a step-up takes in place of a code after a passkey check; core/auth's StepUpProofPrefix. */
const PROOF_PREFIX = 'pk_';

export const isPasskeyProof = (value: string) => value.startsWith(PROOF_PREFIX);

/** Whether passkeys work on the address this page was opened at. False until known. */
export function usePasskeysAvailable(): boolean {
  const { data } = useQuery({
    queryKey: ['passkeys', 'status'],
    queryFn: () => api.get<{ origin: string }>('/auth/passkey/status').then(assertSuccess),
    enabled: passkeysSupported(),
    staleTime: 5 * 60_000,
  });
  return !!data?.origin && data.origin === window.location.origin;
}

/** Checks one of the user's passkeys and returns a one-time proof for POST /auth/sudo. */
export function usePasskeyProof() {
  return useMutation({
    gcTime: 0,
    meta: { inlineError: true },
    mutationFn: async () => {
      const options = await api.post<RequestOptionsJSON>('/passkeys/step-up/begin').then(assertSuccess);
      const credential = await signWithPasskey(options);
      const { proof } = await api
        .post<{ proof: string }>('/passkeys/step-up/finish', { credential })
        .then(assertSuccess);
      return proof;
    },
  });
}
