// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { describeDestructiveDialog } from '../../../test/destructive';
import { AdoptStackDialog } from './AdoptStackDialog';
import { ConvertToComposeDialog } from './ConvertToComposeDialog';

const adoptResult = { stackName: 'shop', dryRun: false, services: ['web'], notes: [], leftovers: [] };

describeDestructiveDialog({
  name: 'AdoptStackDialog',
  method: 'post',
  path: '*/api/compose-convert/adopt',
  permission: 'stacks.manage',
  grant: ['stacks.manage', 'containers.manage'],
  confirmLabel: 'Adopt as stack',
  body: { containerIds: ['c1', 'c2'], stackName: 'shop', dryRun: false },
  handlers: [http.post('*/api/compose-convert/adopt', () => HttpResponse.json({ success: true, data: adoptResult }))],
  render: ({ onOpenChange, onSuccess }) => (
    <AdoptStackDialog
      containerIds={['c1', 'c2']}
      stackName="shop"
      open
      onOpenChange={onOpenChange}
      onSuccess={onSuccess}
    />
  ),
});

describe('AdoptStackDialog permissions', () => {
  it('names containers.manage when only stacks.manage is held', async () => {
    grantPermissions(['stacks.manage']);
    const user = userEvent.setup();
    renderWithProviders(
      <AdoptStackDialog containerIds={['c1']} stackName="shop" open onOpenChange={() => undefined} />,
    );
    const button = within(await screen.findByRole('dialog')).getByRole('button', { name: 'Adopt as stack' });
    expect(button).toBeDisabled();
    await user.hover(button.parentElement as HTMLElement);
    expect(await screen.findAllByText('Requires the containers.manage permission')).not.toHaveLength(0);
  });
});

describe('ConvertToComposeDialog', () => {
  const container = { Id: 'c1', Names: ['/web'] } as never;

  it('shows the file, what Compose could not express, and sends nothing until adopted', async () => {
    grantPermissions(['containers.view', 'stacks.manage', 'containers.manage']);
    let adopted = 0;
    server.use(
      http.post('*/api/compose-convert/preview', () =>
        HttpResponse.json({
          success: true,
          data: {
            yaml: 'services:\n  web:\n    image: nginx\n',
            services: ['web'],
            variableNames: ['DB_PASSWORD'],
            secretFileMode: false,
            containerNames: { web: 'web' },
            notes: [{ code: 'auto_remove', severity: 'warning', service: 'web' }],
          },
        }),
      ),
      http.post('*/api/compose-convert/adopt', () => {
        adopted += 1;
        return HttpResponse.json({ success: true, data: adoptResult });
      }),
    );
    const user = userEvent.setup();
    renderWithProviders(<ConvertToComposeDialog containers={[container]} open onOpenChange={() => undefined} />);
    expect(await screen.findByText(/image: nginx/)).toBeInTheDocument();
    expect(screen.getByText(/auto-remove setting cannot be expressed/)).toBeInTheDocument();
    expect(screen.getByText(/DB_PASSWORD/)).toBeInTheDocument();
    expect(screen.getByLabelText('Stack name')).toHaveValue('web');
    await user.click(screen.getAllByRole('button', { name: 'Adopt as stack' })[0] as HTMLElement);
    expect(await screen.findByText(/recreates the container under it/)).toBeInTheDocument();
    expect(adopted).toBe(0);
  });

  it('shows the server message when the preview fails', async () => {
    grantPermissions(['containers.view']);
    server.use(
      http.post('*/api/compose-convert/preview', () =>
        HttpResponse.json(
          { success: false, error: 'A McHarbor container cannot be converted', code: 'err.composegen.self' },
          { status: 400 },
        ),
      ),
    );
    renderWithProviders(<ConvertToComposeDialog containers={[container]} open onOpenChange={() => undefined} />);
    expect(await screen.findByText(/A McHarbor container cannot be converted/)).toBeInTheDocument();
  });
});
