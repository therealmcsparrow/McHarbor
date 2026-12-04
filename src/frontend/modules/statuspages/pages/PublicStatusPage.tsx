// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useParams } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Spinner } from '@resources/components/ui/Spinner';
import { formatDate } from '@resources/utils/format';
import { keyedByOccurrence } from '@resources/utils/listKeys';
import { StatusPageNotFoundError, usePublicStatus, type PublicState, type PublicStatus } from '../hooks/useStatusPages';

const STATE_BAR: Record<PublicState, string> = {
  operational: 'bg-success',
  degraded: 'bg-warning',
  outage: 'bg-destructive',
  unknown: 'bg-muted',
};

const STATE_TEXT: Record<PublicState, string> = {
  operational: 'text-success',
  degraded: 'text-warning',
  outage: 'text-destructive',
  unknown: 'text-muted-foreground',
};

function Component({ component }: { component: PublicStatus['components'][number] }) {
  const { t } = useTranslation('statuspages');
  return (
    <li className="rounded-lg border border-border bg-card p-4">
      <div className="flex items-center justify-between gap-3">
        <span className="font-medium text-foreground">{component.name}</span>
        <span className={`text-sm font-medium ${STATE_TEXT[component.state]}`}>
          {t(`public.status.${component.state}`)}
        </span>
      </div>
      <ol className="mt-3 flex gap-0.5" aria-label={t('public.window')}>
        {component.days.map((day) => (
          <li
            key={day.date}
            className={`h-6 flex-1 rounded-sm ${STATE_BAR[day.state]}`}
            title={t('public.dayTitle', { date: day.date, state: t(`public.status.${day.state}`) })}
          />
        ))}
      </ol>
      <div className="mt-2 flex justify-between text-xs text-muted-foreground">
        <span>{t('public.window')}</span>
        <span>
          {component.uptimePercent === null
            ? t('public.noData')
            : t('public.uptime', { percent: component.uptimePercent })}
        </span>
      </div>
    </li>
  );
}

function Message({ title, description }: { title: string; description: string }) {
  return (
    <div className="mx-auto max-w-md py-24 text-center">
      <h1 className="text-xl font-semibold text-foreground">{title}</h1>
      <p className="mt-2 text-sm text-muted-foreground">{description}</p>
    </div>
  );
}

/** Rendered outside the app shell and without a session; it reads only the public route. */
export default function PublicStatusPage() {
  const { t } = useTranslation('statuspages');
  const { slug = '' } = useParams();
  const query = usePublicStatus(slug);

  let body;
  if (query.isLoading) {
    body = (
      <output className="flex justify-center py-24" aria-label={t('public.loading')}>
        <Spinner decorative size="lg" />
      </output>
    );
  } else if (query.isError) {
    const missing = query.error instanceof StatusPageNotFoundError;
    body = missing ? (
      <Message title={t('public.notFoundTitle')} description={t('public.notFoundDescription')} />
    ) : (
      <Message title={t('public.errorTitle')} description={t('public.errorDescription')} />
    );
  } else if (query.data) {
    const page = query.data;
    body = (
      <>
        <header className="mb-8">
          <h1 className="text-2xl font-semibold text-foreground">{page.title}</h1>
          {page.description && <p className="mt-1 text-sm text-muted-foreground">{page.description}</p>}
          <p className={`mt-4 text-lg font-medium ${STATE_TEXT[page.state]}`}>{t(`public.headline.${page.state}`)}</p>
        </header>
        <ul className="space-y-3">
          {keyedByOccurrence(page.components, (c) => c.name).map(({ key, item: c }) => (
            <Component key={key} component={c} />
          ))}
        </ul>
        <section className="mt-10">
          <h2 className="text-sm font-medium text-foreground">{t('public.incidents')}</h2>
          {page.incidents.length === 0 ? (
            <p className="mt-2 text-sm text-muted-foreground">{t('public.noIncidents')}</p>
          ) : (
            <ul className="mt-2 space-y-2">
              {keyedByOccurrence(page.incidents, (entry) => `${entry.component}-${entry.startedAt}`).map(
                ({ key, item: incident }) => (
                  <li key={key} className="rounded-md border border-border bg-card p-3 text-sm">
                    <p className="text-foreground">{t('public.incidentLine', { component: incident.component })}</p>
                    <p className="text-xs text-muted-foreground">
                      {incident.resolved ? t('public.resolved') : t('public.ongoing')} ·{' '}
                      {formatDate(incident.startedAt)}
                    </p>
                  </li>
                ),
              )}
            </ul>
          )}
        </section>
        <p className="mt-8 text-xs text-muted-foreground">
          {t('public.updated', { time: formatDate(page.generatedAt) })}
        </p>
      </>
    );
  }

  return (
    <main className="min-h-screen bg-background">
      <div className="mx-auto max-w-3xl px-4 py-10">{body}</div>
    </main>
  );
}
