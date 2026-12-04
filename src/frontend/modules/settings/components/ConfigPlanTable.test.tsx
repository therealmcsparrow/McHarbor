// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { renderWithProviders } from '../../../test/render';
import { ConfigPlanTable } from './ConfigPlanTable';
import type { ConfigPlan } from '../hooks/useConfigSync';

const plan: ConfigPlan = {
  fingerprint: 'fp',
  prune: false,
  kinds: ['Role', 'UpdatePolicy'],
  summary: { create: 1, change: 1, delete: 0, unmanaged: 1, invalid: 1, readonly: 0, unchanged: 0, denied: 1 },
  skippedKinds: [{ kind: 'Stack', permission: 'stacks.view' }],
  warnings: [{ code: 'secret_missing', kind: 'Stack', name: 'web', field: 'compose', secret: 'DB_PASS' }],
  steps: [
    {
      action: 'create',
      kind: 'Role',
      name: 'ops',
      allowed: false,
      permission: 'roles.manage',
      diff: [{ path: 'permissions', after: '[]' }],
    },
    {
      action: 'change',
      kind: 'UpdatePolicy',
      name: 'nightly',
      allowed: true,
      permission: 'updates.manage',
      diff: [{ path: 'schedule' }, { path: 'scanGate' }],
    },
    { action: 'unmanaged', kind: 'UpdatePolicy', name: 'legacy', allowed: false },
    {
      action: 'invalid',
      kind: 'UpdatePolicy',
      name: 'db',
      allowed: false,
      reason: 'secret_literal',
      field: 'env.DB_PASSWORD',
    },
  ],
};

function rowOf(name: string) {
  const cell = screen.getByText(name);
  const row = cell.closest('tr');
  if (!row) throw new Error(`no row for ${name}`);
  return row;
}

describe('ConfigPlanTable', () => {
  it('keeps a step the caller may not apply, dimmed and naming the key', () => {
    renderWithProviders(<ConfigPlanTable plan={plan} />);
    const row = rowOf('ops');
    expect(row).toHaveAttribute('aria-disabled', 'true');
    expect(within(row).getByText('Skipped on apply: requires the roles.manage permission')).toBeInTheDocument();
    expect(rowOf('nightly')).not.toHaveAttribute('aria-disabled');
  });

  it('lists unmanaged resources without offering to delete them', () => {
    renderWithProviders(<ConfigPlanTable plan={plan} />);
    expect(within(rowOf('legacy')).getByText('Unmanaged')).toBeInTheDocument();
    expect(screen.queryByText('Delete')).not.toBeInTheDocument();
  });

  it('explains an invalid document by its reason and field', () => {
    renderWithProviders(<ConfigPlanTable plan={plan} />);
    const row = rowOf('db');
    expect(within(row).getByText(/A secret field holds a literal value/)).toBeInTheDocument();
    expect(within(row).getByText('env.DB_PASSWORD')).toBeInTheDocument();
  });

  it('names a kind it did not compare and the key that would unlock it', () => {
    renderWithProviders(<ConfigPlanTable plan={plan} />);
    expect(screen.getByText('Stacks was not compared: requires the stacks.view permission')).toBeInTheDocument();
    expect(screen.getByText('Fields: schedule, scanGate')).toBeInTheDocument();
  });

  it('marks a step that widens access and names the keys it also needs', () => {
    renderWithProviders(
      <ConfigPlanTable
        plan={{
          ...plan,
          summary: { ...plan.summary, widening: 1 },
          steps: [
            {
              action: 'create',
              kind: 'AbacPolicy',
              name: 'ops-may-delete',
              allowed: true,
              permission: 'rbac.policies.manage',
              widens: true,
              alsoRequires: ['containers.delete'],
            },
          ],
        }}
      />,
    );
    const row = rowOf('ops-may-delete');
    expect(within(row).getByText('Widens access')).toBeInTheDocument();
    expect(within(row).getByText('Also requires: containers.delete')).toBeInTheDocument();
    expect(screen.getByText(/1 steps widen access/)).toBeInTheDocument();
  });

  it('warns about a secret reference nothing answers without blocking the plan', () => {
    renderWithProviders(<ConfigPlanTable plan={plan} />);
    expect(
      screen.getByText(/web: compose references the secret DB_PASS, which is not visible at its scope yet/),
    ).toBeInTheDocument();
  });
});
