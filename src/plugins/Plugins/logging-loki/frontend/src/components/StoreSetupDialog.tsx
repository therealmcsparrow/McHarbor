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
import { useConnectStore, useDeployStore } from '../hooks/useLoki';
import { LOKI_PERM } from '../permissions';
import type { AuthKind, StoreMode, TenantMode } from '../types';
import { VaultSecretField } from './VaultSecretField';

type Props = { mode: StoreMode; open: boolean; onOpenChange: (open: boolean) => void };

export function StoreSetupDialog({ mode, open: isOpen, onOpenChange }: Props) {
  return (
    <Dialog open={isOpen} onOpenChange={onOpenChange}>
      <DialogContent>
        {mode === 'deploy' ? (
          <DeployForm onDone={() => onOpenChange(false)} />
        ) : (
          <ConnectForm onDone={() => onOpenChange(false)} />
        )}
      </DialogContent>
    </Dialog>
  );
}

type GatewayProps = { url: string; port: string; onUrl: (v: string) => void; onPort: (v: string) => void };

/** McHarbor's own TLS gateway on this environment: the https address shippers use, and its port. */
function GatewayFields({ url, port, onUrl, onPort }: GatewayProps) {
  const { t } = useTranslation('loki');
  return (
    <>
      <div className="grid gap-1.5">
        <Label htmlFor="loki-url">{t('setup.url')}</Label>
        <Input id="loki-url" value={url} autoComplete="off" onChange={(e) => onUrl(e.target.value)} />
        <p className="text-xs text-muted-foreground">{t('setup.urlHelp')}</p>
      </div>
      <div className="grid gap-1.5">
        <Label htmlFor="loki-port">{t('setup.hostPort')}</Label>
        <Input id="loki-port" inputMode="numeric" value={port} onChange={(e) => onPort(e.target.value.replace(/\D/g, ''))} />
      </div>
    </>
  );
}

function DeployForm({ onDone }: { onDone: () => void }) {
  const { t } = useTranslation('loki');
  const deploy = useDeployStore();
  const [url, setUrl] = useState('');
  const [port, setPort] = useState('3100');
  return (
    <form
      className="grid gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        deploy.mutate({ url: url.trim(), hostPort: Number(port) || 3100 }, { onSuccess: onDone });
      }}
    >
      <DialogHeader>
        <DialogTitle>{t('setup.deployTitle')}</DialogTitle>
        <DialogDescription>{t('setup.deployDescription')}</DialogDescription>
      </DialogHeader>
      <GatewayFields url={url} port={port} onUrl={setUrl} onPort={setPort} />
      <DialogFooter>
        <Button type="submit" permission={LOKI_PERM.MANAGE} disabled={url.trim() === '' || deploy.isPending}>
          {t('setup.submitDeploy')}
        </Button>
      </DialogFooter>
    </form>
  );
}

function ConnectForm({ onDone }: { onDone: () => void }) {
  const { t } = useTranslation('loki');
  const connect = useConnectStore();
  const [url, setUrl] = useState('');
  const [port, setPort] = useState('3100');
  const [upstreamUrl, setUpstreamUrl] = useState('');
  const [authKind, setAuthKind] = useState<AuthKind>('bearer');
  const [authSecret, setAuthSecret] = useState('');
  const [tenantMode, setTenantMode] = useState<TenantMode>('per_environment');
  const needsSecret = authKind !== 'none';
  return (
    <form
      className="grid gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        connect.mutate(
          { url: url.trim(), hostPort: Number(port) || 3100, upstreamUrl: upstreamUrl.trim(), authKind, authSecret, tenantMode },
          { onSuccess: onDone },
        );
      }}
    >
      <DialogHeader>
        <DialogTitle>{t('setup.connectTitle')}</DialogTitle>
        <DialogDescription>{t('setup.connectDescription')}</DialogDescription>
      </DialogHeader>
      <div className="grid gap-1.5">
        <Label htmlFor="loki-upstream">{t('setup.upstreamUrl')}</Label>
        <Input id="loki-upstream" value={upstreamUrl} autoComplete="off" onChange={(e) => setUpstreamUrl(e.target.value)} />
        <p className="text-xs text-muted-foreground">{t('setup.upstreamUrlHelp')}</p>
      </div>
      <GatewayFields url={url} port={port} onUrl={setUrl} onPort={setPort} />
      <div className="grid gap-1.5">
        <Label>{t('setup.authKind')}</Label>
        <Select
          value={authKind}
          onChange={(v) => setAuthKind(v as AuthKind)}
          ariaLabel={t('setup.authKind')}
          options={[
            { value: 'bearer', label: t('setup.authBearer') },
            { value: 'basic', label: t('setup.authBasic') },
            { value: 'none', label: t('setup.authNone') },
          ]}
        />
      </div>
      {needsSecret && <VaultSecretField value={authSecret} onChange={setAuthSecret} />}
      <div className="grid gap-1.5">
        <Label>{t('setup.tenantMode')}</Label>
        <Select
          value={tenantMode}
          onChange={(v) => setTenantMode(v as TenantMode)}
          ariaLabel={t('setup.tenantMode')}
          options={[
            { value: 'per_environment', label: t('store.tenantPerEnvironment') },
            { value: 'single', label: t('store.tenantSingle') },
          ]}
        />
      </div>
      <DialogFooter>
        <Button
          type="submit"
          permission={LOKI_PERM.MANAGE}
          disabled={url.trim() === '' || upstreamUrl.trim() === '' || (needsSecret && authSecret.trim() === '') || connect.isPending}
        >
          {t('setup.submitConnect')}
        </Button>
      </DialogFooter>
    </form>
  );
}
