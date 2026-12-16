// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { fireEvent, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Secret } from '@core/types/secrets';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { SecretField } from './SecretField';
import { SecretInsertProvider } from './SecretInsertProvider';

const secret = (over: Partial<Secret> = {}): Secret => ({
  id: 's1',
  name: 'DB_PASSWORD',
  kind: 'password',
  scope: 'global',
  version: 3,
  generated: false,
  system: false,
  createdAt: '2026-12-16T00:00:00Z',
  updatedAt: '2026-12-16T00:00:00Z',
  referenceCount: 0,
  autoApply: false,
  staleCount: 0,
  ...over,
});

function listSecrets(items: Secret[]) {
  server.use(
    http.get('*/api/secrets', () =>
      HttpResponse.json({
        success: true,
        data: { items, total: items.length, page: 1, per_page: 100, total_pages: 1 },
      }),
    ),
  );
}

const link = { secretId: 's1', name: 'DB_PASSWORD', version: 3, scope: 'global' };

describe('SecretField', () => {
  beforeEach(() => {
    grantPermissions(['secrets.view', 'secrets.use', 'secrets.manage', 'secrets.manage_global']);
    listSecrets([secret(), secret({ id: 's2', name: 'STACK_ONLY', scope: 'stack', stackName: 'web' })]);
  });

  it('links when a secret is chosen', async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    renderWithProviders(<SecretField label="Password" link={null} onChange={onChange} allowedScopes={['global']} />);

    await user.click(screen.getByRole('button', { name: 'From vault' }));
    await user.click(await screen.findByText('DB_PASSWORD'));

    expect(onChange).toHaveBeenCalledWith({ secretId: 's1' });
    expect(onChange).toHaveBeenCalledTimes(1);
  });

  it('offers only secrets in the allowed scopes', async () => {
    const user = userEvent.setup();
    renderWithProviders(<SecretField label="Password" link={null} onChange={vi.fn()} allowedScopes={['global']} />);

    await user.click(screen.getByRole('button', { name: 'From vault' }));
    await screen.findByText('DB_PASSWORD');
    expect(screen.queryByText('STACK_ONLY')).not.toBeInTheDocument();
  });

  it('shows name and version when linked and disables input', () => {
    renderWithProviders(<SecretField label="Password" link={link} onChange={vi.fn()} allowedScopes={['global']} />);

    const input = screen.getByDisplayValue('DB_PASSWORD · v3');
    expect(input).toBeDisabled();
    expect(screen.queryByText('Missing')).not.toBeInTheDocument();
  });

  it('marks a broken link as missing and still offers Unlink', async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    renderWithProviders(
      <SecretField label="Password" link={{ ...link, missing: true }} onChange={onChange} allowedScopes={['global']} />,
    );

    expect(screen.getByText('Missing')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Unlink' }));
    expect(onChange).toHaveBeenCalledWith({ unlink: true });
  });

  it('unlink emits unlink', async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    renderWithProviders(<SecretField label="Password" link={link} onChange={onChange} allowedScopes={['global']} />);

    await user.click(screen.getByRole('button', { name: 'Unlink' }));

    expect(onChange).toHaveBeenCalledWith({ unlink: true });
  });

  it('emits a typed value as an own value', async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    renderWithProviders(<SecretField label="Password" link={null} onChange={onChange} allowedScopes={['global']} />);

    await user.type(screen.getByLabelText('Password'), 'x');

    expect(onChange).toHaveBeenLastCalledWith({ value: 'x' });
  });

  it('From vault disabled without secrets.use and names the key', async () => {
    grantPermissions(['secrets.view', 'secrets.manage', 'secrets.manage_global']);
    const user = userEvent.setup();
    renderWithProviders(<SecretField label="Password" link={null} onChange={vi.fn()} allowedScopes={['global']} />);

    const button = screen.getByRole('button', { name: 'From vault' });
    expect(button).toBeDisabled();
    await user.hover(button.parentElement as HTMLElement);
    expect(await screen.findAllByText('Requires the secrets.use permission')).not.toHaveLength(0);
  });

  it('New secret creates then links in one flow', async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    const posts = vi.fn();
    server.use(
      http.post('*/api/secrets', async ({ request }) => {
        posts(await request.json());
        return HttpResponse.json({
          success: true,
          data: { secret: secret({ id: 'new1', name: 'API_KEY' }), value: 'v' },
        });
      }),
    );
    renderWithProviders(<SecretField label="Password" link={null} onChange={onChange} allowedScopes={['global']} />);

    await user.click(screen.getByRole('button', { name: 'New secret' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(await screen.findByLabelText('Name'), 'API_KEY');
    await user.type(screen.getByLabelText('Value'), 'hunter2');
    await user.click(screen.getByRole('button', { name: 'Create secret' }));

    await waitFor(() => expect(onChange).toHaveBeenCalledWith({ secretId: 'new1' }));
    expect(posts).toHaveBeenCalledTimes(1);
    expect(posts.mock.calls[0]?.[0]).toMatchObject({ name: 'API_KEY', value: 'hunter2', scope: 'global' });
    await waitFor(() => expect(dialog).not.toBeInTheDocument());
  });

  it('New secret disabled without secrets.manage', async () => {
    grantPermissions(['secrets.view', 'secrets.use']);
    const user = userEvent.setup();
    renderWithProviders(<SecretField label="Password" link={null} onChange={vi.fn()} allowedScopes={['global']} />);

    const button = screen.getByRole('button', { name: 'New secret' });
    expect(button).toBeDisabled();
    await user.hover(button.parentElement as HTMLElement);
    expect(await screen.findAllByText('Requires the secrets.manage permission')).not.toHaveLength(0);
  });

  it('shows the chosen secret as the link until the parent hands in a new one', async () => {
    const user = userEvent.setup();
    renderWithProviders(<SecretField label="Password" link={null} onChange={vi.fn()} allowedScopes={['global']} />);

    await user.click(screen.getByRole('button', { name: 'From vault' }));
    await user.click(await screen.findByText('DB_PASSWORD'));

    expect(screen.getByDisplayValue('DB_PASSWORD · v3')).toBeDisabled();
    await user.click(screen.getByRole('button', { name: 'Unlink' }));
    expect(screen.getByLabelText('Password')).toHaveValue('');
  });

  it('drops the typed draft when the parent resets the form', async () => {
    const user = userEvent.setup();
    const { rerender } = renderWithProviders(
      <SecretField label="Password" link={null} onChange={vi.fn()} allowedScopes={['global']} resetKey={1} />,
    );
    await user.type(screen.getByLabelText('Password'), 'typed');
    expect(screen.getByLabelText('Password')).toHaveValue('typed');

    rerender(<SecretField label="Password" link={null} onChange={vi.fn()} allowedScopes={['global']} resetKey={2} />);

    expect(screen.getByLabelText('Password')).toHaveValue('');
  });

  it('linkOnly offers no value input and still links and unlinks', async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    const { rerender } = renderWithProviders(
      <SecretField label="Password" link={null} onChange={onChange} allowedScopes={['global']} linkOnly />,
    );

    expect(document.querySelector('input, textarea')).toBeNull();
    expect(screen.getByRole('button', { name: 'New secret: Password' })).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'From vault: Password' }));
    await user.click(await screen.findByText('DB_PASSWORD'));
    expect(onChange).toHaveBeenCalledWith({ secretId: 's1' });

    rerender(<SecretField label="Password" link={link} onChange={onChange} allowedScopes={['global']} linkOnly />);
    await user.click(screen.getByRole('button', { name: 'Unlink' }));
    expect(onChange).toHaveBeenLastCalledWith({ unlink: true });
    expect(document.querySelector('input, textarea')).toBeNull();
  });

  it('shows a given placeholder in the value input', () => {
    renderWithProviders(
      <SecretField label="Password" link={null} onChange={vi.fn()} allowedScopes={['global']} placeholder="••••" />,
    );

    expect(screen.getByPlaceholderText('••••')).toBeInTheDocument();
  });

  it('lists secrets disabled and names secrets.use when linking without it', async () => {
    grantPermissions(['secrets.view', 'secrets.manage']);
    const user = userEvent.setup();
    const onChange = vi.fn();
    renderWithProviders(
      <>
        <SecretInsertProvider />
        <SecretField label="Password" link={null} onChange={onChange} allowedScopes={['global']} />
      </>,
    );

    fireEvent.contextMenu(screen.getByLabelText('Password'), { shiftKey: true });
    const item = (await screen.findByText('DB_PASSWORD')).closest('button') as HTMLElement;
    expect(item).toBeDisabled();
    await user.hover(item.parentElement as HTMLElement);
    expect(await screen.findAllByText('Requires the secrets.use permission')).not.toHaveLength(0);
    expect(onChange).not.toHaveBeenCalled();
  });

  it('Shift + right-click on the field links through the field instead of inserting text', async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    renderWithProviders(
      <>
        <SecretInsertProvider />
        <SecretField label="Password" link={null} onChange={onChange} allowedScopes={['global']} />
      </>,
    );

    const input = screen.getByLabelText('Password');
    fireEvent.contextMenu(input, { shiftKey: true });
    await user.click(await screen.findByText('DB_PASSWORD'));

    expect(onChange).toHaveBeenCalledWith({ secretId: 's1' });
    expect(onChange).not.toHaveBeenCalledWith({ value: '${secret:DB_PASSWORD}' });
    expect(input).toHaveValue('');
  });
});
