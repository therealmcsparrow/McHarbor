// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconFingerprint } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { usePasskeysAvailable } from '@resources/hooks/usePasskeys';
import { useAuth } from './useAuth';
import type { LoginResult } from './authTypes';

type PasskeyButtonProps = {
  disabled: boolean;
  onResult: (result: LoginResult) => void;
};

/** "Sign in with a passkey", shown only where the browser and this address can use one. */
export function PasskeyButton({ disabled, onResult }: PasskeyButtonProps) {
  const { t } = useTranslation('auth');
  const available = usePasskeysAvailable();
  const loginWithPasskey = useAuth((s) => s.loginWithPasskey);
  const [busy, setBusy] = useState(false);

  if (!available) return null;

  async function signIn() {
    setBusy(true);
    try {
      const result = await loginWithPasskey();
      if (!result) return;
      const known = result.success || result.locked || result.disabled;
      onResult(known ? result : { ...result, error: t('login.passkeyFailed') });
    } catch {
      onResult({ success: false, error: t('login.passkeyFailed') });
    } finally {
      setBusy(false);
    }
  }

  return (
    <Button variant="outline" className="mt-3 w-full" onClick={() => void signIn()} disabled={disabled || busy}>
      <IconFingerprint className="size-4" aria-hidden="true" />
      {busy ? t('login.passkeyWaiting') : t('login.passkey')}
    </Button>
  );
}
