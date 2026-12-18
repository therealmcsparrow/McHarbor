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
import { Select } from '@resources/components/ui/Select';
import { useCreateTunnel } from '../hooks/useTunnels';
import { TUNNEL_PERM } from '../permissions';
import type { Placement, Provider, TunnelInput } from '../types';
import { SecretField } from './SecretField';

const EMPTY: TunnelInput = {
  name: '',
  provider: 'cloudflare',
  placement: 'environment',
  stack: '',
  network: '',
  tokenSecret: '',
  apiTokenSecret: '',
  accountId: '',
  tunnelId: '',
  zoneId: '',
  zoneName: '',
  nodeName: '',
  tailnetDomain: '',
};

type Props = { open: boolean; onOpenChange: (open: boolean) => void };

export function CreateTunnelDialog({ open: isOpen, onOpenChange }: Props) {
  return (
    <Dialog open={isOpen} onOpenChange={onOpenChange}>
      <DialogContent>
        <CreateForm onDone={() => onOpenChange(false)} />
      </DialogContent>
    </Dialog>
  );
}

function TextField({ id, label, help, value, onChange }: { id: string; label: string; help?: string; value: string; onChange: (v: string) => void }) {
  return (
    <div className="grid gap-1.5">
      <Label htmlFor={id}>{label}</Label>
      <Input id={id} value={value} autoComplete="off" onChange={(e) => onChange(e.target.value)} />
      {help && <p className="text-xs text-muted-foreground">{help}</p>}
    </div>
  );
}

function CreateForm({ onDone }: { onDone: () => void }) {
  const { t } = useTranslation('tunnel');
  const create = useCreateTunnel();
  const [draft, setDraft] = useState<TunnelInput>(EMPTY);
  const set = <K extends keyof TunnelInput>(key: K, value: TunnelInput[K]) => setDraft((d) => ({ ...d, [key]: value }));
  const cloudflare = draft.provider === 'cloudflare';

  return (
    <>
      <DialogHeader>
        <DialogTitle>{t('create.title')}</DialogTitle>
        <DialogDescription>{t('create.description')}</DialogDescription>
      </DialogHeader>
      <div className="grid max-h-[60vh] gap-4 overflow-y-auto pr-1">
        <TextField id="tunnel-name" label={t('create.name')} value={draft.name} onChange={(v) => set('name', v)} />
        <div className="grid gap-1.5">
          <Label>{t('create.provider')}</Label>
          <Select
            value={draft.provider}
            onChange={(v) => set('provider', v as Provider)}
            options={[
              { value: 'cloudflare', label: t('provider.cloudflare') },
              { value: 'tailscale', label: t('provider.tailscale') },
            ]}
            ariaLabel={t('create.provider')}
          />
        </div>
        <div className="grid gap-1.5">
          <Label>{t('create.placement')}</Label>
          <Select
            value={draft.placement}
            onChange={(v) => set('placement', v as Placement)}
            options={[
              { value: 'environment', label: t('placement.environment') },
              { value: 'stack', label: t('placement.stack') },
            ]}
            ariaLabel={t('create.placement')}
          />
          <p className="text-xs text-muted-foreground">{t('create.placementHelp')}</p>
        </div>
        {draft.placement === 'stack' && (
          <div className="grid grid-cols-2 gap-3">
            <TextField id="tunnel-stack" label={t('create.stack')} value={draft.stack} onChange={(v) => set('stack', v)} />
            <TextField id="tunnel-network" label={t('create.network')} help={t('create.networkHelp')} value={draft.network} onChange={(v) => set('network', v)} />
          </div>
        )}
        <SecretField
          id="tunnel-token"
          label={cloudflare ? t('create.tokenSecretCloudflare') : t('create.tokenSecretTailscale')}
          help={t('create.tokenSecretHelp')}
          value={draft.tokenSecret}
          onChange={(v) => set('tokenSecret', v)}
        />
        {cloudflare ? (
          <>
            <SecretField id="tunnel-api" label={t('create.apiTokenSecret')} help={t('create.apiTokenHelp')} value={draft.apiTokenSecret} onChange={(v) => set('apiTokenSecret', v)} />
            <TextField id="tunnel-account" label={t('create.accountId')} value={draft.accountId} onChange={(v) => set('accountId', v)} />
            <TextField id="tunnel-id" label={t('create.tunnelId')} value={draft.tunnelId} onChange={(v) => set('tunnelId', v)} />
            <TextField id="tunnel-zone" label={t('create.zoneId')} value={draft.zoneId} onChange={(v) => set('zoneId', v)} />
            <TextField id="tunnel-zone-name" label={t('create.zoneName')} help={t('create.zoneNameHelp')} value={draft.zoneName} onChange={(v) => set('zoneName', v)} />
          </>
        ) : (
          <>
            <TextField id="tunnel-node" label={t('create.nodeName')} help={t('create.nodeNameHelp')} value={draft.nodeName} onChange={(v) => set('nodeName', v)} />
            <TextField id="tunnel-tailnet" label={t('create.tailnetDomain')} value={draft.tailnetDomain} onChange={(v) => set('tailnetDomain', v)} />
          </>
        )}
      </div>
      <DialogFooter>
        <Button variant="outline" onClick={onDone}>
          {t('actions.cancel', { ns: 'common' })}
        </Button>
        <Button permission={TUNNEL_PERM.MANAGE} disabled={create.isPending} onClick={() => create.mutate(draft, { onSuccess: onDone })}>
          {t('create.submit')}
        </Button>
      </DialogFooter>
    </>
  );
}
