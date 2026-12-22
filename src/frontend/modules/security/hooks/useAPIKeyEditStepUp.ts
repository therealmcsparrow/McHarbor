// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useMutation } from '@tanstack/react-query';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';

/** Must equal SudoScopeEdit in core/contracts/apikeys, which PATCH /api/api-keys/{id} checks. */
export const API_KEY_EDIT_SUDO_SCOPE = 'api_keys.edit';

/**
 * The step-up an API key edit needs: the password or TOTP code is held only until the save
 * that spends it, then cleared, and never reaches the Query cache.
 */
export function useAPIKeyEditStepUp() {
  const [password, setPassword] = useState('');
  const [totpCode, setTotpCode] = useState('');
  const mint = useMutation({
    mutationFn: (proof: { password?: string; totpCode?: string }) =>
      api
        .post<{ expiresAt: string; expiresIn: number }>('/auth/sudo', { scope: API_KEY_EDIT_SUDO_SCOPE, ...proof })
        .then(assertSuccess),
    gcTime: 0,
  });

  const clear = () => {
    setPassword('');
    setTotpCode('');
    mint.reset();
  };

  /** Opens the window, clears the proof, then runs the edit. */
  const run = (edit: () => void) => {
    mint.mutate(
      { password: password || undefined, totpCode: totpCode || undefined },
      {
        onSuccess: () => {
          setPassword('');
          setTotpCode('');
          edit();
        },
      },
    );
  };

  return {
    password,
    totpCode,
    setPassword,
    setTotpCode,
    ready: password !== '' || totpCode !== '',
    pending: mint.isPending,
    run,
    clear,
  };
}
