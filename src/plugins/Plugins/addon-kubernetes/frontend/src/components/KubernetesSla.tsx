// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { SubjectSlaPanel } from '@resources/components/sla/SubjectSlaPanel';
import { useSelectedCluster } from '../cluster-store';
import { useClusters } from '../hooks/useClusters';
import type { ActionsKind } from './KubernetesActionsCell';

/** The SLA targets of a pod or deployment. A cluster outside every environment records no history, so it has none. */
export function KubernetesSla({ kind, uid }: { kind: ActionsKind; uid: string }) {
  const { t } = useTranslation('kubernetes');
  const selected = useSelectedCluster();
  const { data: clusters = [] } = useClusters();
  const cluster = clusters.find((c) => (selected ? c.id === selected : c.isDefault));
  if (!uid || !cluster?.environmentId) return null;
  const isPod = kind === 'pods';
  return (
    <SubjectSlaPanel
      envId={cluster.environmentId}
      subjectType={isPod ? 'k8s_pod' : 'k8s_deployment'}
      // Must match the subject id backend/availability.go records.
      subjectId={`${cluster.id}/${uid}`}
      defaultFor={isPod ? t('availability.pod') : undefined}
      framed
    />
  );
}
