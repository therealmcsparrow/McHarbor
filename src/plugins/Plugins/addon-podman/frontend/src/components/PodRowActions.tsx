// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import {
  IconFileCode,
  IconPlayerPause,
  IconPlayerPlay,
  IconPlayerStop,
  IconRefresh,
  IconSkull,
  IconTrash,
} from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { usePodAction } from '../hooks/usePodman';
import { PODMAN_PERM } from '../permissions';
import type { Pod } from '../types';
import type { DisruptiveAction } from './PodActionDialog';

type Props = {
  pod: Pod;
  onConfirm: (action: DisruptiveAction) => void;
  onRemove: () => void;
  onGenerate: () => void;
};

export function PodRowActions({ pod, onConfirm, onRemove, onGenerate }: Props) {
  const { t } = useTranslation('podman');
  const run = usePodAction();
  const paused = pod.status.toLowerCase() === 'paused';
  const running = pod.runningCount > 0;
  return (
    <div className="flex justify-end gap-1">
      {running ? (
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label={t('actions.stop', { ns: 'common' })}
          permission={PODMAN_PERM.PODS_MANAGE}
          onClick={() => onConfirm('stop')}
        >
          <IconPlayerStop className="size-4" />
        </Button>
      ) : (
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label={t('actions.start', { ns: 'common' })}
          permission={PODMAN_PERM.PODS_MANAGE}
          disabled={run.isPending}
          onClick={() => run.mutate({ name: pod.name, action: 'start' })}
        >
          <IconPlayerPlay className="size-4" />
        </Button>
      )}
      <Button
        variant="ghost"
        size="icon-sm"
        aria-label={paused ? t('actions.unpause') : t('actions.pause', { ns: 'common' })}
        permission={PODMAN_PERM.PODS_MANAGE}
        disabled={run.isPending || (!running && !paused)}
        onClick={() => run.mutate({ name: pod.name, action: paused ? 'unpause' : 'pause' })}
      >
        <IconPlayerPause className="size-4" />
      </Button>
      <Button
        variant="ghost"
        size="icon-sm"
        aria-label={t('actions.restart', { ns: 'common' })}
        permission={PODMAN_PERM.PODS_MANAGE}
        onClick={() => onConfirm('restart')}
      >
        <IconRefresh className="size-4" />
      </Button>
      <Button
        variant="ghost"
        size="icon-sm"
        aria-label={t('actions.kill', { ns: 'common' })}
        permission={PODMAN_PERM.PODS_MANAGE}
        disabled={!running}
        onClick={() => onConfirm('kill')}
      >
        <IconSkull className="size-4" />
      </Button>
      <Button
        variant="ghost"
        size="icon-sm"
        aria-label={t('kube.generate')}
        permission={PODMAN_PERM.PODS_VIEW}
        onClick={onGenerate}
      >
        <IconFileCode className="size-4" />
      </Button>
      <Button
        variant="ghost"
        size="icon-sm"
        aria-label={t('actions.remove', { ns: 'common' })}
        permission={PODMAN_PERM.PODS_DELETE}
        onClick={onRemove}
      >
        <IconTrash className="size-4" />
      </Button>
    </div>
  );
}
