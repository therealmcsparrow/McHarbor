// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconDeviceFloppy } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { MultiSelect } from '@resources/components/ui/MultiSelect';
import { useSecretsList } from '@resources/hooks/useSecretsList';
import { usePermission } from '@core/auth/usePermission';
import { PERM } from '@core/auth/permissionKeys';
import { useSetAllowedSecrets } from '../../hooks/useStackGitSource';

type AllowedSecretsFieldProps = {
  stackName: string;
  allowed: string[];
};

/** The vault secrets a deploy from the stack's repository may reference; the server checks secrets.use per added secret. */
export function AllowedSecretsField({ stackName, allowed }: AllowedSecretsFieldProps) {
  const { t } = useTranslation('gitops');
  const canManageStack = usePermission(PERM.STACKS_MANAGE);
  const canManageSource = usePermission(PERM.GITOPS_MANAGE);
  const secrets = useSecretsList();
  const save = useSetAllowedSecrets(stackName);
  const saving = useRef(false);
  const [draft, setDraft] = useState<string[]>(allowed);
  const [seededFrom, setSeededFrom] = useState<string[]>(allowed);
  if (seededFrom !== allowed) {
    setSeededFrom(allowed);
    setDraft(allowed);
  }

  const options = useMemo(() => {
    const names = new Set(allowed);
    for (const secret of secrets.data ?? []) {
      if (!secret.system && (secret.scope !== 'stack' || secret.stackName === stackName)) names.add(secret.name);
    }
    return [...names].sort().map((secretName) => ({ value: secretName, label: secretName }));
  }, [allowed, secrets.data, stackName]);

  return (
    <div className="flex flex-col gap-3 rounded-lg border border-border p-4">
      <div className="min-w-0">
        <p className="text-sm font-medium">{t('allowList.title')}</p>
        <p className="text-xs text-muted-foreground">{t('allowList.description')}</p>
        {!(canManageStack && canManageSource) && (
          <p className="mt-1 text-xs text-muted-foreground">{t('allowList.needsKeys')}</p>
        )}
      </div>
      <MultiSelect
        value={draft}
        onChange={setDraft}
        options={options}
        placeholder={t('allowList.placeholder')}
        emptyLabel={t('allowList.empty')}
        ariaLabel={t('allowList.pick')}
        disabled={!canManageSource}
        searchable
        // An ext://<source>/<path> reference is not in the vault list, so it is typed in; the server validates it.
        allowCustom
      />
      <div>
        <Button
          size="sm"
          variant="outline"
          permission={PERM.STACKS_MANAGE}
          disabled={save.isPending || !canManageSource}
          onClick={() => {
            if (saving.current) return;
            saving.current = true;
            save.mutate(draft, {
              onSettled: () => {
                saving.current = false;
              },
            });
          }}
        >
          <IconDeviceFloppy className="h-3.5 w-3.5" />
          {t('allowList.save')}
        </Button>
      </div>
    </div>
  );
}
