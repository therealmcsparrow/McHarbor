// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { ComponentProps } from 'react';
import { useTranslation } from 'react-i18next';
import { IconCheck, IconFingerprint } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { Input } from '@resources/components/ui/Input';
import { isPasskeyProof, usePasskeyProof, usePasskeysAvailable } from '@resources/hooks/usePasskeys';
import { PasskeyCancelled } from '@resources/utils/webauthn';

type StepUpCodeInputProps = Omit<ComponentProps<typeof Input>, 'value' | 'onChange'> & {
  value: string;
  onValueChange: (value: string) => void;
};

/**
 * The authenticator-code field of a step-up. Where passkeys work it also offers one: the check returns a
 * one-time proof, which takes the code's place in the same request.
 */
export function StepUpCodeInput({ value, onValueChange, ...input }: StepUpCodeInputProps) {
  const { t } = useTranslation('common');
  const available = usePasskeysAvailable();
  const passkey = usePasskeyProof();

  if (isPasskeyProof(value)) {
    return (
      <output className="flex items-center gap-2 rounded-lg border border-success/40 bg-success/10 px-3 py-2 text-sm text-success">
        <IconCheck className="size-4" aria-hidden="true" />
        {t('passkeyStepUp.confirmed')}
      </output>
    );
  }
  return (
    <div className="flex flex-col gap-2">
      <Input
        inputMode="numeric"
        autoComplete="one-time-code"
        {...input}
        value={value}
        onChange={(e) => onValueChange(e.target.value)}
      />
      {available && (
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="self-start"
          disabled={passkey.isPending}
          onClick={() => passkey.mutate(undefined, { onSuccess: onValueChange })}
        >
          <IconFingerprint className="size-4" aria-hidden="true" />
          {t('passkeyStepUp.use')}
        </Button>
      )}
      {passkey.error && !(passkey.error instanceof PasskeyCancelled) && (
        <p role="alert" className="text-xs text-destructive">
          {passkey.error.message}
        </p>
      )}
    </div>
  );
}
