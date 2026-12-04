// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Textarea } from '@resources/components/ui/Textarea';
import { useGeneratedKube } from '../hooks/usePodman';

type Props = { podName: string | null; onClose: () => void };

export function GenerateKubeDialog({ podName, onClose }: Props) {
  const { t } = useTranslation('podman');
  const kube = useGeneratedKube(podName);
  return (
    <Dialog open={podName !== null} onOpenChange={(next) => !next && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('kube.generateTitle', { name: podName ?? '' })}</DialogTitle>
          <DialogDescription>{t('kube.generateDescription')}</DialogDescription>
        </DialogHeader>
        {kube.isError ? (
          <ErrorState error={kube.error} onRetry={() => void kube.refetch()} />
        ) : (
          <Textarea
            readOnly
            aria-label={t('kube.yamlLabel')}
            className="min-h-[320px] font-mono text-xs"
            value={kube.isLoading ? t('common.loading', { ns: 'common' }) : (kube.data?.yaml ?? '')}
          />
        )}
      </DialogContent>
    </Dialog>
  );
}
