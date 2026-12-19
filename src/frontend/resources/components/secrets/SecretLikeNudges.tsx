// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconLock } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { PERM } from '@core/auth/permissionKeys';
import { secretReference } from '@core/types/secrets';
import { isSecretLike } from '@resources/utils/secret-likeness';
import { isRedactedValue } from '@resources/utils/env-redaction';
import { NewSecretDialog } from './NewSecretDialog';
import type { LinkScope } from './secret-field-registry';

type Entry = { key: string; value: string };

type SecretLikeNudgesProps = {
  entries: Entry[];
  /** Replaces the value of the entry at index with the `${secret:NAME}` reference. */
  onVaulted: (index: number, reference: string) => void;
  allowedScopes?: readonly LinkScope[];
  environmentId?: string;
};

/** The default vault name for a typed variable: its key, made valid for the vault's grammar. */
export function suggestedSecretName(key: string): string {
  let suggested = key
    .toUpperCase()
    .replace(/[^A-Z0-9_]+/g, '_')
    .replace(/^_+|_+$/g, '');
  if (!/^[A-Z]/.test(suggested)) suggested = `V_${suggested}`;
  return suggested.slice(0, 64).replace(/_+$/, '');
}

/**
 * On a create form the value was typed in this browser, so "Move to vault" opens the vault's own
 * create pane prefilled with it; on save the row becomes a `${secret:NAME}` reference.
 */
export function SecretLikeNudges({
  entries,
  onVaulted,
  allowedScopes = ['environment', 'global'],
  environmentId,
}: SecretLikeNudgesProps) {
  const { t } = useTranslation('secrets');
  const [target, setTarget] = useState<number | null>(null);
  const flagged = entries
    .map((entry, index) => ({ ...entry, index }))
    // A masked row's plaintext is on the server; the env tab's own nudge moves it from there.
    .filter(
      (entry) => entry.key.trim() !== '' && !isRedactedValue(entry.value) && isSecretLike(entry.key, entry.value),
    );
  const current = target === null ? undefined : entries[target];

  if (flagged.length === 0 && target === null) return null;

  return (
    <div className="space-y-1">
      {flagged.map((entry) => (
        <p key={entry.index} className="flex flex-wrap items-center gap-2 text-xs text-warning">
          <IconLock className="size-3.5" aria-hidden="true" />
          <span>{t('vaultUx.nudge.looksSecret', { key: entry.key })}</span>
          <Button
            permission={PERM.SECRETS_MANAGE}
            variant="link"
            size="sm"
            className="h-auto p-0 text-xs"
            onClick={() => setTarget(entry.index)}
          >
            {t('vaultUx.nudge.move')}
          </Button>
        </p>
      ))}
      <NewSecretDialog
        open={target !== null && current !== undefined}
        onOpenChange={(next) => !next && setTarget(null)}
        allowedScopes={allowedScopes}
        environmentId={environmentId}
        initialName={current ? suggestedSecretName(current.key) : ''}
        initialValue={current?.value ?? ''}
        onCreated={(secret) => {
          if (target !== null) onVaulted(target, secretReference(secret.name));
          setTarget(null);
        }}
      />
    </div>
  );
}
