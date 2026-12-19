// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeAll, describe, expect, it, vi } from 'vitest';
import { describeDestructiveDialog } from '../destructive';
import { i18n } from '../i18n';
import { grantPermissions } from '../permissions';
import { renderWithProviders } from '../render';
import { server } from '../server';
import policiesBundle from '../../../plugins/Plugins/addon-kubernetes/i18n/en/policies.json';
import { ApplyPackConfirmDialog } from '../../../plugins/Plugins/addon-kubernetes/frontend/src/components/policies/ApplyPackConfirmDialog';
import { RevertPackDialog } from '../../../plugins/Plugins/addon-kubernetes/frontend/src/components/policies/RevertPackDialog';
import { PoliciesPage } from '../../../plugins/Plugins/addon-kubernetes/frontend/src/pages/PoliciesPage';
import type {
  PolicyAssignment,
  PolicyOverview,
  PolicyPreview,
} from '../../../plugins/Plugins/addon-kubernetes/frontend/src/policy-types';

const APPLY_PATH = '*/api/kubernetes/policies/apply';

beforeAll(() => {
  i18n.addResourceBundle('en', 'kubernetes', policiesBundle, true, true);
});

const base: PolicyPreview = {
  namespace: 'shop',
  pack: 'pss-baseline',
  kind: 'pss',
  enforces: 'baseline',
  labels: { 'pod-security.kubernetes.io/enforce': 'baseline' },
  warnings: [],
  violations: [],
  refused: false,
  needsAcknowledge: false,
  version: 'v1.30',
  denies: false,
  pods: 2,
  truncated: false,
  cni: [],
  cniUnknown: false,
  token: 'tok-1',
};

const denyEgress: PolicyPreview = {
  ...base,
  pack: 'default-deny-egress',
  kind: 'netpol',
  enforces: undefined,
  labels: undefined,
  objects: ['mcharbor-pack-default-deny-egress-1', 'mcharbor-pack-default-deny-egress-2'],
  denies: true,
  needsAcknowledge: true,
  pods: 7,
  cni: [{ name: 'Flannel', enforcesPolicy: false }],
  token: 'tok-deny',
};

// Enforcing over violating pods is the destructive apply. The typed namespace is pre-filled
// so the four assertions reach the confirm; the typed gate itself is tested below.
describeDestructiveDialog({
  name: 'ApplyPackConfirmDialog (enforce over violations)',
  method: 'post',
  path: APPLY_PATH,
  permission: 'kubernetes.policy.manage',
  confirmLabel: 'Apply',
  body: {
    namespace: 'shop',
    pack: 'pss-baseline',
    previewToken: 'tok-1',
    acknowledgeViolations: true,
    confirmNamespace: 'shop',
  },
  render: ({ onOpenChange, onSuccess }) => (
    <ApplyPackConfirmDialog
      preview={{ ...base, needsAcknowledge: true, violations: [{ pod: 'bad', checks: [{ reason: 'privileged' }] }] }}
      initialTyped="shop"
      open
      onOpenChange={onOpenChange}
      onSuccess={onSuccess}
    />
  ),
});

const pssAssignment: PolicyAssignment = {
  id: 'a1',
  clusterId: 'c1',
  namespace: 'shop',
  kind: 'pss',
  pack: 'pss-baseline',
  state: 'applied',
  labels: { 'pod-security.kubernetes.io/enforce': 'baseline' },
  appliedBy: 'alice',
  appliedAt: '2026-12-18T10:00:00Z',
  updatedAt: '2026-12-18T10:00:00Z',
};

describeDestructiveDialog({
  name: 'RevertPackDialog',
  method: 'post',
  path: '*/api/kubernetes/policies/revert',
  permission: 'kubernetes.policy.manage',
  confirmLabel: 'Revert',
  body: { namespace: 'shop', kind: 'pss' },
  render: ({ onOpenChange, onSuccess }) => (
    <RevertPackDialog
      namespace="shop"
      assignments={[pssAssignment]}
      open
      onOpenChange={onOpenChange}
      onSuccess={onSuccess}
    />
  ),
});

function captureApply() {
  const calls = vi.fn();
  server.use(
    http.post(APPLY_PATH, async ({ request }) => {
      calls(await request.json());
      return HttpResponse.json({ success: true, data: {} });
    }),
  );
  return calls;
}

describe('ApplyPackConfirmDialog typed confirm', () => {
  it('keeps Apply disabled until the namespace is typed, then acknowledges the violations', async () => {
    grantPermissions(['kubernetes.policy.manage']);
    const calls = captureApply();
    const user = userEvent.setup();
    const preview: PolicyPreview = {
      ...base,
      needsAcknowledge: true,
      violations: [{ pod: 'bad', checks: [{ reason: 'privileged' }] }],
    };
    renderWithProviders(<ApplyPackConfirmDialog preview={preview} open onOpenChange={vi.fn()} />);
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText(/1 running pods violate Baseline/)).toBeInTheDocument();
    const apply = within(dialog).getByRole('button', { name: 'Apply' });
    expect(apply).toBeDisabled();
    await user.type(within(dialog).getByLabelText('Type shop to confirm'), 'sho');
    expect(apply).toBeDisabled();
    await user.type(within(dialog).getByLabelText('Type shop to confirm'), 'p');
    expect(apply).toBeEnabled();
    await user.click(apply);
    await waitFor(() => expect(calls).toHaveBeenCalledTimes(1));
    expect(calls).toHaveBeenCalledWith({
      namespace: 'shop',
      pack: 'pss-baseline',
      previewToken: 'tok-1',
      acknowledgeViolations: true,
      confirmNamespace: 'shop',
    });
  });

  it('asks for no typed name when nothing violates, and sends no acknowledgement', async () => {
    grantPermissions(['kubernetes.policy.manage']);
    const calls = captureApply();
    const user = userEvent.setup();
    renderWithProviders(<ApplyPackConfirmDialog preview={base} open onOpenChange={vi.fn()} />);
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).queryByRole('textbox')).not.toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Apply' }));
    await waitFor(() => expect(calls).toHaveBeenCalledTimes(1));
    expect(calls).toHaveBeenCalledWith({ namespace: 'shop', pack: 'pss-baseline', previewToken: 'tok-1' });
  });

  it('spells out what a default-deny egress cuts, with the CNI caveat, and needs the typed namespace', async () => {
    grantPermissions(['kubernetes.policy.manage']);
    const calls = captureApply();
    const user = userEvent.setup();
    renderWithProviders(<ApplyPackConfirmDialog preview={denyEgress} open onOpenChange={vi.fn()} />);
    const dialog = await screen.findByRole('dialog');
    expect(
      within(dialog).getByText(/to the Kubernetes API server, to other namespaces and to external hosts will be cut/),
    ).toBeInTheDocument();
    expect(within(dialog).getByText('7 running pods in shop are affected.')).toBeInTheDocument();
    expect(within(dialog).getByText(/except DNS to the cluster DNS pods in kube-system/)).toBeInTheDocument();
    expect(within(dialog).getByText(/Flannel does not enforce NetworkPolicy/)).toBeInTheDocument();
    const apply = within(dialog).getByRole('button', { name: 'Apply' });
    expect(apply).toBeDisabled();
    await user.type(within(dialog).getByLabelText('Type shop to confirm'), 'shop');
    await user.click(apply);
    await waitFor(() => expect(calls).toHaveBeenCalledTimes(1));
    expect(calls).toHaveBeenCalledWith({
      namespace: 'shop',
      pack: 'default-deny-egress',
      previewToken: 'tok-deny',
      acknowledgeViolations: true,
      confirmNamespace: 'shop',
    });
  });

  it('sends nothing for a pack refused on a system namespace', async () => {
    grantPermissions(['kubernetes.policy.manage']);
    const calls = captureApply();
    const onOpenChange = vi.fn();
    const user = userEvent.setup();
    renderWithProviders(
      <ApplyPackConfirmDialog
        preview={{ ...base, namespace: 'kube-system', refused: true }}
        open
        onOpenChange={onOpenChange}
      />,
    );
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText(/could lock the cluster out/)).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Apply' }));
    await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
    expect(calls).not.toHaveBeenCalled();
  });
});

describe('PoliciesPage', () => {
  const overview: PolicyOverview = {
    clusterId: 'c1',
    version: 'v1.30',
    target: 'restricted',
    cni: [{ name: 'Flannel', enforcesPolicy: false }],
    cniUnknown: false,
    truncated: false,
    namespaces: [
      {
        name: 'shop',
        system: false,
        labels: {},
        pods: 1,
        level: 'privileged',
        currentLevel: 'privileged',
        currentViolations: [],
        targetViolations: [{ pod: 'bad', checks: [{ reason: 'privileged' }] }],
        coverage: { ingressDefaultDeny: false, egressDefaultDeny: false },
        packs: [],
        drift: [],
      },
    ],
    assignments: [],
    checkedAt: '2026-12-18T10:00:00Z',
  };

  it('always shows the CNI caveat and names a plugin that ignores NetworkPolicy', async () => {
    grantPermissions(['kubernetes.view']);
    server.use(http.get('*/api/kubernetes/policies', () => HttpResponse.json({ success: true, data: overview })));
    renderWithProviders(<PoliciesPage />);
    expect(await screen.findByText('Network policies need a network plugin that enforces them')).toBeInTheDocument();
    expect(screen.getByText(/Flannel does not enforce NetworkPolicy/)).toBeInTheDocument();
    expect(screen.getByText(/renamed DaemonSet is not recognised/)).toBeInTheDocument();
    expect(screen.getByText('shop')).toBeInTheDocument();
  });

  it('shows a failed apply as its record state, not as drift', async () => {
    grantPermissions(['kubernetes.view']);
    const failed: PolicyOverview = {
      ...overview,
      namespaces: overview.namespaces.map((ns) => ({ ...ns, packs: ['pss-baseline'], state: 'failed' as const })),
    };
    server.use(http.get('*/api/kubernetes/policies', () => HttpResponse.json({ success: true, data: failed })));
    renderWithProviders(<PoliciesPage />);
    expect(await screen.findByText('Apply failed')).toBeInTheDocument();
    expect(screen.queryByText('Drifted')).not.toBeInTheDocument();
    expect(screen.queryByText('In sync')).not.toBeInTheDocument();
  });

  it('disables Apply pack without kubernetes.policy.manage', async () => {
    grantPermissions(['kubernetes.view']);
    server.use(http.get('*/api/kubernetes/policies', () => HttpResponse.json({ success: true, data: overview })));
    renderWithProviders(<PoliciesPage />);
    expect(await screen.findByRole('button', { name: 'Apply pack' })).toBeDisabled();
  });
});
