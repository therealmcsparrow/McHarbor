// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useEnvironmentStore } from '@resources/stores/environment';
import { SubjectAvailabilityCard } from './SubjectAvailabilityCard';

/** The container Overview tab's availability card; a container's history is keyed by its name. */
export function ContainerAvailabilitySlot({ containerName }: { containerName: string }) {
  const envId = useEnvironmentStore((s) => s.currentId);
  return (
    <SubjectAvailabilityCard
      envId={envId}
      subjectType="container"
      subjectId={containerName}
      titleKey="card.containerTitle"
    />
  );
}

/** The environment Overview's availability card, fed by the connection state. */
export function EnvironmentAvailabilitySlot({ envId }: { envId: string }) {
  return (
    <SubjectAvailabilityCard
      envId={envId}
      subjectType="environment"
      subjectId={envId}
      titleKey="card.environmentTitle"
    />
  );
}
