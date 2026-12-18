// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@resources/components/ui/Button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { useSetRetention } from '../hooks/useLoki';
import { LOKI_PERM } from '../permissions';
import type { ShipperRow } from '../types';

type Props = { row: ShipperRow; open: boolean; onOpenChange: (open: boolean) => void };

const inRange = (v: number, min: number, max: number) => Number.isInteger(v) && v >= min && v <= max;

export function RetentionDialog({ row, open: isOpen, onOpenChange }: Props) {
  const { t } = useTranslation('loki');
  const save = useSetRetention();
  const [days, setDays] = useState(String(row.retentionDays));
  const [ingest, setIngest] = useState(String(row.ingestRateMb));
  const valid = inRange(Number(days), 1, 400) && inRange(Number(ingest), 1, 100);
  return (
    <Dialog open={isOpen} onOpenChange={onOpenChange}>
      <DialogContent>
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate(
              { env: row.environmentId, input: { retentionDays: Number(days), ingestRateMb: Number(ingest) } },
              { onSuccess: () => onOpenChange(false) },
            );
          }}
        >
          <DialogHeader>
            <DialogTitle>{t('retention.title', { name: row.environmentName || row.environmentId })}</DialogTitle>
            <DialogDescription>{t('retention.description')}</DialogDescription>
          </DialogHeader>
          <div className="grid gap-1.5">
            <Label htmlFor="loki-days">{t('retention.daysLabel')}</Label>
            <Input id="loki-days" inputMode="numeric" value={days} onChange={(e) => setDays(e.target.value.replace(/\D/g, ''))} />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="loki-ingest">{t('retention.ingestLabel')}</Label>
            <Input id="loki-ingest" inputMode="numeric" value={ingest} onChange={(e) => setIngest(e.target.value.replace(/\D/g, ''))} />
          </div>
          <DialogFooter>
            <Button
              type="submit"
              permission={LOKI_PERM.MANAGE}
              permissionEnvironmentId={row.environmentId}
              disabled={!valid || save.isPending}
            >
              {t('retention.save')}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
