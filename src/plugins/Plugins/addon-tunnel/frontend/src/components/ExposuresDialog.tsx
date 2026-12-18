// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { IconTrash } from '@tabler/icons-react';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@resources/components/ui/Dialog';
import { StatusError } from '@resources/components/ui/StatusError';
import { useExposures, useUnexpose } from '../hooks/useTunnels';
import { TUNNEL_PERM } from '../permissions';
import type { Tunnel } from '../types';

type Props = { tunnel: Tunnel; open: boolean; onOpenChange: (open: boolean) => void };

export function ExposuresDialog({ tunnel, open: isOpen, onOpenChange }: Props) {
  const { t } = useTranslation('tunnel');
  const list = useExposures(tunnel.id, isOpen);
  const unexpose = useUnexpose(tunnel.id);
  const rows = list.data ?? [];
  return (
    <Dialog open={isOpen} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('exposures.title', { name: tunnel.name })}</DialogTitle>
        </DialogHeader>
        {rows.length === 0 ? (
          <p className="text-sm text-muted-foreground">{t('exposures.empty')}</p>
        ) : (
          <ul className="grid gap-2">
            {rows.map((row) => (
              <li key={row.id} className="flex items-center justify-between gap-3 rounded-md border border-border p-2">
                <div className="min-w-0">
                  <div className="flex items-center gap-2">
                    <span className="truncate font-medium">{row.hostname}</span>
                    {row.managedBy !== '' && <Badge variant="outline">{t('exposures.managed')}</Badge>}
                    {row.funnel && <Badge variant="outline">{t('exposures.funnel')}</Badge>}
                    {row.suspended && <Badge variant="warning">{t('exposures.targetMissing')}</Badge>}
                    <StatusError
                      error={row.suspended ? t('exposures.targetMissingDetail', { container: row.container }) : row.lastError}
                      title={t('exposures.errorTitle')}
                    />
                  </div>
                  <span className="font-mono text-xs text-muted-foreground">
                    {row.target}:{row.port}
                  </span>
                </div>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  aria-label={t('actions.unpublish')}
                  permission={TUNNEL_PERM.DELETE}
                  disabled={unexpose.isPending}
                  onClick={() => unexpose.mutate(row.id)}
                >
                  <IconTrash className="size-4" />
                </Button>
              </li>
            ))}
          </ul>
        )}
      </DialogContent>
    </Dialog>
  );
}
