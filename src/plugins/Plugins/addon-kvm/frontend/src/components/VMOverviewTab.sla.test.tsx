// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { TooltipProvider } from '@resources/components/ui/Tooltip';
import type { VM } from '../types';
import { VMOverviewTab } from './VMOverviewTab';

const seen = vi.hoisted(() => ({ props: [] as Record<string, unknown>[] }));
vi.mock('@resources/components/sla/SubjectSlaPanel', () => ({
  SubjectSlaPanel: (props: Record<string, unknown>) => {
    seen.props.push(props);
    return null;
  },
}));
vi.mock('./VMMetricsSection', () => ({ VMMetricsSection: () => null }));
vi.mock('./HostFeatureGate', () => ({ MachineTypeWarning: () => null }));

const show = (over: Partial<VM>) => {
  seen.props = [];
  const vm = { id: 'v1', environmentId: 'e1', name: 'web', state: 'stopped', ...over } as VM;
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { enabled: false } } })}>
      <TooltipProvider>
        <VMOverviewTab vm={vm} />
      </TooltipProvider>
    </QueryClientProvider>,
  );
};

describe('SLA targets of a virtual machine', () => {
  it('names the machine as backend/availability.go records it', () => {
    show({});
    expect(seen.props[0]).toMatchObject({ envId: 'e1', subjectType: 'vm', subjectId: 'vm/v1' });
  });

  it('offers none for a template, which never runs', () => {
    show({ isTemplate: true });
    expect(seen.props).toHaveLength(0);
  });
});
