// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { FormField } from '@resources/components/ui/FormField';
import { Input } from '@resources/components/ui/Input';
import { PasswordInput } from '@resources/components/ui/PasswordInput';

type StepUpFieldsProps = {
  password: string;
  totpCode: string;
  onPassword: (value: string) => void;
  onTotpCode: (value: string) => void;
};

/** The password and authentication-code inputs of a step-up; the caller owns the values and the request. */
export function StepUpFields({ password, totpCode, onPassword, onTotpCode }: StepUpFieldsProps) {
  const { t } = useTranslation('secrets');
  const ids = useId();
  return (
    <div className="space-y-3">
      <FormField label={t('reveal.password')} description={t('reveal.stepUpHint')} htmlFor={`${ids}-pw`}>
        <PasswordInput id={`${ids}-pw`} value={password} onChange={(e) => onPassword(e.target.value)} />
      </FormField>
      <FormField label={t('reveal.totp')} htmlFor={`${ids}-totp`}>
        <Input
          id={`${ids}-totp`}
          variant="outline"
          value={totpCode}
          onChange={(e) => onTotpCode(e.target.value)}
          inputMode="numeric"
          autoComplete="one-time-code"
        />
      </FormField>
    </div>
  );
}
