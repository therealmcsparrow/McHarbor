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
import { NumberInput } from '@resources/components/ui/NumberInput';
import { Select } from '@resources/components/ui/Select';
import { Switch } from '@resources/components/ui/Switch';
import { useTargets } from '../hooks/useTunnels';
import { TUNNEL_PERM } from '../permissions';
import type { ExposureInput, Tunnel } from '../types';
import { PublishConfirmDialog } from './PublishConfirmDialog';

type Props = { tunnel: Tunnel; open: boolean; onOpenChange: (open: boolean) => void };

export function ExposeDialog({ tunnel, open: isOpen, onOpenChange }: Props) {
  return (
    <Dialog open={isOpen} onOpenChange={onOpenChange}>
      <DialogContent>
        <ExposeForm tunnel={tunnel} onDone={() => onOpenChange(false)} />
      </DialogContent>
    </Dialog>
  );
}

function ExposeForm({ tunnel, onDone }: { tunnel: Tunnel; onDone: () => void }) {
  const { t } = useTranslation('tunnel');
  const targets = useTargets(tunnel.id, true);
  const tailscale = tunnel.provider === 'tailscale';
  const [confirming, setConfirming] = useState(false);
  const [draft, setDraft] = useState<ExposureInput>({
    hostname: tailscale ? `${tunnel.nodeName}.${tunnel.tailnetDomain}` : '',
    target: '',
    port: 80,
    listenPort: 0,
    funnel: false,
    confirmFunnel: false,
  });
  const set = <K extends keyof ExposureInput>(key: K, value: ExposureInput[K]) => setDraft((d) => ({ ...d, [key]: value }));
  const list = targets.data ?? [];
  const chosen = list.find((c) => c.name === draft.target);

  const pick = (service: string) => {
    const next = list.find((c) => c.name === service);
    setDraft((d) => ({ ...d, target: service, port: next?.ports[0] ?? d.port }));
  };

  return (
    <>
      <DialogHeader>
        <DialogTitle>{t('expose.title', { name: tunnel.name })}</DialogTitle>
        <DialogDescription>{t('expose.description')}</DialogDescription>
      </DialogHeader>
      <div className="grid gap-4">
        <div className="grid gap-1.5">
          <Label htmlFor="expose-host">{t('expose.hostname')}</Label>
          <Input
            id="expose-host"
            value={draft.hostname}
            readOnly={tailscale}
            autoComplete="off"
            onChange={(e) => set('hostname', e.target.value)}
          />
          {tailscale && <p className="text-xs text-muted-foreground">{t('publish.hostnameTailnet')}</p>}
        </div>
        <div className="grid grid-cols-[1fr_8rem] gap-3">
          <div className="grid gap-1.5">
            <Label>{t('expose.target')}</Label>
            <Select
              value={draft.target}
              onChange={pick}
              options={list.map((c) => ({ value: c.name, label: c.name, description: c.container }))}
              placeholder={t('publish.targetPlaceholder')}
              ariaLabel={t('expose.target')}
              searchable
            />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="expose-port">{t('expose.port')}</Label>
            <NumberInput id="expose-port" min={1} max={65535} value={draft.port} onChange={(v) => set('port', v)} />
          </div>
        </div>
        {!targets.isLoading && list.length === 0 && (
          <p className="text-xs text-muted-foreground">{t('publish.noTargets')}</p>
        )}
        {chosen && chosen.ports.length > 0 && (
          <p className="text-xs text-muted-foreground">{t('publish.exposedPorts', { ports: chosen.ports.join(', ') })}</p>
        )}
        {tailscale && (
          <>
            <div className="grid gap-1.5">
              <Label htmlFor="expose-listen">{t('expose.listenPort')}</Label>
              <NumberInput id="expose-listen" min={0} max={10000} value={draft.listenPort} onChange={(v) => set('listenPort', v)} />
              <p className="text-xs text-muted-foreground">{t('expose.listenPortHelp')}</p>
            </div>
            <div className="flex items-center justify-between gap-3">
              <Label htmlFor="expose-funnel">{t('expose.funnel')}</Label>
              <Switch id="expose-funnel" checked={draft.funnel} onCheckedChange={(v) => set('funnel', v)} />
            </div>
          </>
        )}
      </div>
      <DialogFooter>
        <Button variant="outline" onClick={onDone}>
          {t('actions.cancel', { ns: 'common' })}
        </Button>
        <Button permission={TUNNEL_PERM.MANAGE} disabled={draft.target === '' || draft.hostname === ''} onClick={() => setConfirming(true)}>
          {t('expose.submit')}
        </Button>
      </DialogFooter>
      {confirming && (
        <PublishConfirmDialog
          tunnel={tunnel}
          draft={draft}
          open
          onOpenChange={(next) => !next && setConfirming(false)}
          onSuccess={onDone}
        />
      )}
    </>
  );
}
