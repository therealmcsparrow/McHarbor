// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Label } from '@resources/components/ui/Label';
import { Textarea } from '@resources/components/ui/Textarea';

type APIKeyAllowListFieldProps = {
  value: string;
  onChange: (value: string) => void;
  tooLong: boolean;
  /** An entry such as 0.0.0.0/0 matches everything; worth saying, not worth refusing. */
  openToAll: boolean;
};

/** The IP allow-list of a key: one address or CIDR per line. Syntax is checked by the server on save. */
export function APIKeyAllowListField({ value, onChange, tooLong, openToAll }: APIKeyAllowListFieldProps) {
  const { t } = useTranslation('security');
  return (
    <div className="space-y-2">
      <Label htmlFor="api-key-allow-list">{t('apiKeys.allowList.label')}</Label>
      <Textarea
        id="api-key-allow-list"
        className="font-mono"
        rows={3}
        spellCheck={false}
        placeholder={t('apiKeys.allowList.placeholder')}
        value={value}
        aria-describedby="api-key-allow-list-help"
        aria-invalid={tooLong}
        onChange={(e) => onChange(e.target.value)}
      />
      <p id="api-key-allow-list-help" className="text-xs text-muted-foreground">
        {t('apiKeys.allowList.help')}
      </p>
      {openToAll && <p className="text-sm text-warning">{t('apiKeys.allowList.anyAddress')}</p>}
      {tooLong && (
        <p role="alert" className="text-sm text-destructive">
          {t('apiKeys.allowList.tooMany')}
        </p>
      )}
    </div>
  );
}
