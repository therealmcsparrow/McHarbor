// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { StatusError } from '@resources/components/ui/StatusError';
import { formatDate } from '@resources/utils/format';
import { useDataRootMove } from '../../hooks/useDataRootMove';
import type { DataRootMoveStatus } from '../../types';

interface DataRootMoveNoticeProps {
  envId: string;
}

function GuestList({ heading, guests }: { heading: string; guests: string[] }) {
  return (
    <div className="space-y-1">
      <p className="text-xs text-foreground">{heading}</p>
      <ul className="flex flex-wrap gap-1.5">
        {guests.map((id) => (
          <li
            key={id}
            className="rounded border border-border bg-muted px-1.5 py-0.5 font-mono text-[11px] text-foreground"
          >
            {id}
          </li>
        ))}
      </ul>
    </div>
  );
}

function headline(move: DataRootMoveStatus): string | undefined {
  if (move.phase === 'kept' || move.phase === 'rolled_back' || move.phase === 'refused') {
    return `dataRoot.move.reason.${move.reason || 'copy_failed'}`;
  }
  if (move.phase === 'switched') {
    return move.guestsToStart.length > 0 ? 'dataRoot.move.phase.guestsToStart' : 'dataRoot.move.phase.healthWindow';
  }
  return `dataRoot.move.phase.${move.phase}`;
}

/** The compute half of a data-root move this plugin runs as the host's delegate. */
export function DataRootMoveNotice({ envId }: DataRootMoveNoticeProps) {
  const { t } = useTranslation('compute');
  const { data } = useDataRootMove(envId);
  if (!data || !data.phase || data.phase === 'idle') return null;

  const failed = data.state === 'failed' || data.phase === 'kept';
  const key = headline(data);
  return (
    <div className="space-y-2 rounded-md border border-border p-3">
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0 space-y-0.5">
          <p className="text-xs font-medium text-foreground">{t('hosts.roots.dataRootMove.title')}</p>
          {key && <p className={failed ? 'text-xs text-destructive' : 'text-xs text-muted-foreground'}>{t(key)}</p>}
        </div>
        <StatusError error={data.error} />
      </div>
      {data.phase === 'copying' && (
        <p className="text-xs text-muted-foreground">
          {t('hosts.roots.dataRootMove.progress', { percent: data.progress })}
        </p>
      )}
      {data.phase === 'switched' && data.guestsToStart.length > 0 && (
        <GuestList heading={t('hosts.roots.dataRootMove.startGuests')} guests={data.guestsToStart} />
      )}
      {data.phase === 'grace' && data.deleteAfter && (
        <p className="text-xs text-muted-foreground">
          {t('hosts.roots.dataRootMove.deleteAfter', { date: formatDate(data.deleteAfter) })}
        </p>
      )}
      {data.phase === 'rolled_back' && data.stoppedGuests.length > 0 && (
        <GuestList heading={t('hosts.roots.dataRootMove.startGuestsOld')} guests={data.stoppedGuests} />
      )}
    </div>
  );
}
