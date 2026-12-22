// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { StepUpCodeInput } from '@resources/components/StepUpCodeInput';
import { Label } from '@resources/components/ui/Label';
import { PasswordInput } from '@resources/components/ui/PasswordInput';

type APIKeyStepUpFieldsProps = {
  password: string;
  totpCode: string;
  onPasswordChange: (value: string) => void;
  onTotpCodeChange: (value: string) => void;
};

/** Re-authentication asked before an edit of a key is saved: the password or an authenticator code. */
export function APIKeyStepUpFields({
  password,
  totpCode,
  onPasswordChange,
  onTotpCodeChange,
}: APIKeyStepUpFieldsProps) {
  const { t } = useTranslation('security');
  return (
    <fieldset className="space-y-3 rounded-lg border border-border p-3">
      <legend className="px-1 text-sm font-medium">{t('apiKeys.stepUp.title')}</legend>
      <p className="text-xs text-muted-foreground">{t('apiKeys.stepUp.description')}</p>
      <div className="space-y-1.5">
        <Label htmlFor="api-key-step-up-password">{t('apiKeys.stepUp.password')}</Label>
        <PasswordInput
          id="api-key-step-up-password"
          autoComplete="current-password"
          value={password}
          onChange={(e) => onPasswordChange(e.target.value)}
        />
      </div>
      <div className="space-y-1.5">
        <Label htmlFor="api-key-step-up-totp">{t('apiKeys.stepUp.totp')}</Label>
        <StepUpCodeInput id="api-key-step-up-totp" value={totpCode} onValueChange={onTotpCodeChange} />
        <p className="text-xs text-muted-foreground">{t('apiKeys.stepUp.totpHint')}</p>
      </div>
    </fieldset>
  );
}
