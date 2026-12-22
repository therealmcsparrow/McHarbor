// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { IconPlus } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { Button } from '@resources/components/ui/Button';
import { Card, CardContent, CardHeader, CardTitle } from '@resources/components/ui/Card';
import { formatDate } from '@resources/utils/format';
import type { AutoUnsealKey } from '../hooks/useSeal';

/** The keys nodes unseal themselves with; the file content was shown once and is never listed. */
export function AutoUnsealCard({
  keys,
  canAdd,
  onAdd,
  onRevoke,
}: {
  keys: AutoUnsealKey[];
  canAdd: boolean;
  onAdd: () => void;
  onRevoke: (key: AutoUnsealKey) => void;
}) {
  const { t } = useTranslation('unseal');
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('autoUnseal.title')}</CardTitle>
      </CardHeader>
      <CardContent className="space-y-4">
        <p className="text-sm text-muted-foreground">{t('autoUnseal.intro')}</p>
        {keys.length === 0 ? (
          <p className="text-sm text-muted-foreground">{t('autoUnseal.empty')}</p>
        ) : (
          <ul className="divide-y divide-border">
            {keys.map((key) => (
              <li key={key.id} className="flex flex-wrap items-center justify-between gap-2 py-2">
                <div className="min-w-0">
                  <p className="text-sm font-medium break-words text-foreground">{key.label}</p>
                  <p className="text-xs text-muted-foreground">
                    {t('autoUnseal.created', {
                      created: formatDate(key.createdAt),
                      used: key.lastUsedAt ? formatDate(key.lastUsedAt) : t('panel.never'),
                    })}
                  </p>
                </div>
                <Button variant="outline" size="sm" permission={PERM.SEAL_MANAGE} onClick={() => onRevoke(key)}>
                  {t('autoUnseal.revoke')}
                </Button>
              </li>
            ))}
          </ul>
        )}
        {canAdd && (
          <Button variant="outline" size="sm" permission={PERM.SEAL_MANAGE} onClick={onAdd}>
            <IconPlus className="size-4" aria-hidden="true" />
            {t('autoUnseal.add')}
          </Button>
        )}
      </CardContent>
    </Card>
  );
}
