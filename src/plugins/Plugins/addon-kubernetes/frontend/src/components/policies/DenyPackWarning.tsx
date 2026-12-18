// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Alert } from '@resources/components/ui/Alert';
import type { PolicyPreview } from '../../policy-types';

/**
 * What a default-deny pack cuts, said before it is applied: the pack, the pods it reaches,
 * the traffic that stops and the network-plugin caveat.
 */
export function DenyPackWarning({ preview }: { preview: PolicyPreview }) {
  const { t } = useTranslation('kubernetes');
  const ignoring = preview.cni.filter((c) => !c.enforcesPolicy);
  let found: string;
  if (preview.cniUnknown) found = t('policies.cni.unknown');
  else if (preview.cni.length === 0) found = t('policies.cni.none');
  else found = t('policies.cni.detected', { names: preview.cni.map((c) => c.name).join(', ') });
  const cut =
    preview.pack === 'default-deny-egress'
      ? t('policies.confirm.denyEgress', { namespace: preview.namespace })
      : t('policies.confirm.denyIngress', { namespace: preview.namespace });

  return (
    <div className="flex flex-col gap-2">
      <p className="text-muted-foreground">{t(`policies.packs.${preview.pack}.description`)}</p>
      <Alert variant="destructive" description={cut} />
      <p>{t('policies.confirm.affectedPods', { count: preview.pods, namespace: preview.namespace })}</p>
      <Alert variant={ignoring.length > 0 ? 'warning' : 'info'} title={t('policies.cni.title')}>
        <p className="text-sm">{t('policies.cni.caveat')}</p>
        <p className="text-sm">{found}</p>
        {ignoring.map((c) => (
          <p key={c.name} className="text-sm">
            {t('policies.cni.ignores', { name: c.name })}
          </p>
        ))}
        <p className="text-xs opacity-80">{t('policies.cni.heuristic')}</p>
      </Alert>
    </div>
  );
}
