// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@resources/components/ui/Button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { Switch } from '@resources/components/ui/Switch';
import { Textarea } from '@resources/components/ui/Textarea';
import { kubeDefaultPath, kubeTemplate } from '../dataRootDefaults';
import { useDataRootDefault } from '../hooks/useDataRootDefault';
import { usePlayKube } from '../hooks/usePodman';
import { PODMAN_PERM } from '../permissions';
import { DataRootDefaultSwitch } from './DataRootDefaultSwitch';

type Props = { open: boolean; onOpenChange: (open: boolean) => void };

export function KubePlayDialog({ open: isOpen, onOpenChange }: Props) {
  return (
    <Dialog open={isOpen} onOpenChange={onOpenChange}>
      <DialogContent>{isOpen && <KubePlayForm onDone={() => onOpenChange(false)} />}</DialogContent>
    </Dialog>
  );
}

function KubePlayForm({ onDone }: { onDone: () => void }) {
  const { t } = useTranslation('podman');
  const play = usePlayKube();
  const defaults = useDataRootDefault();
  const [replace, setReplace] = useState(false);
  const [choice, setChoice] = useState<boolean | null>(null);
  const [podName, setPodName] = useState('');
  const [containerName, setContainerName] = useState('');
  // null while the YAML still follows the data-root template built from the two names.
  const [edited, setEdited] = useState<string | null>(null);
  const offered = defaults.root !== '';
  const useDefault = offered && defaults.allowed && (choice ?? true);
  const defaultPath = kubeDefaultPath(defaults.root, podName, containerName);
  const yaml = edited ?? (useDefault && defaultPath !== null ? kubeTemplate(podName, containerName, defaultPath) : '');
  return (
    <>
      <DialogHeader>
        <DialogTitle>{t('kube.playTitle')}</DialogTitle>
        <DialogDescription>{t('kube.playDescription')}</DialogDescription>
      </DialogHeader>
      <div className="flex flex-col gap-3">
        {offered && (
          <DataRootDefaultSwitch
            checked={useDefault}
            onCheckedChange={setChoice}
            allowed={defaults.allowed}
            path={defaultPath}
          />
        )}
        {useDefault && edited === null && (
          <div className="grid grid-cols-2 gap-3">
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="podman-kube-play-pod">{t('kube.podNameLabel')}</Label>
              <Input id="podman-kube-play-pod" value={podName} onChange={(e) => setPodName(e.target.value)} />
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="podman-kube-play-container">{t('kube.containerNameLabel')}</Label>
              <Input
                id="podman-kube-play-container"
                value={containerName}
                onChange={(e) => setContainerName(e.target.value)}
              />
            </div>
          </div>
        )}
        <Label htmlFor="podman-kube-play-yaml">{t('kube.yamlLabel')}</Label>
        <Textarea
          id="podman-kube-play-yaml"
          className="min-h-[260px] font-mono text-xs"
          value={yaml}
          onChange={(e) => setEdited(e.target.value)}
          placeholder={t('kube.yamlPlaceholder')}
        />
        <div className="flex items-center gap-2">
          <Switch id="podman-kube-play-replace" checked={replace} onCheckedChange={setReplace} />
          <Label htmlFor="podman-kube-play-replace">{t('kube.replace')}</Label>
        </div>
      </div>
      <DialogFooter>
        <Button variant="outline" onClick={onDone}>
          {t('actions.cancel', { ns: 'common' })}
        </Button>
        <Button
          permission={PODMAN_PERM.KUBE_MANAGE}
          disabled={yaml.trim() === '' || play.isPending}
          onClick={() => play.mutate({ yaml, replace }, { onSuccess: onDone })}
        >
          {t('kube.play')}
        </Button>
      </DialogFooter>
    </>
  );
}
