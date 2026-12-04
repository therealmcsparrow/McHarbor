// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMemo, useState } from 'react';
import { useTranslation, Trans } from 'react-i18next';
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from '@resources/components/ui/Dialog';
import { Button } from '@resources/components/ui/Button';
import { Label } from '@resources/components/ui/Label';
import { Switch } from '@resources/components/ui/Switch';
import { useContainer, useRemoveContainer } from '../hooks/useContainers';
import { useNetworks } from '@resources/hooks/useNetworks';
import { findOrphanedNetworks } from '@core/utils/network';
import { PERM } from '@core/auth/permissionKeys';

type ContainerTarget = {
  id: string;
  name: string;
  image: string;
  imageId: string;
  stackName: string | null;
};

type RemoveContainerDialogProps = {
  container: ContainerTarget | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

export function RemoveContainerDialog({
  container,
  open: isOpen,
  onOpenChange,
  onSuccess,
}: RemoveContainerDialogProps) {
  const { t } = useTranslation('containers');
  const removeMutation = useRemoveContainer();
  const { data: networks = [] } = useNetworks();
  const [removeVolumes, setRemoveVolumes] = useState(false);
  const [removeImage, setRemoveImage] = useState(false);
  const [removeStack, setRemoveStack] = useState(false);
  const [removeNetwork, setRemoveNetwork] = useState(false);

  const { data: inspect } = useContainer(container?.id ?? '');
  const orphans = useMemo(() => (inspect ? findOrphanedNetworks(inspect, networks) : []), [inspect, networks]);
  const hasOrphans = orphans.length > 0;

  // Reset toggles when dialog opens with a new container
  const resetKey = `${isOpen}|${container?.id ?? ''}`;
  const [appliedResetKey, setAppliedResetKey] = useState(resetKey);
  if (appliedResetKey !== resetKey) {
    setAppliedResetKey(resetKey);
    if (isOpen) {
      setRemoveVolumes(false);
      setRemoveImage(false);
      setRemoveStack(false);
      setRemoveNetwork(false);
    }
  }

  if (!container) return null;

  // The orphan list above is for display only: the /remove handler finds the orphaned
  // networks again itself, and a failed image, stack or network cleanup there does not fail the call.
  const handleRemove = () => {
    removeMutation.mutate(
      {
        id: container.id,
        force: true,
        removeVolumes,
        removeImage,
        removeStack: removeStack && container.stackName !== null,
        removeNetwork: removeNetwork && hasOrphans,
      },
      {
        onSuccess: () => {
          onOpenChange(false);
          onSuccess?.();
        },
      },
    );
  };

  return (
    <Dialog open={isOpen} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('removeDialog.title')}</DialogTitle>
          <DialogDescription>
            <Trans
              i18nKey="removeDialog.description"
              ns="containers"
              values={{ name: container.name }}
              components={{ bold: <span className="font-medium text-foreground" /> }}
            />
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-4 px-4 py-3">
          <div className="rounded-lg border border-border bg-muted/30 px-3 py-2 text-xs">
            <div className="flex items-center justify-between">
              <span className="text-muted-foreground">{t('removeDialog.image')}</span>
              <span className="font-mono text-foreground">{container.image}</span>
            </div>
            {container.stackName && (
              <div className="mt-1.5 flex items-center justify-between border-t border-border pt-1.5">
                <span className="text-muted-foreground">{t('removeDialog.stack')}</span>
                <span className="font-mono text-foreground">{container.stackName}</span>
              </div>
            )}
          </div>

          <div className="space-y-3">
            <div className="flex items-center justify-between">
              <Label htmlFor="remove-volumes" className="cursor-pointer">
                <div className="text-sm font-medium">{t('removeDialog.removeVolumes')}</div>
                <div className="text-xs text-muted-foreground">{t('removeDialog.removeVolumesDesc')}</div>
              </Label>
              <Switch id="remove-volumes" checked={removeVolumes} onCheckedChange={setRemoveVolumes} />
            </div>

            <div className="flex items-center justify-between">
              <Label htmlFor="remove-image" className="cursor-pointer">
                <div className="text-sm font-medium">{t('removeDialog.removeImage')}</div>
                <div className="text-xs text-muted-foreground">{t('removeDialog.removeImageDesc')}</div>
              </Label>
              <Switch id="remove-image" checked={removeImage} onCheckedChange={setRemoveImage} />
            </div>

            {container.stackName && (
              <div className="flex items-center justify-between">
                <Label htmlFor="remove-stack" className="cursor-pointer">
                  <div className="text-sm font-medium">{t('removeDialog.removeStack')}</div>
                  <div className="text-xs text-muted-foreground">{t('removeDialog.removeStackDesc')}</div>
                </Label>
                <Switch id="remove-stack" checked={removeStack} onCheckedChange={setRemoveStack} />
              </div>
            )}

            {hasOrphans && (
              <div className="flex items-center justify-between">
                <Label htmlFor="remove-network" className="cursor-pointer">
                  <div className="text-sm font-medium">
                    {orphans.length === 1
                      ? t('removeDialog.removeNetwork')
                      : t('removeDialog.removeNetworkCount', { count: orphans.length })}
                  </div>
                  <div className="text-xs text-muted-foreground">
                    {orphans.length === 1 && orphans[0] ? (
                      <>
                        <span className="font-mono text-foreground">{orphans[0].name}</span>
                        {' — '}
                        {t('removeDialog.removeNetworkDesc')}
                      </>
                    ) : (
                      <>
                        <span className="font-mono text-foreground">
                          {orphans
                            .slice(0, 2)
                            .map((o) => o.name)
                            .join(', ')}
                          {orphans.length > 2 ? `, +${orphans.length - 2}` : ''}
                        </span>
                        {' — '}
                        {t('removeDialog.removeNetworkDesc')}
                      </>
                    )}
                  </div>
                </Label>
                <Switch id="remove-network" checked={removeNetwork} onCheckedChange={setRemoveNetwork} />
              </div>
            )}
          </div>
        </div>

        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            {t('actions.cancel', { ns: 'common' })}
          </Button>
          <Button
            variant="destructive"
            onClick={handleRemove}
            disabled={removeMutation.isPending}
            permission={PERM.CONTAINERS_DELETE}
          >
            {removeMutation.isPending ? t('removeDialog.removing') : t('actions.remove')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
