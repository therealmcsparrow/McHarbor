// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Alert } from '@resources/components/ui/Alert';

type MoveWarningProps = {
  /** What keeps using the secret after the move: resource names, or secret names in a bulk move. */
  users: string[];
};

/**
 * Shown before a secret moves into a restricted folder. Folder access checks new references and
 * people; what already uses the secret keeps resolving it, so the operator sees which.
 */
export function MoveWarning({ users }: MoveWarningProps) {
  const { t } = useTranslation('secrets');
  if (users.length === 0) return null;
  const shown = users.slice(0, 10);
  return (
    <Alert
      variant="warning"
      title={t('folders.moveWarning.title')}
      description={
        <>
          <p>{t('folders.moveWarning.description', { count: users.length })}</p>
          <ul className="mt-1 list-disc pl-4">
            {shown.map((user) => (
              <li key={user} className="font-mono text-xs">
                {user}
              </li>
            ))}
          </ul>
          {users.length > shown.length && (
            <p>{t('folders.moveWarning.more', { count: users.length - shown.length })}</p>
          )}
        </>
      }
    />
  );
}
