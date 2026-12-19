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
import { Label } from '@resources/components/ui/Label';
import { Select } from '@resources/components/ui/Select';
import { Switch } from '@resources/components/ui/Switch';
import { useApplierLoaded, useDeployShipper, useShipperTargets } from '../hooks/useLoki';
import { LOKI_PERM } from '../permissions';
import type { ShipperKind } from '../types';

type Props = {
  environmentId: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Another environment already ships to a shared single-tenant store: the server needs an acknowledgement. */
  needsSharedAck: boolean;
};

export function DeployShipperDialog({ environmentId, open: isOpen, onOpenChange, needsSharedAck }: Props) {
  const { t } = useTranslation('loki');
  const deploy = useDeployShipper();
  const [kind, setKind] = useState<ShipperKind>('docker');
  const [target, setTarget] = useState('');
  const [acknowledged, setAcknowledged] = useState(false);
  const applier = useApplierLoaded();
  const targets = useShipperTargets(environmentId, isOpen && kind === 'kubernetes' && applier.data === true);
  const clusters = targets.data ?? [];
  return (
    <Dialog open={isOpen} onOpenChange={onOpenChange}>
      <DialogContent>
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            deploy.mutate(
              { env: environmentId, input: { kind, target, acknowledgeSharedTenant: needsSharedAck && acknowledged } },
              { onSuccess: () => onOpenChange(false) },
            );
          }}
        >
          <DialogHeader>
            <DialogTitle>{t('deployShipper.title')}</DialogTitle>
            <DialogDescription>{t('deployShipper.description')}</DialogDescription>
          </DialogHeader>
          <div className="grid gap-1.5">
            <Label>{t('deployShipper.kind')}</Label>
            <Select
              value={kind}
              onChange={(v) => setKind(v as ShipperKind)}
              ariaLabel={t('deployShipper.kind')}
              options={[
                { value: 'docker', label: t('deployShipper.docker') },
                { value: 'kubernetes', label: t('deployShipper.kubernetes') },
              ]}
            />
          </div>
          {kind === 'docker' && <p className="text-xs text-muted-foreground">{t('deployShipper.socketNote')}</p>}
          {kind === 'kubernetes' &&
            (clusters.length > 0 ? (
              <div className="grid gap-1.5">
                <Label>{t('deployShipper.cluster')}</Label>
                <Select
                  value={target}
                  onChange={setTarget}
                  ariaLabel={t('deployShipper.cluster')}
                  options={clusters.map((c) => ({ value: c.id, label: c.name || c.id }))}
                />
              </div>
            ) : (
              <p className="text-xs text-muted-foreground">{t('deployShipper.noClusters')}</p>
            ))}
          {needsSharedAck && (
            <div className="grid gap-2 rounded-md border border-border bg-muted p-3">
              <p className="text-xs text-muted-foreground">{t('deployShipper.sharedAckNote')}</p>
              <div className="flex items-center justify-between gap-3">
                <Label htmlFor="loki-shared-ack">{t('deployShipper.sharedAck')}</Label>
                <Switch id="loki-shared-ack" checked={acknowledged} onCheckedChange={setAcknowledged} />
              </div>
            </div>
          )}
          <DialogFooter>
            <Button
              type="submit"
              permission={LOKI_PERM.MANAGE}
              permissionEnvironmentId={environmentId}
              disabled={deploy.isPending || (kind === 'kubernetes' && target === '') || (needsSharedAck && !acknowledged)}
            >
              {t('deployShipper.submit')}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
