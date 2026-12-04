// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import type { OciWarning } from '../../types';

/** What the agent could not map faithfully from an OCI image, shown once after a create. */
export function CreateWarnings({ warnings }: { warnings: OciWarning[] }) {
  const { t } = useTranslation('ct');

  return (
    <output className="block space-y-3 rounded-md bg-muted p-4">
      <p className="text-sm font-medium text-foreground">{t('create.createWarnings.title')}</p>
      <p className="text-sm text-muted-foreground">{t('create.createWarnings.intro')}</p>
      <ul className="list-disc space-y-1 pl-5 text-sm text-foreground">
        {warnings.map((warning) => (
          <li key={`${warning.code}:${warning.detail ?? ''}`}>
            {warning.code === 'env_skipped' && t('create.createWarnings.env_skipped', { name: warning.detail })}
            {warning.code === 'no_shell' && t('create.createWarnings.no_shell')}
            {warning.code === 'other' && t('create.createWarnings.other', { detail: warning.detail })}
          </li>
        ))}
      </ul>
    </output>
  );
}
