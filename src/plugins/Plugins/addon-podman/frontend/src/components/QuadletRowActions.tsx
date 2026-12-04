// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { IconPencil, IconPlayerPlay, IconPlayerStop, IconTrash } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { useQuadletAction } from '../hooks/useQuadlets';
import { PODMAN_PERM } from '../permissions';
import type { QuadletUnit } from '../types';

type Props = {
  unit: QuadletUnit;
  onEdit: () => void;
  onStop: () => void;
  onRemove: () => void;
};

export function QuadletRowActions({ unit, onEdit, onStop, onRemove }: Props) {
  const { t } = useTranslation('podman');
  const run = useQuadletAction();
  const active = unit.activeState === 'active' || unit.activeState === 'activating';
  return (
    <div className="flex justify-end gap-1">
      {active ? (
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label={t('actions.stop', { ns: 'common' })}
          permission={PODMAN_PERM.QUADLETS_MANAGE}
          onClick={onStop}
        >
          <IconPlayerStop className="size-4" />
        </Button>
      ) : (
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label={t('actions.start', { ns: 'common' })}
          permission={PODMAN_PERM.QUADLETS_MANAGE}
          disabled={run.isPending}
          onClick={() => run.mutate({ name: unit.name, action: 'start' })}
        >
          <IconPlayerPlay className="size-4" />
        </Button>
      )}
      <Button
        variant="ghost"
        size="icon-sm"
        aria-label={t('actions.edit', { ns: 'common' })}
        permission={PODMAN_PERM.QUADLETS_MANAGE}
        onClick={onEdit}
      >
        <IconPencil className="size-4" />
      </Button>
      <Button
        variant="ghost"
        size="icon-sm"
        aria-label={t('actions.remove', { ns: 'common' })}
        permission={PODMAN_PERM.QUADLETS_MANAGE}
        onClick={onRemove}
      >
        <IconTrash className="size-4" />
      </Button>
    </div>
  );
}
