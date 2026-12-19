// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { UseQueryResult } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { Badge } from '@resources/components/ui/Badge';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Spinner } from '@resources/components/ui/Spinner';
import { StatusError } from '@resources/components/ui/StatusError';
import { formatDate } from '@resources/utils/format';
import type { PushDelivery, PushResult } from '../hooks/usePushDeliveries';

type Variant = 'success' | 'warning' | 'destructive' | 'info' | 'secondary';

const RESULT_VARIANT: Record<PushResult['status'], Variant> = {
  queued: 'info',
  running: 'info',
  succeeded: 'success',
  failed: 'destructive',
  skipped: 'secondary',
  superseded: 'secondary',
};

const DELIVERY_VARIANT: Record<PushDelivery['status'], Variant> = {
  accepted: 'success',
  no_match: 'secondary',
  ignored: 'secondary',
  failed: 'destructive',
};

const NOTE_CODES = ['force_push', 'unknown_before', 'diff_failed', 'dispatch_failed'] as const;

/** A note is a code, optionally followed by ": detail" from the server; anything else is the server's own text. */
function noteParts(note: string): { code: string | null; detail: string } {
  const code = NOTE_CODES.find((c) => note === c || note.startsWith(`${c}: `));
  if (!code) return { code: null, detail: note };
  return { code, detail: note.slice(code.length).replace(/^: /, '') };
}

function ResultRow({ result }: { result: PushResult }) {
  const { t } = useTranslation('gitops');
  return (
    <li className="flex items-center gap-2 text-xs">
      <span className="font-medium">{result.stackName}</span>
      <Badge variant={RESULT_VARIANT[result.status]}>{t(`push.result.${result.status}`)}</Badge>
      <StatusError error={result.message} />
    </li>
  );
}

function DeliveryRow({ delivery }: { delivery: PushDelivery }) {
  const { t } = useTranslation('gitops');
  const note = noteParts(delivery.note);
  return (
    <li className="space-y-1 rounded-md border border-border px-3 py-2">
      <div className="flex flex-wrap items-center gap-2 text-xs">
        <span className="text-muted-foreground">{formatDate(delivery.receivedAt)}</span>
        <span className="font-mono">
          {delivery.branch || delivery.ref} @ {delivery.after.slice(0, 8)}
        </span>
        <Badge variant={DELIVERY_VARIANT[delivery.status]}>{t(`push.status.${delivery.status}`)}</Badge>
        {delivery.mode && <span className="text-muted-foreground">{t(`push.mode.${delivery.mode}`)}</span>}
        {note.code ? (
          <>
            <span className="text-muted-foreground">{t(`push.note.${note.code}`)}</span>
            {note.detail && <StatusError error={note.detail} />}
          </>
        ) : (
          delivery.note && <span className="text-muted-foreground">{delivery.note}</span>
        )}
      </div>
      {delivery.results.length > 0 && (
        <ul className="space-y-1">
          {delivery.results.map((result) => (
            <ResultRow key={result.id} result={result} />
          ))}
        </ul>
      )}
    </li>
  );
}

type PushDeliveryListProps = {
  query: UseQueryResult<PushDelivery[]>;
};

export function PushDeliveryList({ query }: PushDeliveryListProps) {
  const { t } = useTranslation('gitops');
  if (query.isLoading) return <Spinner size="sm" />;
  if (query.isError) {
    return (
      <ErrorState
        variant="inline"
        title={t('push.loadError')}
        error={query.error}
        onRetry={() => void query.refetch()}
      />
    );
  }
  const deliveries = query.data ?? [];
  if (deliveries.length === 0) return <p className="text-xs text-muted-foreground">{t('push.empty')}</p>;
  return (
    <div>
      <h4 className="mb-1 text-xs font-semibold">{t('push.deliveries')}</h4>
      <ul className="space-y-1.5">
        {deliveries.map((delivery) => (
          <DeliveryRow key={delivery.id} delivery={delivery} />
        ))}
      </ul>
    </div>
  );
}
