// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Label } from '@resources/components/ui/Label';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { Switch } from '@resources/components/ui/Switch';
import { Textarea } from '@resources/components/ui/Textarea';
import { useDownKube } from '../hooks/usePodman';
import { PODMAN_PERM } from '../permissions';

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  initialYaml?: string;
  onSuccess?: () => void;
};

export function KubeDownDialog({ open: isOpen, onOpenChange, initialYaml = '', onSuccess }: Props) {
  const { t } = useTranslation('podman');
  const down = useDownKube();
  const [yaml, setYaml] = useState(initialYaml);
  const [force, setForce] = useState(false);
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('kube.downTitle')}
      description={t('kube.downDescription')}
      confirmLabel={t('kube.down')}
      permission={PODMAN_PERM.KUBE_DELETE}
      mutation={down}
      variables={{ yaml, force }}
      softDisabled={yaml.trim() === ''}
      onSuccess={onSuccess}
    >
      <div className="flex flex-col gap-3">
        <Label htmlFor="podman-kube-down-yaml">{t('kube.yamlLabel')}</Label>
        <Textarea
          id="podman-kube-down-yaml"
          className="min-h-[200px] font-mono text-xs"
          value={yaml}
          onChange={(e) => setYaml(e.target.value)}
          placeholder={t('kube.yamlPlaceholder')}
        />
        <div className="flex items-center gap-2">
          <Switch id="podman-kube-down-force" checked={force} onCheckedChange={setForce} />
          <Label htmlFor="podman-kube-down-force">{t('kube.downForce')}</Label>
        </div>
      </div>
    </MutationConfirmDialog>
  );
}
