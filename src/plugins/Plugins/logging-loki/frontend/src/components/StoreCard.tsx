// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import type { TFunction } from 'i18next';
import { useTranslation } from 'react-i18next';
import { IconDatabase, IconPlugConnected, IconRocket, IconTrash } from '@tabler/icons-react';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { StatusError } from '@resources/components/ui/StatusError';
import { useTestStore } from '../hooks/useLoki';
import { LOKI_PERM } from '../permissions';
import type { StoreMode, StoreView } from '../types';
import { RemoveStoreDialog } from './RemoveStoreDialog';
import { StoreSetupDialog } from './StoreSetupDialog';

/** One literal key per status, so every label is checked against the bundle. */
export function statusLabel(t: TFunction<'loki'>, value: string | undefined): string {
  switch (value) {
    case 'deploying':
      return t('status.deploying');
    case 'running':
      return t('status.running');
    case 'connected':
      return t('status.connected');
    case 'failed':
      return t('status.failed');
    case 'manifest_issued':
      return t('status.manifestIssued');
    default:
      return t('status.unknown');
  }
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="grid gap-0.5">
      <span className="text-xs text-muted-foreground">{label}</span>
      <span className="text-sm text-foreground">{children}</span>
    </div>
  );
}

export function StoreCard({ store }: { store: StoreView }) {
  const { t } = useTranslation('loki');
  const test = useTestStore();
  const [setup, setSetup] = useState<StoreMode | null>(null);
  const [removing, setRemoving] = useState(false);

  if (!store.configured) {
    return (
      <section className="grid gap-3 rounded-lg border border-border bg-card p-4">
        <div className="flex items-center gap-2 text-foreground">
          <IconDatabase className="size-5" />
          <h2 className="text-base font-semibold">{t('store.title')}</h2>
        </div>
        <p className="text-sm text-muted-foreground">{t('store.notConfigured')}</p>
        <div className="flex flex-wrap gap-2">
          <Button permission={LOKI_PERM.MANAGE} onClick={() => setSetup('deploy')}>
            <IconRocket className="size-4" />
            {t('store.deploy')}
          </Button>
          <Button variant="outline" permission={LOKI_PERM.MANAGE} onClick={() => setSetup('connect')}>
            <IconPlugConnected className="size-4" />
            {t('store.connect')}
          </Button>
        </div>
        {setup && <StoreSetupDialog mode={setup} open onOpenChange={(o) => !o && setSetup(null)} />}
      </section>
    );
  }

  return (
    <section className="grid gap-3 rounded-lg border border-border bg-card p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2 text-foreground">
          <IconDatabase className="size-5" />
          <h2 className="text-base font-semibold">{t('store.title')}</h2>
          <Badge variant={store.status === 'failed' ? 'destructive' : 'secondary'}>{statusLabel(t, store.status)}</Badge>
          <StatusError error={store.lastError ?? ''} title={t('store.errorTitle')} />
        </div>
        <div className="flex flex-wrap gap-2">
          <Button variant="outline" size="sm" permission={LOKI_PERM.MANAGE} disabled={test.isPending} onClick={() => test.mutate()}>
            {t('store.test')}
          </Button>
          <Button variant="outline" size="sm" permission={LOKI_PERM.DELETE} permissionEnvironmentId={store.environmentId} onClick={() => setRemoving(true)}>
            <IconTrash className="size-4" />
            {t('store.remove')}
          </Button>
        </div>
      </div>
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <Field label={t('store.mode')}>{store.mode === 'deploy' ? t('store.modeDeploy') : t('store.modeConnect')}</Field>
        <Field label={t('store.url')}>{store.url}</Field>
        <Field label={t('store.environment')}>{store.environmentId}</Field>
        <Field label={t('store.tenantMode')}>
          {store.tenantMode === 'single' ? t('store.tenantSingle') : t('store.tenantPerEnvironment')}
        </Field>
        {store.upstreamUrl && <Field label={t('store.upstream')}>{store.upstreamUrl}</Field>}
      </div>
      {store.tlsFingerprint && (
        <div className="grid gap-0.5">
          <span className="text-xs text-muted-foreground">{t('store.fingerprint')}</span>
          <code className="break-all text-xs text-foreground">{store.tlsFingerprint}</code>
          <span className="text-xs text-muted-foreground">{t('store.fingerprintHelp')}</span>
        </div>
      )}
      {removing && (
        <RemoveStoreDialog environmentId={store.environmentId ?? ''} open onOpenChange={setRemoving} onSuccess={() => setRemoving(false)} />
      )}
    </section>
  );
}
