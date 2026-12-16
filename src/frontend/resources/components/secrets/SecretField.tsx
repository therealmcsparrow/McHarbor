// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconKey, IconPlus } from '@tabler/icons-react';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { FormField } from '@resources/components/ui/FormField';
import { Input } from '@resources/components/ui/Input';
import { PasswordInput } from '@resources/components/ui/PasswordInput';
import { Textarea } from '@resources/components/ui/Textarea';
import { useFirstMissingPermission } from '@resources/hooks/useFirstMissingPermission';
import { PERM } from '@core/auth/permissionKeys';
import type { Secret } from '@core/types/secrets';
import { InsertSecretDialog } from './InsertSecretDialog';
import { NewSecretDialog } from './NewSecretDialog';
import { registerSecretField, type LinkScope } from './secret-field-registry';

export type SecretLink = { secretId: string; name: string; version: number; scope: string; missing?: boolean };

/** One edit of the field: a typed own value, a linked secret, or the link removed. */
export type SecretFieldValue = { value?: string; secretId?: string; unlink?: true };

type SecretFieldProps = {
  label: string;
  link: SecretLink | null;
  onChange: (v: SecretFieldValue) => void;
  allowedScopes: LinkScope[];
  environmentId?: string;
  multiline?: boolean;
  disabled?: boolean;
  /** Changing it clears the typed draft and any pending choice, for a parent that resets its form without remounting. */
  resetKey?: string | number;
  /** Replaces the default value placeholder, e.g. to show that an own value is already stored. */
  placeholder?: string;
  /** Offers only link, unlink and create, no value input, for a credential whose typing another form owns. */
  linkOnly?: boolean;
};

const linkOf = (secret: Secret): SecretLink => ({
  secretId: secret.id,
  name: secret.name,
  version: secret.version,
  scope: secret.scope,
});

/**
 * A credential input that holds either a typed value or a link to a vault secret.
 *
 * It knows no module: it reports what the operator did and the parent maps that
 * to its own request fields. The input is marked `data-secret-field` so
 * Shift + right-click links a secret here instead of pasting `${secret:NAME}`.
 */
export function SecretField({
  label,
  link,
  onChange,
  allowedScopes,
  environmentId,
  multiline = false,
  disabled = false,
  resetKey,
  placeholder,
  linkOnly = false,
}: SecretFieldProps) {
  const { t } = useTranslation('secrets');
  const id = useId();
  const [draft, setDraft] = useState('');
  // The secret picked in this session; undefined follows the `link` prop. The parent only learns an id,
  // so the field keeps the name and version to show until a refetch hands the saved link back.
  const [chosen, setChosen] = useState<SecretLink | null | undefined>(undefined);
  const linkKey = link ? `${link.secretId}:${link.version}:${link.missing ? 1 : 0}` : '';
  const [seen, setSeen] = useState({ resetKey, linkKey });
  if (seen.resetKey !== resetKey || seen.linkKey !== linkKey) {
    setSeen({ resetKey, linkKey });
    setDraft('');
    setChosen(undefined);
  }
  const shown = chosen === undefined ? link : chosen;
  const [dialog, setDialog] = useState<'pick' | 'new' | null>(null);
  const inputRef = useRef<HTMLInputElement & HTMLTextAreaElement>(null);
  const onChangeRef = useRef(onChange);
  const scopeKey = allowedScopes.join(',');

  useEffect(() => {
    onChangeRef.current = onChange;
  });

  const choose = (secret: Secret) => {
    setChosen(linkOf(secret));
    onChange({ secretId: secret.id });
  };

  const linked = shown !== null;
  useEffect(() => {
    const node = inputRef.current;
    if (!node || linked) return;
    return registerSecretField(node, {
      allowedScopes: scopeKey.split(',') as LinkScope[],
      link: (secret) => {
        setChosen(linkOf(secret));
        onChangeRef.current({ secretId: secret.id });
      },
    });
  }, [linked, scopeKey, multiline]);

  const onlyGlobal = allowedScopes.every((scope) => scope === 'global');
  const missingForNew = useFirstMissingPermission([
    PERM.SECRETS_MANAGE,
    PERM.SECRETS_USE,
    ...(onlyGlobal ? [PERM.SECRETS_MANAGE_GLOBAL] : []),
  ]);

  if (shown) {
    return (
      <FormField label={label} htmlFor={id}>
        <div className="flex items-center gap-2">
          <Input
            id={id}
            variant="outline"
            value={t('field.linked', { name: shown.name, version: shown.version })}
            disabled
            readOnly
            className="min-w-0 flex-1 font-mono"
          />
          {shown.missing && <Badge variant="destructive">{t('field.missing')}</Badge>}
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={disabled}
            onClick={() => {
              setDraft('');
              setChosen(null);
              // A pick made this session over a field with no saved link has nothing to unlink on the server.
              onChange(link ? { unlink: true } : { value: '' });
            }}
          >
            {t('field.unlink')}
          </Button>
        </div>
        {shown.missing && <p className="text-xs text-danger">{t('field.missingHint')}</p>}
      </FormField>
    );
  }

  const handleDraft = (next: string) => {
    setDraft(next);
    onChange({ value: next });
  };

  return (
    <FormField label={label} htmlFor={linkOnly ? undefined : id}>
      {linkOnly ? null : multiline ? (
        <Textarea
          id={id}
          ref={inputRef}
          data-secret-field=""
          variant="outline"
          value={draft}
          disabled={disabled}
          placeholder={placeholder ?? t('field.valuePlaceholder')}
          onChange={(evt) => handleDraft(evt.target.value)}
        />
      ) : (
        <PasswordInput
          id={id}
          ref={inputRef}
          data-secret-field=""
          value={draft}
          disabled={disabled}
          autoComplete="new-password"
          placeholder={placeholder ?? t('field.valuePlaceholder')}
          onChange={(evt) => handleDraft(evt.target.value)}
        />
      )}
      <div className="flex flex-wrap gap-2">
        <Button
          type="button"
          variant="outline"
          size="sm"
          permission={PERM.SECRETS_USE}
          aria-label={linkOnly ? t('field.fromVaultFor', { label }) : undefined}
          disabled={disabled}
          onClick={() => setDialog('pick')}
        >
          <IconKey className="size-4" />
          {t('field.fromVault')}
        </Button>
        <Button
          type="button"
          variant="outline"
          size="sm"
          permission={missingForNew ?? PERM.SECRETS_MANAGE}
          aria-label={linkOnly ? t('field.newSecretFor', { label }) : undefined}
          disabled={disabled}
          onClick={() => setDialog('new')}
        >
          <IconPlus className="size-4" />
          {t('field.newSecret')}
        </Button>
      </div>

      <InsertSecretDialog
        open={dialog === 'pick'}
        onOpenChange={(next) => setDialog(next ? 'pick' : null)}
        onSelect={(_reference, secret) => choose(secret)}
        allowedScopes={allowedScopes}
        linking
      />
      <NewSecretDialog
        open={dialog === 'new'}
        onOpenChange={(next) => setDialog(next ? 'new' : null)}
        allowedScopes={allowedScopes}
        environmentId={environmentId}
        onCreated={(secret) => choose(secret)}
      />
    </FormField>
  );
}
