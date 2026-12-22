// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { IconFingerprint, IconTrash } from '@tabler/icons-react';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { formatDate } from '@resources/utils/format';
import type { Passkey } from '../hooks/useManagePasskeys';

type PasskeyRowsProps = {
  items: Passkey[];
  permission?: string;
  onRemove: (item: Passkey) => void;
};

/** The passkeys of one account, each with where it works, when it was used and a way to remove it. */
export function PasskeyRows({ items, permission, onRemove }: PasskeyRowsProps) {
  const { t } = useTranslation('passkeys');
  return (
    <ul className="divide-y divide-border rounded-lg border border-border">
      {items.map((item) => (
        <li key={item.id} className="flex items-center gap-3 p-3">
          <IconFingerprint className="size-5 shrink-0 text-muted-foreground" aria-hidden="true" />
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-2 text-sm font-medium text-foreground">
              <span className="break-words">{item.name}</span>
              {item.synced && <Badge variant="secondary">{t('list.synced')}</Badge>}
              {!item.usable && <Badge variant="outline">{t('list.otherAddress')}</Badge>}
            </div>
            <p className="text-xs text-muted-foreground">
              {t('list.added', { date: formatDate(item.createdAt) })}
              {' · '}
              {item.lastUsedAt ? t('list.lastUsed', { date: formatDate(item.lastUsedAt) }) : t('list.neverUsed')}
            </p>
          </div>
          <Button
            variant="ghost"
            size="sm"
            permission={permission}
            aria-label={t('list.remove', { name: item.name })}
            onClick={() => onRemove(item)}
          >
            <IconTrash className="size-4" aria-hidden="true" />
          </Button>
        </li>
      ))}
    </ul>
  );
}
