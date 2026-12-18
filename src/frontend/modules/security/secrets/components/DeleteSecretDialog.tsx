// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useEffect, useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert } from '@resources/components/ui/Alert';
import { Button } from '@resources/components/ui/Button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { FormField } from '@resources/components/ui/FormField';
import { Input } from '@resources/components/ui/Input';
import { Spinner } from '@resources/components/ui/Spinner';
import { PERM } from '@core/auth/permissionKeys';
import { SecretLinkedInUseError, useDeleteSecret, useSecretReferences } from '@resources/hooks/useSecrets';
import type { Secret, SecretReference } from '../types';
import { SecretReferenceList, isLinkReference } from './SecretReferenceList';

type DeleteSecretDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  secret: Secret | null;
};

function LinkedUsers({ references, id }: { references: SecretReference[]; id?: string }) {
  const { t } = useTranslation('secrets');
  // The Alert is the one role="alert"; wrapping it in a second would announce twice.
  return (
    <div id={id} className="space-y-2">
      <Alert variant="destructive" title={t('delete.linkedTitle', { count: references.length })}>
        {t('delete.linkedBody')}
      </Alert>
      <SecretReferenceList references={references} />
    </div>
  );
}

/**
 * Deleting a secret that something still references breaks that thing's next
 * deploy, so the dialog shows the reference list first and asks the user to
 * type the name before it will force past it.
 */
export function DeleteSecretDialog({ open: isOpen, onOpenChange, secret }: DeleteSecretDialogProps) {
  const { t } = useTranslation('secrets');
  const deleteSecret = useDeleteSecret();
  const { data: references = [], isLoading } = useSecretReferences(isOpen ? (secret?.id ?? null) : null);

  const [typedName, setTypedName] = useState('');
  const { reset } = deleteSecret;
  const [wasOpen, setWasOpen] = useState(isOpen);
  if (wasOpen !== isOpen) {
    setWasOpen(isOpen);
    if (!isOpen) setTypedName('');
  }
  useEffect(() => {
    if (isOpen) reset();
  }, [isOpen, reset]);

  const linkedBy = deleteSecret.error instanceof SecretLinkedInUseError ? deleteSecret.error.usedBy : null;
  // A credential link is never forced past by the server, so only the other references need the typed name.
  const linkRefs = references.filter(isLinkReference);
  const otherRefs = references.filter((reference) => !isLinkReference(reference));
  const blockedByLinks = linkRefs.length > 0;
  const inUse = otherRefs.length > 0;
  const confirmed = !inUse || typedName === secret?.name;
  // Links block the delete outright, so the typed name only matters when nothing links the secret.
  const needsTypedName = inUse && !blockedByLinks;
  const blockedId = useId();
  const confirmId = useId();
  const disabledReasonId = blockedByLinks ? blockedId : needsTypedName && !confirmed ? confirmId : undefined;

  const handleDelete = () => {
    if (!secret || !confirmed || blockedByLinks) return;
    deleteSecret.mutate({ id: secret.id, force: inUse }, { onSuccess: () => onOpenChange(false) });
  };

  return (
    <Dialog open={isOpen} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('delete.title', { name: secret?.name ?? '' })}</DialogTitle>
          <DialogDescription>{t('delete.description')}</DialogDescription>
        </DialogHeader>

        <div className="space-y-3">
          {isLoading ? (
            <div className="flex justify-center py-4">
              <Spinner />
            </div>
          ) : (
            <>
              {blockedByLinks && <LinkedUsers references={linkRefs} id={blockedId} />}
              {inUse && (
                <>
                  <Alert variant="destructive" title={t('delete.inUseTitle', { count: otherRefs.length })}>
                    {t('delete.inUseBody')}
                  </Alert>
                  <SecretReferenceList references={otherRefs} />
                  {needsTypedName && (
                    <div id={confirmId}>
                      <FormField
                        label={t('delete.confirmLabel')}
                        description={t('delete.confirmHint', { name: secret?.name ?? '' })}
                      >
                        <Input
                          variant="outline"
                          value={typedName}
                          onChange={(evt) => setTypedName(evt.target.value)}
                          placeholder={secret?.name}
                        />
                      </FormField>
                    </div>
                  )}
                </>
              )}
              {!blockedByLinks && !inUse && (
                <p className="text-sm text-muted-foreground">{t('delete.notReferenced')}</p>
              )}
            </>
          )}
          {linkedBy && !blockedByLinks && <LinkedUsers references={linkedBy} />}
          {deleteSecret.isError && !linkedBy && (
            <p
              role="alert"
              className="rounded-md border border-destructive/40 bg-destructive/10 p-3 text-xs break-words whitespace-pre-wrap text-destructive"
            >
              {deleteSecret.error.message}
            </p>
          )}
        </div>

        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            {t('actions.cancel', { ns: 'common' })}
          </Button>
          <Button
            permission={PERM.SECRETS_DELETE}
            variant="destructive"
            onClick={handleDelete}
            disabled={!confirmed || blockedByLinks || deleteSecret.isPending || Boolean(secret?.system)}
            aria-describedby={disabledReasonId}
          >
            {t('actions.delete', { ns: 'common' })}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
