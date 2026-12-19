// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@resources/components/ui/Card';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Spinner } from '@resources/components/ui/Spinner';
import { useLeakCoverage } from '../hooks/useLeakscan';

function NameList({ names, empty }: { names: { key: string; label: string }[]; empty: string }) {
  if (names.length === 0) return <p className="text-sm text-muted-foreground">{empty}</p>;
  return (
    <ul className="flex flex-wrap gap-2">
      {names.map((n) => (
        <li key={n.key} className="rounded-md border border-border px-2 py-1 font-mono text-xs text-foreground">
          {n.label}
        </li>
      ))}
    </ul>
  );
}

/**
 * What the scan cannot see, named so a gap is never silent: weak values (not fingerprinted), values
 * that did not open (retried next run; not weak) and references whose source never stores a copy.
 */
export function LeakWeakCard() {
  const { t } = useTranslation('leakscan');
  const coverage = useLeakCoverage();
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('weak.title')}</CardTitle>
        <CardDescription>{t('weak.description')}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        {coverage.isError ? (
          <ErrorState error={coverage.error} onRetry={() => void coverage.refetch()} />
        ) : !coverage.data ? (
          <Spinner />
        ) : (
          <>
            <NameList names={coverage.data.weak.map((s) => ({ key: s.id, label: s.name }))} empty={t('weak.empty')} />
            {coverage.data.unopenable.length > 0 && (
              <section className="space-y-1">
                <h3 className="text-sm font-medium text-foreground">{t('unopenable.title')}</h3>
                <p className="text-xs text-muted-foreground">{t('unopenable.description')}</p>
                <NameList names={coverage.data.unopenable.map((s) => ({ key: s.id, label: s.name }))} empty="" />
              </section>
            )}
            <section className="space-y-1">
              <h3 className="text-sm font-medium text-foreground">{t('notScannable.title')}</h3>
              <p className="text-xs text-muted-foreground">{t('notScannable.description')}</p>
              <NameList
                names={coverage.data.notScannable.map((r) => ({ key: `${r.source} ${r.ref}`, label: r.ref }))}
                empty={t('notScannable.empty')}
              />
            </section>
          </>
        )}
      </CardContent>
    </Card>
  );
}
