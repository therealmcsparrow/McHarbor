// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Alert } from '@resources/components/ui/Alert';
import type { UnavailableParticipant } from '../hooks/useDataRootMove';
import { useKindName } from './DataRootMoveRow';

const FORBIDDEN = 'participant_forbidden';
const UNAVAILABLE = 'participant_unavailable';

/** Plugin participants whose workloads the plan could not list; the rest of the plan stands without them. */
export function DataRootUnavailable({ participants }: { participants: UnavailableParticipant[] }) {
  const { t } = useTranslation('environments');
  const kindName = useKindName();
  if (participants.length === 0) return null;
  return (
    <Alert variant="warning" title={t('dataRoot.move.unavailable.title')}>
      <ul className="space-y-1">
        {participants.map((p) => {
          const reason = p.reason === FORBIDDEN ? FORBIDDEN : UNAVAILABLE;
          const fallback = p.kind.replace(/^plugin:/, '');
          const label = p.labelNs && p.labelKey ? kindName(fallback, p.labelNs, p.labelKey) : fallback;
          return (
            <li key={`${p.kind}:${p.reason}`}>
              {t('dataRoot.move.unavailable.item', {
                name: label,
                reason: t(`dataRoot.move.unavailable.reason.${reason}`),
              })}
            </li>
          );
        })}
      </ul>
    </Alert>
  );
}
