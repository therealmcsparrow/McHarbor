// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { Card, CardContent, CardHeader, CardTitle } from '@resources/components/ui/Card';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { formatDate } from '@resources/utils/format';
import { useHandOverSeal, type SealNode } from '../hooks/useSeal';
import { STATE_VARIANT } from './SealStatusCard';

/** Every node on the shared database; a running sealed one can get the key from this node. */
export function SealNodesCard({
  nodes,
  canHandOver,
  onHandOver,
}: {
  nodes: SealNode[];
  canHandOver: boolean;
  onHandOver: (node: SealNode) => void;
}) {
  const { t } = useTranslation('unseal');
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('nodes.title')}</CardTitle>
      </CardHeader>
      <CardContent>
        <ul className="divide-y divide-border">
          {nodes.map((node) => (
            <li key={node.id} className="flex flex-wrap items-center justify-between gap-2 py-2">
              <div className="min-w-0">
                <p className="text-sm font-medium break-all text-foreground">
                  {node.id}
                  {node.self && <span className="ml-2 text-xs text-muted-foreground">{t('nodes.self')}</span>}
                </p>
                <p className="text-xs text-muted-foreground">{formatDate(node.since)}</p>
              </div>
              <div className="flex items-center gap-2">
                <Badge variant={node.alive ? STATE_VARIANT[node.state] : 'secondary'}>
                  {node.alive ? t(`state.${node.state}`) : t('nodes.stopped')}
                </Badge>
                {canHandOver && node.alive && node.state === 'sealed' && (
                  <Button variant="outline" size="sm" permission={PERM.SEAL_MANAGE} onClick={() => onHandOver(node)}>
                    {t('nodes.handover')}
                  </Button>
                )}
              </div>
            </li>
          ))}
        </ul>
      </CardContent>
    </Card>
  );
}

export function HandOverDialog({
  node,
  onOpenChange,
  onSuccess,
}: {
  node: SealNode | null;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
}) {
  const { t } = useTranslation('unseal');
  const handOver = useHandOverSeal();
  const [code, setCode] = useState('');
  const id = useId();
  const nodeId = node?.id ?? '';
  return (
    <MutationConfirmDialog
      open={node !== null}
      onOpenChange={(next) => {
        if (!next) setCode('');
        onOpenChange(next);
      }}
      title={t('nodes.handoverTitle', { node: nodeId })}
      description={t('nodes.handoverDescription', { node: nodeId })}
      confirmLabel={t('nodes.confirm')}
      variant="caution"
      permission={PERM.SEAL_MANAGE}
      mutation={handOver}
      variables={{ node: nodeId, code: code.trim() }}
      disabled={code.trim() === ''}
      onSuccess={onSuccess}
    >
      <div className="flex flex-col gap-1.5">
        <Label htmlFor={id}>{t('nodes.code')}</Label>
        <Input id={id} autoComplete="off" spellCheck={false} value={code} onChange={(e) => setCode(e.target.value)} />
      </div>
    </MutationConfirmDialog>
  );
}
