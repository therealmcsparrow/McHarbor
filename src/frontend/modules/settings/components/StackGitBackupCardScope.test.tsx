// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, within } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it } from 'vitest';
import { StackGitBackupCard } from './StackGitBackupCard';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';

const base = { repoId: 'r1', branch: 'main', pathPrefix: '', cron: '', enabled: true };
const plans = [
  { ...base, id: 'pa', name: 'plan-a', environmentId: 'envA' },
  { ...base, id: 'pb', name: 'plan-b', environmentId: 'envB' },
  { ...base, id: 'pg', name: 'plan-global' },
];

const ACTIONS = ['Run history', 'Edit plan'];

beforeEach(() => {
  server.use(
    http.get('*/api/gitops/stack-backups', () => HttpResponse.json({ success: true, data: plans })),
    http.get('*/api/environments', () => HttpResponse.json({ success: true, data: [] })),
  );
});

async function rowOf(name: string): Promise<HTMLElement> {
  const row = (await screen.findByText(name)).closest('tr');
  if (!row) throw new Error(`no row for ${name}`);
  return row;
}

describe('StackGitBackupCard environment-scoped grants', () => {
  it('enables only the plan actions of the environment the grant is on', async () => {
    grantPermissions([], { envA: ['backups.view', 'backups.manage'] });
    renderWithProviders(<StackGitBackupCard />);
    for (const label of ACTIONS) {
      expect(within(await rowOf('plan-a')).getByRole('button', { name: label })).toBeEnabled();
      expect(within(await rowOf('plan-b')).getByRole('button', { name: label })).toBeDisabled();
      expect(within(await rowOf('plan-global')).getByRole('button', { name: label })).toBeDisabled();
    }
  });

  it('keeps New plan available to a user who holds the key on any environment', async () => {
    grantPermissions([], { envA: ['backups.manage'] });
    renderWithProviders(<StackGitBackupCard />);
    expect(await screen.findByRole('button', { name: 'Add backup plan' })).toBeEnabled();
  });

  it('enables every plan for a global grant', async () => {
    grantPermissions(['backups.view', 'backups.manage']);
    renderWithProviders(<StackGitBackupCard />);
    for (const name of ['plan-a', 'plan-b', 'plan-global']) {
      expect(within(await rowOf(name)).getByRole('button', { name: 'Run history' })).toBeEnabled();
    }
  });
});
