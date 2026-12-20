// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useParams, useSearchParams } from 'react-router';
import { PERM } from '@core/auth/permissionKeys';
import { Alert } from '@resources/components/ui/Alert';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { Checkbox } from '@resources/components/ui/Checkbox';
import { StatusError } from '@resources/components/ui/StatusError';
import { PageBody } from '@resources/layout/PageBody';
import { useEnvironmentList } from '@resources/hooks/useEnvironmentList';
import { usePermissionGate } from '@resources/hooks/usePermissionGate';
import { DeployButton, DiscardButton } from '../components/ImportActions';
import { ItemDialog } from '../components/ItemDialog';
import { findingDetail } from '../components/ItemSections';
import {
  useApplyImport,
  useImportSession,
  useUpdateItem,
  type ImportDetail,
  type ImportItem,
} from '../hooks/useImports';

const STATE_VARIANT = {
  ready: 'success',
  warning: 'warning',
  blocked: 'destructive',
  skipped: 'secondary',
  applied: 'info',
  failed: 'destructive',
} as const;

/** A Swarm or Kubernetes stack is recorded in a plugin, which deploys it; the host never does. */
function isPluginStack(item: ImportItem): boolean {
  return item.kind === 'stack' && item.meta.stackType !== 'compose';
}

function RecordedIn({ item }: { item: ImportItem }) {
  const { t } = useTranslation('importer');
  const p = item.providers.find((x) => x.plugin === item.choices.provider);
  const where = p ? t(p.labelKey, { ns: p.labelNs }) : t('provider.unknown');
  return <span className="text-xs text-muted-foreground">{t('review.recordedIn', { provider: where })}</span>;
}

type RowProps = {
  session: ImportDetail;
  item: ImportItem;
  editable: boolean;
  envName: (id: string) => string;
  onOpen: () => void;
};

function ItemRow({ session, item, editable, envName, onOpen }: RowProps) {
  const { t } = useTranslation('importer');
  const sessionEnv = session.sourceEnvironmentId ?? '';
  const update = useUpdateItem(session.id, sessionEnv);
  const canManage = !usePermissionGate(PERM.IMPORTS_MANAGE, sessionEnv || undefined).denied;
  const skippable = item.decision === 'approved' || item.decision === 'skipped';
  return (
    <tr className="border-b border-border align-top last:border-0">
      <td className="px-3 py-2">
        <Checkbox
          aria-label={t('review.include', { name: item.name })}
          checked={item.decision === 'approved' || item.decision === 'applied'}
          disabled={!editable || !canManage || !skippable || Boolean(item.meta.skipReason) || update.isPending}
          onCheckedChange={(next) =>
            update.mutate({ itemId: item.id, update: { decision: next === true ? 'approved' : 'skipped' } })
          }
        />
      </td>
      <td className="px-3 py-2 font-mono text-xs">{item.name}</td>
      <td className="px-3 py-2 text-xs">
        {t(`review.kind.${item.kind}`)}
        {item.kind === 'stack' && ` · ${t(`review.stackType.${item.meta.stackType}`)}`}
      </td>
      <td className="px-3 py-2 text-xs">
        {item.kind === 'stack'
          ? item.targetEnvironmentId
            ? envName(item.targetEnvironmentId)
            : t('review.noTarget')
          : '—'}
      </td>
      <td className="px-3 py-2">
        <Badge variant={STATE_VARIANT[item.state]}>{t(`review.state.${item.state}`)}</Badge>
        {item.state === 'failed' && (
          <StatusError
            error={[item.lastErrorMessage, item.lastErrorDetail].filter(Boolean).join(': ')}
            title={t('review.failedTitle')}
            className="mt-1"
          />
        )}
        {item.meta.skipReason && (
          <p className="mt-1 max-w-xs text-xs text-muted-foreground">
            {t(`findings.${item.meta.skipReason}`, {
              detail: findingDetail(t, { code: item.meta.skipReason, detail: item.meta.stackType }),
            })}
          </p>
        )}
      </td>
      <td className="space-x-2 px-3 py-2 text-right whitespace-nowrap">
        <Button size="sm" variant="ghost" aria-label={t('review.detailsLabel', { name: item.name })} onClick={onOpen}>
          {t('review.details')}
        </Button>
        {item.state === 'applied' && isPluginStack(item) && <RecordedIn item={item} />}
        {item.state === 'applied' && item.kind === 'stack' && !isPluginStack(item) && item.resultStack && (
          <>
            <DeployButton
              stacks={[{ name: item.resultStack, envId: item.targetEnvironmentId }]}
              label={t('review.deploy')}
              ariaLabel={t('review.deployLabel', { name: item.resultStack })}
              title={t('review.deployTitle', { name: item.resultStack })}
              description={t('review.deployDescription')}
            />
            <Link
              className="text-xs text-primary underline-offset-2 hover:underline"
              to={`/stacks/${encodeURIComponent(item.resultStack)}`}
            >
              {t('review.openStack')}
            </Link>
          </>
        )}
      </td>
    </tr>
  );
}

/** Review step: every stack and registry with its state chip, the per-item dialog, apply, deploy and discard. */
export default function ImportReviewPage() {
  const { t } = useTranslation('importer');
  const { id = '' } = useParams();
  const [params] = useSearchParams();
  const envId = params.get('env') ?? '';
  const session = useImportSession(id, envId);
  const envs = useEnvironmentList();
  const apply = useApplyImport(id, envId);
  const [openId, setOpenId] = useState<string | null>(null);
  const envName = (targetId: string) => envs.data?.find((e) => e.id === targetId)?.name ?? targetId;

  if (session.isError) {
    return (
      <PageBody className="p-6">
        <Alert variant="destructive" description={session.error.message} />
      </PageBody>
    );
  }
  const s = session.data;
  if (!s) return null;
  const editable = s.status === 'staged';
  const imported = s.items.filter(
    (i) => i.kind === 'stack' && !isPluginStack(i) && i.state === 'applied' && i.resultStack,
  );
  const opened = s.items.find((i) => i.id === openId);
  const failed = apply.data?.results.filter((r) => !r.ok).length ?? 0;

  return (
    <PageBody className="space-y-5 p-6">
      <Link className="text-sm text-primary underline-offset-2 hover:underline" to="/stacks/import">
        {t('review.back')}
      </Link>
      <header className="space-y-1">
        <h1 className="text-2xl font-semibold text-foreground">
          {t(`sources.${s.sourceKind}.label`)} {s.version}
        </h1>
        <p className="text-sm text-muted-foreground">{t('review.from', { label: s.sourceLabel })}</p>
      </header>
      {!editable && (
        <Alert variant="info" description={t('review.readOnly', { status: t(`sessions.status.${s.status}`) })} />
      )}
      {s.toolRunning && <Alert variant="warning" description={t('review.toolRunning')} />}
      {(s.warnings ?? []).length > 0 && (
        <Alert
          variant="info"
          title={t('review.warningsTitle')}
          description={(s.warnings ?? []).map((w) => t(`warnings.${w.code}`)).join(' ')}
        />
      )}

      <div className="overflow-x-auto rounded-lg border border-border">
        <table className="w-full text-sm">
          <thead className="bg-muted/50">
            <tr className="border-b border-border text-left text-muted-foreground">
              <th className="px-3 py-2">
                <span className="sr-only">{t('review.columns.include')}</span>
              </th>
              <th className="px-3 py-2 font-medium">{t('review.columns.name')}</th>
              <th className="px-3 py-2 font-medium">{t('review.columns.kind')}</th>
              <th className="px-3 py-2 font-medium">{t('review.columns.target')}</th>
              <th className="px-3 py-2 font-medium">{t('review.columns.state')}</th>
              <th className="px-3 py-2 text-right font-medium">{t('review.columns.actions')}</th>
            </tr>
          </thead>
          <tbody>
            {s.items.map((item) => (
              <ItemRow
                key={item.id}
                session={s}
                item={item}
                editable={editable}
                envName={envName}
                onOpen={() => setOpenId(item.id)}
              />
            ))}
          </tbody>
        </table>
      </div>

      {apply.isError && <Alert variant="destructive" description={apply.error.message} />}
      {apply.data && failed > 0 && <Alert variant="warning" description={t('review.applyFailed', { count: failed })} />}
      {apply.data && failed === 0 && apply.data.results.length > 0 && (
        <Alert variant="success" description={t('review.applied', { count: apply.data.results.length })} />
      )}

      <div className="flex flex-wrap items-center gap-2">
        {editable && (
          <Button
            permission={PERM.IMPORTS_MANAGE}
            permissionEnvironmentId={envId || undefined}
            disabled={apply.isPending}
            onClick={() => apply.mutate([])}
          >
            {t('review.apply')}
          </Button>
        )}
        <DeployButton
          stacks={imported.map((i) => ({ name: i.resultStack ?? '', envId: i.targetEnvironmentId }))}
          label={t('review.deployAll')}
          title={t('review.deployAllTitle', { count: imported.length })}
          description={t('review.deployAllDescription')}
        />
        {editable && <DiscardButton sessionId={s.id} envId={envId} />}
      </div>
      {editable && <p className="text-xs text-muted-foreground">{t('review.applyHint')}</p>}

      {opened && (
        <ItemDialog
          session={s}
          item={opened}
          editable={editable && opened.decision !== 'applied'}
          onClose={() => setOpenId(null)}
        />
      )}
    </PageBody>
  );
}
