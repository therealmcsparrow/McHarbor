// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router';
import { PERM } from '@core/auth/permissionKeys';
import { Alert } from '@resources/components/ui/Alert';
import { Button } from '@resources/components/ui/Button';
import { ConfirmDialog } from '@resources/components/ui/ConfirmDialog';
import { useDeployImported, useDiscardImport } from '../hooks/useImports';

type DialogProps = { isOpen: boolean; onOpenChange: (next: boolean) => void; onSuccess: () => void };

/** Discarding purges the session's staged files and credentials; it asks first and stays open on failure. */
export function DiscardDialog({
  sessionId,
  envId = '',
  isOpen,
  onOpenChange,
  onSuccess,
}: DialogProps & { sessionId: string; envId?: string }) {
  const { t } = useTranslation('importer');
  const discard = useDiscardImport(envId);
  return (
    <ConfirmDialog
      open={isOpen}
      onOpenChange={(next) => {
        if (!next) discard.reset();
        onOpenChange(next);
      }}
      title={t('review.discardTitle')}
      description={t('review.discardDescription')}
      confirmLabel={t('review.discard')}
      variant="destructive"
      permission={PERM.IMPORTS_MANAGE}
      permissionEnvironmentId={envId || undefined}
      loading={discard.isPending}
      onConfirm={() => {
        if (discard.isPending) return;
        discard.mutate(sessionId, {
          onSuccess: () => {
            onOpenChange(false);
            onSuccess();
          },
        });
      }}
    >
      {discard.isError && <Alert variant="destructive" description={discard.error.message} />}
    </ConfirmDialog>
  );
}

export function DiscardButton({ sessionId, envId }: { sessionId: string; envId: string }) {
  const { t } = useTranslation('importer');
  const navigate = useNavigate();
  const [dialogOpen, setDialogOpen] = useState(false);
  return (
    <>
      <Button
        variant="outline"
        permission={PERM.IMPORTS_MANAGE}
        permissionEnvironmentId={envId || undefined}
        onClick={() => setDialogOpen(true)}
      >
        {t('review.discard')}
      </Button>
      <DiscardDialog
        sessionId={sessionId}
        envId={envId}
        isOpen={dialogOpen}
        onOpenChange={setDialogOpen}
        onSuccess={() => void navigate('/stacks/import')}
      />
    </>
  );
}

type DeployTarget = { name: string; envId: string };
type DeployText = { title: string; description: string };

/** Deploys imported stacks through the stack deploy route, which keeps its own gate and audit. */
export function DeployDialog({
  stacks,
  title,
  description,
  isOpen,
  onOpenChange,
  onSuccess,
}: DialogProps & DeployText & { stacks: DeployTarget[] }) {
  const { t } = useTranslation('importer');
  const deploy = useDeployImported();
  const envId = stacks.length === 1 ? stacks[0]?.envId : undefined;
  return (
    <ConfirmDialog
      open={isOpen}
      onOpenChange={(next) => {
        if (!next) deploy.reset();
        onOpenChange(next);
      }}
      title={title}
      description={description}
      confirmLabel={t('review.deploy')}
      variant="caution"
      permission={PERM.STACKS_MANAGE}
      permissionEnvironmentId={envId}
      loading={deploy.isPending}
      onConfirm={() => {
        if (deploy.isPending) return;
        deploy.mutate(stacks, {
          onSuccess: () => {
            onOpenChange(false);
            onSuccess();
          },
        });
      }}
    >
      {deploy.isError && <Alert variant="destructive" description={deploy.error.message} />}
    </ConfirmDialog>
  );
}

/** A row button deploys one stack; the bulk button deploys every imported stack, one after the other. */
export function DeployButton({
  stacks,
  label,
  ariaLabel,
  title,
  description,
}: DeployText & { stacks: DeployTarget[]; label: string; ariaLabel?: string }) {
  const [dialogOpen, setDialogOpen] = useState(false);
  const single = stacks.length === 1;
  return (
    <>
      <Button
        size={single ? 'sm' : 'default'}
        variant={single ? 'outline' : 'default'}
        permission={PERM.STACKS_MANAGE}
        permissionEnvironmentId={single ? stacks[0]?.envId : undefined}
        disabled={stacks.length === 0}
        aria-label={ariaLabel}
        onClick={() => setDialogOpen(true)}
      >
        {label}
      </Button>
      <DeployDialog
        stacks={stacks}
        title={title}
        description={description}
        isOpen={dialogOpen}
        onOpenChange={setDialogOpen}
        onSuccess={() => undefined}
      />
    </>
  );
}
