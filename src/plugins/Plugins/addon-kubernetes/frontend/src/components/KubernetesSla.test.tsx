// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { render } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { KubernetesSla } from './KubernetesSla';

const seen = vi.hoisted(() => ({ props: [] as Record<string, unknown>[], clusters: [] as object[], selected: '' }));
vi.mock('@resources/components/sla/SubjectSlaPanel', () => ({
  SubjectSlaPanel: (props: Record<string, unknown>) => {
    seen.props.push(props);
    return null;
  },
}));
vi.mock('../hooks/useClusters', () => ({ useClusters: () => ({ data: seen.clusters }) }));
vi.mock('../cluster-store', () => ({ useSelectedCluster: () => seen.selected }));

beforeEach(() => {
  seen.props = [];
  seen.selected = '';
  seen.clusters = [
    { id: 'c1', isDefault: false, environmentId: 'e1' },
    { id: 'c2', isDefault: true, environmentId: 'e2' },
  ];
});

describe('SLA targets of a Kubernetes resource', () => {
  it('names the subject as the history does, on the default cluster when none is picked', () => {
    render(<KubernetesSla kind="deployments" uid="u1" />);
    expect(seen.props[0]).toMatchObject({ envId: 'e2', subjectType: 'k8s_deployment', subjectId: 'c2/u1' });
    expect(seen.props[0]?.defaultFor).toBeUndefined();
  });

  it('offers a pod the default for all pods', () => {
    seen.selected = 'c1';
    render(<KubernetesSla kind="pods" uid="u2" />);
    expect(seen.props[0]).toMatchObject({ envId: 'e1', subjectType: 'k8s_pod', subjectId: 'c1/u2' });
    expect(seen.props[0]?.defaultFor).toBeTruthy();
  });

  it('shows nothing for a cluster outside every environment', () => {
    seen.clusters = [{ id: 'c2', isDefault: true, environmentId: '' }];
    render(<KubernetesSla kind="pods" uid="u2" />);
    expect(seen.props).toHaveLength(0);
  });
});
