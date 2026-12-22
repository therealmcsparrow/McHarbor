// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Label } from '@resources/components/ui/Label';
import { Switch } from '@resources/components/ui/Switch';

type APIKeySigningFieldProps = {
  checked: boolean;
  onChange: (checked: boolean) => void;
  /** What the key has stored now; null on create. Decides which consequence to spell out. */
  stored: boolean | null;
};

/** The "require signed requests" switch, with what saving the change will do. */
export function APIKeySigningField({ checked, onChange, stored }: APIKeySigningFieldProps) {
  const { t } = useTranslation('security');
  const enabling = checked && stored !== true;
  const disabling = !checked && stored === true;
  return (
    <div className="space-y-2">
      <div className="flex items-center gap-3">
        <Switch
          id="api-key-require-signed"
          checked={checked}
          onCheckedChange={onChange}
          aria-describedby="api-key-require-signed-help"
        />
        <Label htmlFor="api-key-require-signed">{t('apiKeys.signing.label')}</Label>
      </div>
      <p id="api-key-require-signed-help" className="text-xs text-muted-foreground">
        {t('apiKeys.signing.help')}
      </p>
      {enabling && <p className="text-sm text-warning">{t('apiKeys.signing.enableNotice')}</p>}
      {disabling && <p className="text-sm text-warning">{t('apiKeys.signing.disableNotice')}</p>}
    </div>
  );
}
