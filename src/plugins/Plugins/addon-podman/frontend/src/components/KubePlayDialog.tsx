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
import { Label } from '@resources/components/ui/Label';
import { Switch } from '@resources/components/ui/Switch';
import { Textarea } from '@resources/components/ui/Textarea';
import { usePlayKube } from '../hooks/usePodman';
import { PODMAN_PERM } from '../permissions';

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
  const [yaml, setYaml] = useState('');
  const [replace, setReplace] = useState(false);
  return (
    <>
      <DialogHeader>
        <DialogTitle>{t('kube.playTitle')}</DialogTitle>
        <DialogDescription>{t('kube.playDescription')}</DialogDescription>
      </DialogHeader>
      <div className="flex flex-col gap-3">
        <Label htmlFor="podman-kube-play-yaml">{t('kube.yamlLabel')}</Label>
        <Textarea
          id="podman-kube-play-yaml"
          className="min-h-[260px] font-mono text-xs"
          value={yaml}
          onChange={(e) => setYaml(e.target.value)}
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
