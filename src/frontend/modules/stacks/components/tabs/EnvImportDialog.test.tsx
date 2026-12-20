// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ENV_REDACTION_MARKER } from '@resources/utils/env-redaction';
import type { EnvImportPreview, EnvImportRow } from '@resources/hooks/useStacks';
import { EnvImportDialog } from './EnvImportDialog';
import { grantPermissions } from '../../../../test/permissions';
import { renderWithProviders } from '../../../../test/render';
import { server } from '../../../../test/server';

const SECRET = 'cli-secret-value-4411';

function row(over: Partial<EnvImportRow> & { key: string }): EnvImportRow {
  return {
    line: 1,
    status: 'new',
    secret: false,
    masked: false,
    value: 'hello',
    suggestedName: `WEB_${over.key}`,
    reference: false,
    empty: false,
    vaultExists: false,
    vaultExistsLinkable: false,
    ...over,
  };
}

function preview(over: Partial<EnvImportPreview> = {}): EnvImportPreview {
  return {
    rows: [
      row({ key: 'DB_PASSWORD', secret: true, masked: true, value: ENV_REDACTION_MARKER }),
      row({ key: 'PLAIN', line: 2 }),
    ],
    warnings: [],
    errors: [],
    errorsTotal: over.errors?.length ?? 0,
    warningsTotal: 0,
    removed: ['OLD'],
    vaultAllowed: true,
    ...over,
  };
}

const applied = {
  mode: 'merge',
  added: 2,
  changed: 0,
  unchanged: 0,
  removed: 0,
  vaulted: ['WEB_DB_PASSWORD'],
  linked: [],
};

describe('EnvImportDialog', () => {
  const applyCalls = vi.fn();
  const previewCalls = vi.fn();
  let next: EnvImportPreview;
  const lastApply = () => applyCalls.mock.calls[0]?.[0];

  beforeEach(() => {
    applyCalls.mockReset();
    previewCalls.mockReset();
    next = preview();
    grantPermissions(['stacks.view', 'stacks.manage', 'secrets.manage', 'secrets.use']);
    server.use(
      http.post('*/api/stacks/web/env-vars/import/preview', async ({ request }) => {
        previewCalls(await request.json());
        return HttpResponse.json({ success: true, data: next });
      }),
      http.post('*/api/stacks/web/env-vars/import', async ({ request }) => {
        applyCalls(await request.json());
        return HttpResponse.json({ success: true, data: applied });
      }),
    );
  });

  async function openReview(over?: Partial<EnvImportPreview>) {
    if (over) next = preview(over);
    const user = userEvent.setup();
    renderWithProviders(<EnvImportDialog stackName="web" open onOpenChange={vi.fn()} />);
    await user.type(await screen.findByRole('textbox', { name: 'Paste .env text' }), `DB_PASSWORD=${SECRET}`);
    await user.click(screen.getByRole('button', { name: 'Preview' }));
    await screen.findByText('DB_PASSWORD');
    return user;
  }

  it('shows the preview rows and never the secret-looking value', async () => {
    await openReview();
    expect(previewCalls).toHaveBeenCalledWith({ text: `DB_PASSWORD=${SECRET}` });
    expect(screen.getByText('PLAIN')).toBeInTheDocument();
    expect(screen.getByText('hello')).toBeInTheDocument();
    expect(screen.getByText('Hidden')).toBeInTheDocument();
    expect(screen.queryByText(new RegExp(SECRET))).toBeNull();
    expect(document.body.textContent).not.toContain(SECRET);
  });

  it('pre-ticks credential-looking rows for the vault and lets the operator untick one', async () => {
    const user = await openReview();
    const secretBox = screen.getByRole('checkbox', { name: 'Store DB_PASSWORD in the vault' });
    const plainBox = screen.getByRole('checkbox', { name: 'Store PLAIN in the vault' });
    expect(secretBox).toBeChecked();
    expect(plainBox).not.toBeChecked();
    expect(screen.getByRole('textbox', { name: 'Vault secret name for DB_PASSWORD' })).toHaveValue('WEB_DB_PASSWORD');

    await user.click(secretBox);
    expect(screen.queryByRole('textbox', { name: 'Vault secret name for DB_PASSWORD' })).toBeNull();
    await user.click(screen.getByRole('button', { name: 'Import' }));
    await waitFor(() => expect(applyCalls).toHaveBeenCalledTimes(1));
    expect(lastApply()).toMatchObject({ mode: 'merge', vault: [] });
  });

  it('sends the edited vault name and a merge by default, then shows the summary', async () => {
    const user = await openReview();
    const name = screen.getByRole('textbox', { name: 'Vault secret name for DB_PASSWORD' });
    await user.clear(name);
    await user.type(name, 'web_custom');
    await user.click(screen.getByRole('checkbox', { name: 'Store PLAIN in the vault' }));
    await user.click(screen.getByRole('button', { name: 'Import' }));
    expect(await screen.findByText('Import finished')).toBeInTheDocument();
    expect(lastApply()).toMatchObject({
      mode: 'merge',
      vault: [
        { key: 'DB_PASSWORD', name: 'WEB_CUSTOM', link: false },
        { key: 'PLAIN', name: 'WEB_PLAIN', link: false },
      ],
    });
    expect(screen.getByText('Stored in the vault: WEB_DB_PASSWORD')).toBeInTheDocument();
  });

  it('asks before a replace, sends nothing on cancel, and replaces only after confirmation', async () => {
    const user = await openReview();
    await user.click(screen.getByRole('button', { name: 'Replace' }));
    await user.click(screen.getByRole('button', { name: 'Import' }));

    const confirm = await screen.findByText('Replace all variables?');
    const alertDialog = confirm.closest('[role="dialog"], [role="alertdialog"]') as HTMLElement;
    expect(within(alertDialog).getByText(/Removed: OLD/)).toBeInTheDocument();
    expect(applyCalls).not.toHaveBeenCalled();

    await user.click(within(alertDialog).getByRole('button', { name: 'Cancel' }));
    expect(applyCalls).not.toHaveBeenCalled();

    await user.click(screen.getByRole('button', { name: 'Import' }));
    const again = (await screen.findByText('Replace all variables?')).closest(
      '[role="dialog"], [role="alertdialog"]',
    ) as HTMLElement;
    await user.click(within(again).getByRole('button', { name: 'Replace variables' }));
    await waitFor(() => expect(applyCalls).toHaveBeenCalledTimes(1));
    expect(lastApply()).toMatchObject({ mode: 'replace' });
  });

  it('disables the vault option and says why without secrets.manage and secrets.use', async () => {
    await openReview({
      rows: [row({ key: 'DB_PASSWORD', secret: true, masked: true, value: ENV_REDACTION_MARKER })],
      vaultAllowed: false,
    });
    expect(screen.getByRole('checkbox', { name: 'Store DB_PASSWORD in the vault' })).toBeDisabled();
    expect(screen.getByRole('checkbox', { name: 'Store DB_PASSWORD in the vault' })).not.toBeChecked();
    expect(
      screen.getByText('Storing values in the vault needs the secrets.manage and secrets.use permissions'),
    ).toBeInTheDocument();
  });

  it('holds the import until a taken vault name is linked or renamed', async () => {
    const user = await openReview({
      rows: [
        row({
          key: 'DB_PASSWORD',
          secret: true,
          masked: true,
          value: ENV_REDACTION_MARKER,
          vaultExists: true,
          vaultExistsLinkable: true,
        }),
      ],
    });
    expect(screen.getByText('A vault secret named WEB_DB_PASSWORD already exists')).toBeInTheDocument();
    const importButton = screen.getByRole('button', { name: 'Import' });
    expect(importButton).toBeDisabled();

    await user.click(screen.getByRole('checkbox', { name: 'Link WEB_DB_PASSWORD instead of creating it' }));
    expect(importButton).toBeEnabled();
    await user.click(importButton);
    await waitFor(() => expect(applyCalls).toHaveBeenCalledTimes(1));
    expect(lastApply()).toMatchObject({ vault: [{ key: 'DB_PASSWORD', name: 'WEB_DB_PASSWORD', link: true }] });
  });

  it('offers to accept a differing secret value only on a linked row and sends it', async () => {
    const user = await openReview({
      rows: [
        row({
          key: 'DB_PASSWORD',
          secret: true,
          masked: true,
          value: ENV_REDACTION_MARKER,
          vaultExists: true,
          vaultExistsLinkable: true,
        }),
      ],
    });
    const accept = { name: "Keep the vault secret's value for DB_PASSWORD even when it differs from the file" };
    expect(screen.queryByRole('checkbox', accept)).toBeNull();

    await user.click(screen.getByRole('checkbox', { name: 'Link WEB_DB_PASSWORD instead of creating it' }));
    await user.click(screen.getByRole('checkbox', accept));
    await user.click(screen.getByRole('button', { name: 'Import' }));
    await waitFor(() => expect(applyCalls).toHaveBeenCalledTimes(1));
    expect(lastApply()).toMatchObject({
      vault: [{ key: 'DB_PASSWORD', name: 'WEB_DB_PASSWORD', link: true, acceptDifferent: true }],
    });
  });

  it('blocks the import and lists the line when the text has unreadable lines', async () => {
    await openReview({ errors: [{ line: 3, code: 'invalid_name' }] });
    expect(screen.getByText('Line 3: the variable name is not valid')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Import' })).toBeDisabled();
  });

  it('says which rows were refused for a vault secret, and counts the lines it does not list', async () => {
    await openReview({
      errors: [
        { line: 2, code: 'secret_reference_denied', key: 'URL' },
        { line: 5, code: 'masked_value', key: 'DB_PASSWORD' },
      ],
      errorsTotal: 152,
    });
    expect(
      screen.getByText('Line 2: it refers to a vault secret you may not use (secrets.use is needed)'),
    ).toBeInTheDocument();
    expect(
      screen.getByText('Line 5: the value is the hidden-value placeholder and nothing is stored to keep'),
    ).toBeInTheDocument();
    expect(screen.getByText('...and 150 more')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Import' })).toBeDisabled();
  });

  it('keeps Preview disabled, naming stacks.manage, without that permission', async () => {
    grantPermissions(['stacks.view']);
    const user = userEvent.setup();
    renderWithProviders(<EnvImportDialog stackName="web" open onOpenChange={vi.fn()} />);
    await user.type(await screen.findByRole('textbox', { name: 'Paste .env text' }), 'A=1');
    const button = screen.getByRole('button', { name: 'Preview' });
    expect(button).toBeDisabled();
    await user.click(button);
    expect(previewCalls).not.toHaveBeenCalled();
  });
});
