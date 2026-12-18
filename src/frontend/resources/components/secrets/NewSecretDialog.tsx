// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@resources/components/ui/Dialog';
import type { Secret } from '@core/types/secrets';
import { NewSecretPane, narrowestScope } from './NewSecretPane';
import type { LinkScope } from './secret-field-registry';

type NewSecretDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  allowedScopes: readonly LinkScope[];
  environmentId?: string;
  needsUse?: boolean;
  initialName?: string;
  initialValue?: string;
  onCreated: (secret: Secret) => void;
};

/** Hosts the new-secret pane for pickers that have no dialog of their own. */
export function NewSecretDialog({
  open: isOpen,
  onOpenChange,
  allowedScopes,
  environmentId,
  needsUse,
  initialName,
  initialValue,
  onCreated,
}: NewSecretDialogProps) {
  const { t } = useTranslation('secrets');

  return (
    <Dialog open={isOpen} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('create.title')}</DialogTitle>
          <DialogDescription>{t('create.description')}</DialogDescription>
        </DialogHeader>
        <NewSecretPane
          defaultScope={narrowestScope(allowedScopes)}
          allowedScopes={allowedScopes}
          environmentId={environmentId}
          needsUse={needsUse}
          initialName={initialName}
          initialValue={initialValue}
          onCancel={() => onOpenChange(false)}
          onCreated={(secret) => {
            onCreated(secret);
            onOpenChange(false);
          }}
        />
      </DialogContent>
    </Dialog>
  );
}
