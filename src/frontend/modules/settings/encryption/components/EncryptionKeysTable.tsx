// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Badge } from '@resources/components/ui/Badge';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@resources/components/ui/Table';
import { formatDate } from '@resources/utils/format';
import type { EncryptionKey } from '../hooks/useEncryption';
import { useEncryptionLabels } from '../hooks/useEncryptionLabels';

export function EncryptionKeysTable({ keys }: { keys: EncryptionKey[] }) {
  const { t } = useTranslation('encryption');
  const labels = useEncryptionLabels();
  return (
    <section aria-labelledby="encryption-keys-title" className="space-y-3">
      <h3 id="encryption-keys-title" className="text-sm font-semibold text-foreground">
        {t('keys.title')}
      </h3>
      {keys.length === 0 ? (
        <p className="text-sm text-muted-foreground">{t('keys.empty')}</p>
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t('keys.col.kid')}</TableHead>
              <TableHead>{t('keys.col.kind')}</TableHead>
              <TableHead>{t('keys.col.state')}</TableHead>
              <TableHead>{t('keys.col.created')}</TableHead>
              <TableHead>{t('keys.col.activated')}</TableHead>
              <TableHead>{t('keys.col.retired')}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {keys.map((key) => (
              <TableRow key={key.kid}>
                <TableCell className="font-mono text-xs break-all">{key.kid}</TableCell>
                <TableCell>{labels.keyKind(key.kind)}</TableCell>
                <TableCell>
                  <Badge variant={key.state === 'active' ? 'success' : 'secondary'}>{labels.keyState(key.state)}</Badge>
                </TableCell>
                <TableCell>{formatDate(key.createdAt)}</TableCell>
                <TableCell>{formatDate(key.activatedAt)}</TableCell>
                <TableCell>{formatDate(key.retiredAt)}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
    </section>
  );
}
