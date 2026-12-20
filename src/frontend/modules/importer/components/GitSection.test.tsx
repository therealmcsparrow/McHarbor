// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import type { ImportItem } from '../hooks/useImports';
import { GitSection } from './ItemSections';

function item(over: Partial<ImportItem> = {}, hasCredentials = true): ImportItem {
  return {
    id: 'i1',
    kind: 'stack',
    name: 'app',
    meta: {
      stackType: 'compose',
      mounts: [],
      git: {
        url: 'https://git.example/r.git',
        branch: 'refs/heads/main',
        path: 'compose.yaml',
        hasCredentials,
        username: 'bob',
      },
    },
    gitOpsAvailable: true,
    hasPassword: false,
    ...over,
  } as ImportItem;
}

function show(it: ImportItem, mode: 'plain' | 'gitops' = 'plain', onChange = vi.fn(), onPassword = vi.fn()) {
  renderWithProviders(
    <GitSection item={it} mode={mode} disabled={false} onChange={onChange} password="" onPassword={onPassword} />,
  );
  return { onChange, onPassword };
}

describe('GitSection GitOps choice', () => {
  it('offers the GitOps source with the git, gitops and vault keys, and asks for the password once chosen', async () => {
    grantPermissions(['git.manage', 'gitops.manage', 'secrets.manage', 'secrets.manage_global']);
    const user = userEvent.setup();
    const { onChange } = show(item());
    expect(screen.getByText('bob')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'GitOps source' }));
    expect(onChange).toHaveBeenCalledWith('gitops');
    expect(screen.queryByLabelText('Git password or token')).not.toBeInTheDocument();
  });

  it('shows the password field for a stored login in GitOps mode', async () => {
    grantPermissions('*');
    const user = userEvent.setup();
    const { onPassword } = show(item(), 'gitops');
    await user.type(screen.getByLabelText('Git password or token'), 'x');
    expect(onPassword).toHaveBeenCalledWith('x');
  });

  it('keeps the choice off, naming the reason, without the keys or without the module', () => {
    grantPermissions(['git.manage']);
    show(item());
    expect(screen.getByRole('button', { name: 'GitOps source' })).toBeDisabled();
    expect(screen.getByText(/Your role lacks git.manage/)).toBeInTheDocument();
  });

  it('says the module is missing when the host cannot create a GitOps source', () => {
    grantPermissions('*');
    show(item({ gitOpsAvailable: false }, false));
    expect(screen.getByRole('button', { name: 'GitOps source' })).toBeDisabled();
    expect(screen.getByText(/GitOps module is not available on this host/)).toBeInTheDocument();
  });
});
