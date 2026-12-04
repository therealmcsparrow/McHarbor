// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { isValidPublicHost } from '@resources/utils/service-links';

type Props = { value: string; onChange: (value: string) => void };

export function EnvironmentPublicHostField({ value, onChange }: Props) {
  const { t } = useTranslation('environments');
  const invalid = !isValidPublicHost(value);

  return (
    <div className="space-y-2 border-t border-border pt-4">
      <Label htmlFor="edit-env-public-host">{t('edit.publicHost')}</Label>
      <Input
        id="edit-env-public-host"
        maxLength={260}
        value={value}
        aria-invalid={invalid}
        placeholder={t('edit.publicHostPlaceholder')}
        onChange={(e) => onChange(e.target.value)}
      />
      <p className="text-xs text-muted-foreground">{t('edit.publicHostHint')}</p>
      {invalid && (
        <p role="alert" className="text-xs text-danger">
          {t('edit.publicHostInvalid')}
        </p>
      )}
    </div>
  );
}
