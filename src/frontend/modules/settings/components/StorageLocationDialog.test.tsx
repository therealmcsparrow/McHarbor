// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { ReactNode } from 'react';
import { fireEvent, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { StorageLocation } from '@resources/hooks/useStorageLocations';
import type { Secret } from '@core/types/secrets';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { StorageLocationDialog } from './StorageLocationDialog';

type OutletProps = {
  kind: string;
  keyName: string;
  value?: Record<string, string>;
  onChange?: (next: Record<string, string>) => void;
  children?: ReactNode;
};

// Stands in for a plugin's ConfigForm: one credential input that writes into the shared config map.
// The nextcloud plugin keys it clientSecret, every other type keys it password.
vi.mock('@core/plugins/ProviderFormOutlet', () => ({
  ProviderFormOutlet: ({ kind, keyName, value, onChange, children }: OutletProps) => {
    if (kind !== 'config_form') return children ?? null;
    const key = keyName === 'nextcloud' ? 'clientSecret' : 'password';
    return (
      <>
        {children}
        <input
          aria-label={`Plugin ${key}`}
          value={value?.[key] ?? ''}
          onChange={(evt) => onChange?.({ ...value, [key]: evt.target.value })}
        />
      </>
    );
  },
}));

const secret: Secret = {
  id: 's1',
  name: 'NAS_PASSWORD',
  kind: 'password',
  scope: 'global',
  version: 5,
  generated: false,
  system: false,
  createdAt: '2026-12-16T00:00:00Z',
  updatedAt: '2026-12-16T00:00:00Z',
  referenceCount: 0,
  autoApply: false,
  staleCount: 0,
};

const location = (over: Partial<StorageLocation> = {}): StorageLocation => ({
  id: 'sl1',
  name: 'nas',
  locationType: 'sftp',
  enabled: true,
  passiveMode: true,
  createdAt: '2026-12-16T00:00:00Z',
  updatedAt: '2026-12-16T00:00:00Z',
  ...over,
});

const linked = location({
  passwordLink: { secretId: 's1', name: 'NAS_PASSWORD', version: 5, scope: 'global' },
});

const sent = vi.fn();
let storedSecrets: Record<string, unknown> = {};

beforeEach(() => {
  sent.mockReset();
  storedSecrets = {};
  grantPermissions(['settings.manage', 'secrets.view', 'secrets.use', 'secrets.manage', 'secrets.manage_global']);
  server.use(
    http.get('*/api/secrets', () =>
      HttpResponse.json({ success: true, data: { items: [secret], total: 1, page: 1, per_page: 100, total_pages: 1 } }),
    ),
    http.get('*/api/plugins/loader/storage-adapters', () =>
      HttpResponse.json({
        success: true,
        data: {
          sftp: {
            LocationType: 'sftp',
            DisplayName: 'SFTP',
            ConfigSchema: [
              { key: 'password', type: 'secret' },
              { key: 'host', type: 'string' },
            ],
          },
          nextcloud: {
            LocationType: 'nextcloud',
            DisplayName: 'Nextcloud',
            ConfigSchema: [{ key: 'client_secret', type: 'secret' }],
          },
          s3: { LocationType: 's3', DisplayName: 'S3' },
        },
      }),
    ),
    http.get('*/api/storage-locations/sl1/secrets', () => HttpResponse.json({ success: true, data: storedSecrets })),
    http.put('*/api/storage-locations/sl1', async ({ request }) => {
      sent(await request.json());
      return HttpResponse.json({ success: true, data: location() });
    }),
  );
});

async function save(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole('button', { name: 'Save' }));
  await waitFor(() => expect(sent).toHaveBeenCalledTimes(1));
  return sent.mock.calls[0]?.[0] as Record<string, unknown>;
}

describe('storage location linked credentials', () => {
  it('keeps the link when saving without touching the field', async () => {
    const user = userEvent.setup();
    renderWithProviders(<StorageLocationDialog open onOpenChange={vi.fn()} location={linked} />);

    const body = await save(user);

    expect(body).toMatchObject({ name: 'nas', locationType: 'sftp' });
    expect(Object.keys(body).filter((key) => key.startsWith('password'))).toEqual([]);
  });

  it('posts secretId when linked', async () => {
    const user = userEvent.setup();
    renderWithProviders(<StorageLocationDialog open onOpenChange={vi.fn()} location={linked} />);

    await user.click(screen.getByRole('button', { name: 'Unlink' }));
    await user.click(screen.getByRole('button', { name: /^From vault/ }));
    await user.click(await screen.findByText('NAS_PASSWORD'));
    const body = await save(user);

    expect(body.passwordSecretId).toBe('s1');
    expect(body).not.toHaveProperty('password');
    expect(body).not.toHaveProperty('passwordUnlink');
  });

  it('posts unlink when unlinked', async () => {
    const user = userEvent.setup();
    renderWithProviders(<StorageLocationDialog open onOpenChange={vi.fn()} location={linked} />);

    await user.click(screen.getByRole('button', { name: 'Unlink' }));
    const body = await save(user);

    expect(body.passwordUnlink).toBe(true);
    expect(body).not.toHaveProperty('passwordSecretId');
  });

  it('shows the linked secret name and version', () => {
    renderWithProviders(<StorageLocationDialog open onOpenChange={vi.fn()} location={linked} />);

    expect(screen.getByDisplayValue('NAS_PASSWORD · v5')).toBeDisabled();
  });

  it('links a credential from the host block', async () => {
    const user = userEvent.setup();
    renderWithProviders(<StorageLocationDialog open onOpenChange={vi.fn()} location={location()} />);

    await user.click(await screen.findByRole('button', { name: /^From vault/ }));
    await user.click(await screen.findByText('NAS_PASSWORD'));
    const body = await save(user);

    expect(body.passwordSecretId).toBe('s1');
    expect(body).not.toHaveProperty('password');
    expect(body).not.toHaveProperty('passwordUnlink');
  });

  it('unlink from the host block', async () => {
    const user = userEvent.setup();
    renderWithProviders(<StorageLocationDialog open onOpenChange={vi.fn()} location={linked} />);

    await user.click(screen.getByRole('button', { name: 'Unlink' }));

    expect(screen.queryByLabelText('Password')).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'From vault: Password' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'New secret: Password' })).toBeInTheDocument();
    const body = await save(user);
    expect(body.passwordUnlink).toBe(true);
  });

  it('lists only the secret fields the type declares', async () => {
    renderWithProviders(<StorageLocationDialog open onOpenChange={vi.fn()} location={location()} />);

    expect(await screen.findAllByRole('button', { name: /^From vault/ })).toHaveLength(1);
    expect(screen.getByText('Password')).toBeInTheDocument();
    expect(screen.queryByText('Secret Access Key')).not.toBeInTheDocument();
  });

  it('lists every field the response carries a link key for when the type declares no schema', async () => {
    const carrying = location({
      locationType: 's3',
      passwordLink: null,
      privateKeyLink: null,
      passphraseLink: null,
      caCertificateLink: null,
      clientCertificateLink: null,
      clientKeyLink: null,
      accessKeyIdLink: null,
      secretAccessKeyLink: null,
      clientSecretLink: null,
    });
    renderWithProviders(<StorageLocationDialog open onOpenChange={vi.fn()} location={carrying} />);

    await waitFor(() => expect(screen.getAllByRole('button', { name: /^From vault/ })).toHaveLength(9));
    expect(screen.queryByRole('textbox', { name: 'Secret Access Key' })).not.toBeInTheDocument();
  });

  it('shows no credential block for the built-in local type', async () => {
    const local = location({ locationType: 'local', basePath: '/data', passwordLink: null });
    renderWithProviders(<StorageLocationDialog open onOpenChange={vi.fn()} location={local} />);

    await screen.findByText('Name');
    expect(screen.queryByRole('button', { name: /^From vault/ })).not.toBeInTheDocument();
  });

  it('sends a password reference typed in a plugin form under config, not at the top level', async () => {
    const user = userEvent.setup();
    renderWithProviders(<StorageLocationDialog open onOpenChange={vi.fn()} location={location()} />);

    fireEvent.change(screen.getByLabelText('Plugin password'), { target: { value: ' ${secret:NAS_PASSWORD} ' } });
    const body = await save(user);

    expect(body.config).toMatchObject({ password: ' ${secret:NAS_PASSWORD} ' });
    expect(body).not.toHaveProperty('password');
    expect(body).not.toHaveProperty('passwordSecretId');
  });

  it('sends a client secret reference under config as client_secret', async () => {
    const user = userEvent.setup();
    renderWithProviders(
      <StorageLocationDialog open onOpenChange={vi.fn()} location={location({ locationType: 'nextcloud' })} />,
    );

    fireEvent.change(screen.getByLabelText('Plugin clientSecret'), { target: { value: '${secret:NC_SECRET}' } });
    const body = await save(user);

    expect(body.config).toMatchObject({ client_secret: '${secret:NC_SECRET}' });
    expect(body).not.toHaveProperty('clientSecret');
  });

  it('keeps a typed own value at the top level', async () => {
    const user = userEvent.setup();
    renderWithProviders(<StorageLocationDialog open onOpenChange={vi.fn()} location={location()} />);

    fireEvent.change(screen.getByLabelText('Plugin password'), { target: { value: 'hunter2' } });
    const body = await save(user);

    expect(body.password).toBe('hunter2');
    expect(body.config ?? {}).not.toHaveProperty('password');
  });

  it('drops the stored own value when the field is linked from the host block', async () => {
    storedSecrets = { password: 'stored-pass', extra: { password: 'stored-pass' } };
    const user = userEvent.setup();
    renderWithProviders(<StorageLocationDialog open onOpenChange={vi.fn()} location={location()} />);

    await waitFor(() => expect(screen.getByLabelText('Plugin password')).toHaveValue('stored-pass'));
    await user.click(await screen.findByRole('button', { name: /^From vault/ }));
    await user.click(await screen.findByText('NAS_PASSWORD'));
    const body = await save(user);

    expect(body.passwordSecretId).toBe('s1');
    expect(body).not.toHaveProperty('password');
    expect(body.config ?? {}).not.toHaveProperty('password');
  });

  it('drops the stored own value when the field is unlinked from the host block', async () => {
    storedSecrets = { clientSecret: 'stored-secret' };
    const user = userEvent.setup();
    renderWithProviders(
      <StorageLocationDialog
        open
        onOpenChange={vi.fn()}
        location={location({
          locationType: 'nextcloud',
          clientSecretLink: { secretId: 's1', name: 'NC_SECRET', version: 1, scope: 'global' },
        })}
      />,
    );

    await user.click(screen.getByRole('button', { name: 'Unlink' }));
    const body = await save(user);

    expect(body.clientSecretUnlink).toBe(true);
    expect(body).not.toHaveProperty('clientSecret');
  });
});
