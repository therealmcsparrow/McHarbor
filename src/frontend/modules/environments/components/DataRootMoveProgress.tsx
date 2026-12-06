// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Alert } from '@resources/components/ui/Alert';
import { Badge } from '@resources/components/ui/Badge';
import { StatusError } from '@resources/components/ui/StatusError';
import { formatBytes } from '@resources/utils/format';
import {
  secondsUntil,
  useCanViewMoves,
  useDataRootMoves,
  useNow,
  type DataRootMove,
  type DataRootMoveItem,
} from '../hooks/useDataRootMove';
import { DataRootCopyNotes } from './DataRootCopyNotes';
import { formatRemaining, useKindName } from './DataRootMoveRow';

const KNOWN_PHASES = new Set([
  'pending',
  'stopping',
  'copied',
  'verified',
  'switching',
  'switched',
  'healthy',
  'grace',
  'backing_up',
  'deleting',
  'done',
  'rolled_back',
  'kept',
  'failed',
]);
const KNOWN_STATES = new Set(['running', 'waiting', 'done', 'failed', 'cancelled']);
const ENDED_BAD = new Set(['failed', 'rolled_back']);

export const phaseLabelKey = (phase: string) =>
  `dataRoot.progress.phase.${KNOWN_PHASES.has(phase) ? phase : 'unknown'}`;

function Countdown({ item, now, language }: { item: DataRootMoveItem; now: number; language: string }) {
  const { t } = useTranslation('environments');
  if (item.phase === 'switched') {
    const left = secondsUntil(item.healthUntil, now);
    if (left === null) return null;
    return (
      <p className="text-xs text-muted-foreground">
        {left === 0
          ? t('dataRoot.progress.healthDone')
          : t('dataRoot.progress.healthWindow', { time: formatRemaining(left, language) })}
      </p>
    );
  }
  if (item.phase === 'grace') {
    const left = secondsUntil(item.deleteAfter, now);
    if (left === null) return null;
    return (
      <p className="text-xs text-muted-foreground">
        {left === 0
          ? t('dataRoot.progress.graceDue')
          : t('dataRoot.progress.graceLeft', { time: formatRemaining(left, language) })}
      </p>
    );
  }
  return null;
}

const DELEGATE_STATES = new Set(['pending', 'running', 'done', 'failed']);
/** A plain dotted key: an "ns:key" message would resolve in another namespace, such as the host's own. */
const PLAIN_KEY = /^[A-Za-z0-9_]+(\.[A-Za-z0-9_]+)*$/;

/** A delegate's message is a key in the plugin's namespace when that bundle knows it, and shown as written otherwise. */
function Delegate({ item }: { item: DataRootMoveItem }) {
  const { t, i18n } = useTranslation('environments');
  const reported = item.delegate;
  const message = reported?.message ?? '';
  const known =
    !!item.labelNs && PLAIN_KEY.test(message) && i18n.exists(message, { ns: item.labelNs, nsSeparator: false });
  const failed = item.phase === 'failed' && (item.errorCode ?? '').endsWith('delegate_failed');
  if (!reported && !failed) return null;
  const state = t(
    `dataRoot.progress.delegate.state.${DELEGATE_STATES.has(reported?.state ?? '') ? reported?.state : 'unknown'}`,
  );
  const progress = reported?.progress ?? 0;
  return (
    <div className="mt-1 space-y-0.5 text-xs text-muted-foreground">
      {reported && (
        <p>
          {progress > 0
            ? t('dataRoot.progress.delegate.statusProgress', { state, progress })
            : t('dataRoot.progress.delegate.status', { state })}
        </p>
      )}
      {message !== '' && (
        <p className="break-words">{known ? i18n.t(message, { ns: item.labelNs, nsSeparator: false }) : message}</p>
      )}
      {failed && <p className="text-destructive">{t('dataRoot.progress.delegate.failed')}</p>}
    </div>
  );
}

function ProgressRow({ item, now, language }: { item: DataRootMoveItem; now: number; language: string }) {
  const { t } = useTranslation('environments');
  const kindName = useKindName();
  const cause = (item.errorDetail || '').trim();
  return (
    <li className="rounded-md border border-border bg-card p-3">
      <div className="flex flex-wrap items-center gap-2">
        <span className="font-medium text-foreground">{item.name}</span>
        <Badge variant="outline">{kindName(item.kind, item.labelNs, item.labelKey)}</Badge>
        <Badge variant={ENDED_BAD.has(item.phase) ? 'destructive' : 'secondary'}>{t(phaseLabelKey(item.phase))}</Badge>
        {cause !== '' && <StatusError error={cause} title={t('dataRoot.progress.errorTitle', { name: item.name })} />}
        <span className="ml-auto text-xs text-muted-foreground">{formatBytes(item.bytes)}</span>
      </div>
      <p className="mt-1 font-mono text-xs break-all text-muted-foreground">{item.oldPath}</p>
      {item.errorMessage && <p className="mt-1 text-xs break-words text-destructive">{item.errorMessage}</p>}
      <Delegate item={item} />
      <Countdown item={item} now={now} language={language} />
      <DataRootCopyNotes item={item} />
    </li>
  );
}

function MoveBlock({ move }: { move: DataRootMove }) {
  const { t, i18n } = useTranslation('environments');
  const items = move.items ?? [];
  const counting = items.some((item) => item.phase === 'switched' || item.phase === 'grace');
  const now = useNow(counting);
  const state = KNOWN_STATES.has(move.state) ? move.state : 'unknown';
  return (
    <section className="space-y-3" aria-label={t('dataRoot.progress.title')}>
      <div className="flex flex-wrap items-center gap-2">
        <h3 className="text-sm font-semibold text-foreground">{t('dataRoot.progress.title')}</h3>
        <Badge variant="outline">{t(`dataRoot.progress.state.${state}`)}</Badge>
      </div>
      <p className="text-xs text-muted-foreground">
        {t('dataRoot.progress.route', { from: move.fromRoot, to: move.toRoot })}
      </p>
      {move.pausedReason && move.pausedMessage && <Alert variant="warning" description={move.pausedMessage} />}
      <ul className="space-y-2">
        {items.map((item) => (
          <ProgressRow key={item.id} item={item} now={now} language={i18n.language} />
        ))}
      </ul>
    </section>
  );
}

/** Shows the newest move of the environment, one row per workload; it renders nothing when none ever ran. */
export function DataRootMoveProgress({ envId }: { envId: string }) {
  const { t } = useTranslation('environments');
  const allowed = useCanViewMoves();
  const { data } = useDataRootMoves(envId, allowed);
  if (!allowed) return <Alert variant="info" description={t('dataRoot.manageRequired')} />;
  const latest = data?.[0];
  if (!latest || (latest.items ?? []).length === 0) return null;
  return <MoveBlock move={latest} />;
}
