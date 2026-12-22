// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@resources/components/ui/Button';
import { Checkbox } from '@resources/components/ui/Checkbox';
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@resources/components/ui/Dialog';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { PERM } from '@core/auth/permissionKeys';
import type { CreateAPIKeyResult } from '../hooks/useAPIKeys';
import { ON_BEHALF_SCOPES, useCreateOnBehalfKey } from '../hooks/useOnBehalfKeys';

type OnBehalfKeyDialogProps = {
  userId: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCreated: (result: CreateAPIKeyResult) => void;
};

/** Mints an on-behalf approval key: a name and the two approvals permissions, nothing else. */
export function OnBehalfKeyDialog({ userId, open: isOpen, onOpenChange, onCreated }: OnBehalfKeyDialogProps) {
  const { t } = useTranslation('security');
  const create = useCreateOnBehalfKey(userId);
  const [keyName, setKeyName] = useState('');
  const [scopes, setScopes] = useState<string[]>([...ON_BEHALF_SCOPES]);

  const toggle = (scope: string) =>
    setScopes((prev) => (prev.includes(scope) ? prev.filter((s) => s !== scope) : [...prev, scope]));

  const submit = () =>
    create.mutate(
      { name: keyName.trim(), scopes },
      {
        onSuccess: (result) => {
          setKeyName('');
          setScopes([...ON_BEHALF_SCOPES]);
          onCreated(result);
          create.reset();
        },
      },
    );

  return (
    <Dialog open={isOpen} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-md">
        <DialogHeader>
          <DialogTitle>{t('onBehalf.createKey')}</DialogTitle>
        </DialogHeader>
        <div className="space-y-4">
          <p className="text-sm text-muted-foreground">{t('onBehalf.keyHint')}</p>
          <div className="space-y-2">
            <Label htmlFor="on-behalf-key-name">{t('apiKeys.name')}</Label>
            <Input id="on-behalf-key-name" value={keyName} onChange={(e) => setKeyName(e.target.value)} />
          </div>
          <fieldset className="space-y-2">
            <legend className="text-sm font-medium">{t('onBehalf.scopes')}</legend>
            {ON_BEHALF_SCOPES.map((scope) => (
              <div key={scope} className="flex items-center gap-2">
                <Checkbox
                  id={`on-behalf-${scope}`}
                  checked={scopes.includes(scope)}
                  onCheckedChange={() => toggle(scope)}
                />
                <Label htmlFor={`on-behalf-${scope}`} className="font-mono text-xs">
                  {scope}
                </Label>
              </div>
            ))}
          </fieldset>
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            {t('actions.cancel', { ns: 'common' })}
          </Button>
          <Button
            permission={PERM.APPROVALS_DECIDE}
            disabled={keyName.trim() === '' || scopes.length === 0 || create.isPending}
            onClick={submit}
          >
            {t('actions.create', { ns: 'common' })}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
