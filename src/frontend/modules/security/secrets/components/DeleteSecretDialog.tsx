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
import { usePermission } from '@core/auth/usePermission';
import {
  SecretLinkedInUseError,
  SecretLiveInUseError,
  useDeleteSecret,
  useSecretImpact,
  useSecretReferences,
} from '@resources/hooks/useSecrets';
import type { Secret, SecretReference } from '../types';
import { SecretReferenceList, isLinkReference } from './SecretReferenceList';
import { LiveReferenceList } from './LiveReferenceList';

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
 * A credential link blocks the delete outright. A live reference (a stack, container or workflow
 * that still exists and resolves the secret) blocks a normal delete too; an administrator with
 * secrets.manage_global may force past it after typing the name, and the server audits that at
 * warning. References to resources that are gone never block: the delete prunes them.
 */
export function DeleteSecretDialog({ open: isOpen, onOpenChange, secret }: DeleteSecretDialogProps) {
  const { t } = useTranslation('secrets');
  const deleteSecret = useDeleteSecret();
  const canForce = usePermission(PERM.SECRETS_MANAGE_GLOBAL);
  const secretId = isOpen ? (secret?.id ?? null) : null;
  const { data: references = [], isLoading: refsLoading } = useSecretReferences(secretId);
  const { data: impact, isLoading: impactLoading } = useSecretImpact(secretId);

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
  const liveRefusal = deleteSecret.error instanceof SecretLiveInUseError ? deleteSecret.error : null;
  const linkRefs = references.filter(isLinkReference);
  const resources = (impact?.resources ?? []).filter((resource) => !resource.resourceType.startsWith('link:'));
  const live = liveRefusal?.usedBy.length ? liveRefusal.usedBy : resources.filter((resource) => !resource.missing);
  const missingCount = resources.filter((resource) => resource.missing).length;

  const blockedByLinks = linkRefs.length > 0;
  const blockedByLive = live.length > 0;
  const forceOffered = blockedByLive && !blockedByLinks && canForce;
  const confirmed = !blockedByLive || (forceOffered && typedName === secret?.name);
  const blockedId = useId();
  const liveId = useId();
  const confirmId = useId();
  const disabledReasonId = blockedByLinks
    ? blockedId
    : blockedByLive && !forceOffered
      ? liveId
      : forceOffered && !confirmed
        ? confirmId
        : undefined;

  const handleDelete = () => {
    if (!secret || !confirmed || blockedByLinks || deleteSecret.isPending) return;
    deleteSecret.mutate({ id: secret.id, force: blockedByLive }, { onSuccess: () => onOpenChange(false) });
  };

  const loading = refsLoading || impactLoading;

  return (
    <Dialog open={isOpen} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('delete.title', { name: secret?.name ?? '' })}</DialogTitle>
          <DialogDescription>{t('delete.description')}</DialogDescription>
        </DialogHeader>

        <div className="space-y-3">
          {loading ? (
            <div className="flex justify-center py-4">
              <Spinner />
            </div>
          ) : (
            <>
              {blockedByLinks && <LinkedUsers references={linkRefs} id={blockedId} />}
              {blockedByLive && (
                <div id={liveId} className="space-y-2">
                  <Alert variant="destructive" title={t('vaultUx.delete.liveTitle', { count: live.length })}>
                    {forceOffered ? t('vaultUx.delete.liveBodyAdmin') : t('vaultUx.delete.liveBody')}
                  </Alert>
                  <LiveReferenceList resources={live} />
                </div>
              )}
              {forceOffered && (
                <div id={confirmId}>
                  <FormField
                    label={t('delete.confirmLabel')}
                    description={t('vaultUx.delete.forceHint', { name: secret?.name ?? '' })}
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
              {missingCount > 0 && (
                <p className="text-sm text-muted-foreground">{t('vaultUx.delete.missing', { count: missingCount })}</p>
              )}
              {!blockedByLinks && !blockedByLive && missingCount === 0 && (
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
