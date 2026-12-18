// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconCloudLock, IconPlus } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { Badge } from '@resources/components/ui/Badge';
import { ConfirmDialog } from '@resources/components/ui/ConfirmDialog';
import { EmptyState } from '@resources/components/ui/EmptyState';
import { Spinner } from '@resources/components/ui/Spinner';
import { StatusError } from '@resources/components/ui/StatusError';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@resources/components/ui/Table';
import { PERM } from '@core/auth/permissionKeys';
import { usePluginCapabilities } from '@core/plugins/capabilities';
import {
  useDeleteSecretSource,
  useSecretSources,
  useTestSecretSource,
  type SecretSource,
} from '@resources/hooks/useSecretSources';
import { SecretSourceDialog } from './SecretSourceDialog';

/**
 * Security → Secrets → External sources: the secret managers a compose file can reference as
 * `${secret:ext://<source>/<path>#<field>}`. Each provider type comes from an installed
 * `secrets-` plugin's `secret-source` capability, so the host never names one.
 */
export function SecretSourcesTab() {
  const { t } = useTranslation('secrets');
  const providers = usePluginCapabilities('secret-source');
  const { data: sources = [], isLoading } = useSecretSources();
  const test = useTestSecretSource();
  const remove = useDeleteSecretSource();
  const [editing, setEditing] = useState<SecretSource | null>(null);
  const [creating, setCreating] = useState(false);
  const [deleting, setDeleting] = useState<SecretSource | null>(null);

  const providerLabel = (type: string) => {
    const cap = providers.find((c) => c.providerType === type);
    return cap?.labelKey && cap.labelNs ? t(cap.labelKey, { ns: cap.labelNs }) : type;
  };

  return (
    <div className="space-y-4">
      <div className="flex items-start justify-between gap-4">
        <p className="text-sm text-muted-foreground">{t('sources.description')}</p>
        <Button
          type="button"
          onClick={() => setCreating(true)}
          permission={PERM.SECRETS_MANAGE_GLOBAL}
          disabled={providers.length === 0}
        >
          <IconPlus className="size-4" />
          {t('sources.add')}
        </Button>
      </div>

      {isLoading ? (
        <div className="flex justify-center py-8">
          <Spinner />
        </div>
      ) : sources.length === 0 ? (
        <EmptyState
          icon={<IconCloudLock className="size-5" />}
          title={t('sources.empty.title')}
          description={providers.length === 0 ? t('sources.noProviders') : t('sources.empty.description')}
        />
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t('sources.columns.name')}</TableHead>
              <TableHead>{t('sources.columns.provider')}</TableHead>
              <TableHead>{t('sources.columns.mode')}</TableHead>
              <TableHead>{t('sources.columns.status')}</TableHead>
              <TableHead className="text-right">{t('sources.columns.actions')}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {sources.map((src) => (
              <TableRow key={src.id}>
                <TableCell className="font-mono">{src.name}</TableCell>
                <TableCell>{providerLabel(src.providerType)}</TableCell>
                <TableCell>
                  <Badge variant="secondary">{t(`sources.mode.${src.mode}`)}</Badge>
                </TableCell>
                <TableCell>
                  <SourceStatus source={src} />
                </TableCell>
                <TableCell className="text-right">
                  <div className="flex justify-end gap-2">
                    <Button
                      type="button"
                      size="sm"
                      variant="outline"
                      permission={PERM.SECRETS_USE}
                      disabled={!src.available || (test.isPending && test.variables?.id === src.id)}
                      onClick={() => test.mutate(src)}
                    >
                      {t('sources.test')}
                    </Button>
                    <Button
                      type="button"
                      size="sm"
                      variant="ghost"
                      permission={PERM.SECRETS_MANAGE_GLOBAL}
                      onClick={() => setEditing(src)}
                    >
                      {t('sources.edit')}
                    </Button>
                    <Button
                      type="button"
                      size="sm"
                      variant="ghost"
                      permission={PERM.SECRETS_MANAGE_GLOBAL}
                      onClick={() => setDeleting(src)}
                    >
                      {t('sources.delete.action')}
                    </Button>
                  </div>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}

      <SecretSourceDialog open={creating} onOpenChange={setCreating} />
      <SecretSourceDialog open={editing !== null} onOpenChange={(o) => !o && setEditing(null)} source={editing} />
      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(o) => !o && setDeleting(null)}
        title={t('sources.delete.title', { name: deleting?.name ?? '' })}
        description={t('sources.delete.description')}
        confirmLabel={t('sources.delete.action')}
        permission={PERM.SECRETS_MANAGE_GLOBAL}
        loading={remove.isPending}
        onConfirm={() => deleting && remove.mutate(deleting.id, { onSuccess: () => setDeleting(null) })}
      />
    </div>
  );
}

/** A source's last test: a failed one keeps its reason behind StatusError, never in the cell. */
function SourceStatus({ source }: { source: SecretSource }) {
  const { t } = useTranslation('secrets');
  if (!source.available) return <Badge variant="warning">{t('sources.status.unavailable')}</Badge>;
  if (source.lastTestOk === undefined) return <Badge variant="secondary">{t('sources.status.untested')}</Badge>;
  if (source.lastTestOk) return <Badge variant="success">{t('sources.status.ok')}</Badge>;
  return (
    <div className="flex items-center gap-2">
      <Badge variant="destructive">{t('sources.status.failed')}</Badge>
      <StatusError
        title={t('sources.status.failed')}
        error={t(`sources.reason.${source.lastTestCode || 'failed'}`)}
      />
    </div>
  );
}
