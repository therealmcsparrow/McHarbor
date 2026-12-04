// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { usePodAction } from '../hooks/usePodman';
import { PODMAN_PERM } from '../permissions';

/** The pod actions that interrupt running containers, so they are confirmed first. */
export type DisruptiveAction = 'stop' | 'restart' | 'kill';

type Props = {
  podName: string;
  action: DisruptiveAction;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

const COPY = {
  stop: { title: 'confirm.stopTitle', description: 'confirm.stopDescription', label: 'actions.stop' },
  restart: { title: 'confirm.restartTitle', description: 'confirm.restartDescription', label: 'actions.restart' },
  kill: { title: 'confirm.killTitle', description: 'confirm.killDescription', label: 'actions.kill' },
} as const;

export function PodActionDialog({ podName, action, open: isOpen, onOpenChange, onSuccess }: Props) {
  const { t } = useTranslation('podman');
  const run = usePodAction();
  const copy = COPY[action];
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t(copy.title, { name: podName })}
      description={t(copy.description, { name: podName })}
      confirmLabel={t(copy.label, { ns: 'common' })}
      variant={action === 'restart' ? 'caution' : 'destructive'}
      permission={PODMAN_PERM.PODS_MANAGE}
      mutation={run}
      variables={{ name: podName, action }}
      onSuccess={onSuccess}
    />
  );
}
