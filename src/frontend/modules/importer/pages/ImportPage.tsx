// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate } from 'react-router';
import { Alert } from '@resources/components/ui/Alert';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { Card } from '@resources/components/ui/Card';
import { PageBody } from '@resources/layout/PageBody';
import { ConnectForm } from '../components/ConnectForm';
import { useEnvironmentStore } from '@resources/stores/environment';
import {
  sessionPath,
  useImportSessions,
  useScan,
  type ImportSession,
  type ScanInput,
  type SourceKind,
} from '../hooks/useImports';

const SOURCES: readonly SourceKind[] = ['dockge', 'arcane', 'portainer', 'portainer-backup'];
type Step = 'source' | 'connect' | 'review' | 'apply';
const STEPS: readonly Step[] = ['source', 'connect', 'review', 'apply'];
const STATUS_VARIANT = { staged: 'info', applied: 'success', discarded: 'secondary', expired: 'secondary' } as const;

function SessionList({ sessions }: { sessions: ImportSession[] }) {
  const { t } = useTranslation('importer');
  if (sessions.length === 0) return <p className="text-sm text-muted-foreground">{t('sessions.empty')}</p>;
  return (
    <div className="overflow-x-auto rounded-lg border border-border">
      <table className="w-full text-sm">
        <thead className="bg-muted/50">
          <tr className="border-b border-border text-left text-muted-foreground">
            <th className="px-3 py-2 font-medium">{t('sessions.columns.source')}</th>
            <th className="px-3 py-2 font-medium">{t('sessions.columns.label')}</th>
            <th className="px-3 py-2 font-medium">{t('sessions.columns.version')}</th>
            <th className="px-3 py-2 font-medium">{t('sessions.columns.items')}</th>
            <th className="px-3 py-2 font-medium">{t('sessions.columns.status')}</th>
            <th className="px-3 py-2">
              <span className="sr-only">{t('review.columns.actions')}</span>
            </th>
          </tr>
        </thead>
        <tbody>
          {sessions.map((s) => (
            <tr key={s.id} className="border-b border-border last:border-0">
              <td className="px-3 py-2">{t(`sources.${s.sourceKind}.label`)}</td>
              <td className="px-3 py-2 font-mono text-xs">{s.sourceLabel}</td>
              <td className="px-3 py-2">{s.version}</td>
              <td className="px-3 py-2">{s.itemCount}</td>
              <td className="px-3 py-2">
                <Badge variant={STATUS_VARIANT[s.status]}>{t(`sessions.status.${s.status}`)}</Badge>
              </td>
              <td className="px-3 py-2 text-right">
                <Link className="text-primary underline-offset-2 hover:underline" to={sessionPath(s)}>
                  {t('sessions.open')}
                </Link>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/** Stacks → Import: pick a source, connect to it, and continue to the review of what it holds. */
export default function ImportPage() {
  const { t } = useTranslation('importer');
  const navigate = useNavigate();
  const currentEnv = useEnvironmentStore((s) => s.currentId);
  const sessions = useImportSessions(currentEnv);
  const scan = useScan();
  const [kind, setKind] = useState<SourceKind | null>(null);

  const onScan = (input: ScanInput) =>
    scan.mutate(input, { onSuccess: (session) => void navigate(sessionPath(session)) });

  return (
    <PageBody className="space-y-6 p-6">
      <header className="space-y-1">
        <h1 className="text-2xl font-semibold text-foreground">{t('title')}</h1>
        <p className="max-w-3xl text-sm text-muted-foreground">{t('description')}</p>
      </header>

      <Card className="space-y-4 p-4">
        <ol className="flex flex-wrap gap-4 text-xs text-muted-foreground" aria-label={t('title')}>
          {STEPS.map((step, i) => (
            <li
              key={step}
              aria-current={(kind ? 1 : 0) === i ? 'step' : undefined}
              className={(kind ? 1 : 0) === i ? 'font-semibold text-foreground' : undefined}
            >
              {i + 1}. {t(`steps.${step}`)}
            </li>
          ))}
        </ol>
        {!kind && (
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            {SOURCES.map((s) => (
              <Button
                key={s}
                variant="outline"
                className="h-auto flex-col items-start gap-1 p-4 text-left whitespace-normal"
                onClick={() => setKind(s)}
              >
                <span className="font-medium text-foreground">{t(`sources.${s}.label`)}</span>
                <span className="text-xs text-muted-foreground">{t(`sources.${s}.hint`)}</span>
              </Button>
            ))}
          </div>
        )}
        {kind && (
          <ConnectForm
            kind={kind}
            pending={scan.isPending}
            onBack={() => {
              scan.reset();
              setKind(null);
            }}
            onScan={onScan}
          />
        )}
        {scan.isError && (
          <Alert variant="destructive" title={t('review.failedTitle')} description={scan.error.message} />
        )}
      </Card>

      <section className="space-y-2">
        <h2 className="text-lg font-semibold text-foreground">{t('sessions.title')}</h2>
        {sessions.isError && <Alert variant="destructive" description={sessions.error.message} />}
        {sessions.data && <SessionList sessions={sessions.data} />}
      </section>
    </PageBody>
  );
}
