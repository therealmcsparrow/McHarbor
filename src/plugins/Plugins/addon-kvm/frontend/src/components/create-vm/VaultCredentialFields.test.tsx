// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { PasswordField, VaultKeysField, type VaultCredentialForm } from './VaultCredentialFields';

const held = vi.hoisted(() => ({ keys: new Set<string>() }));

vi.mock('@resources/hooks/usePermissionGate', () => ({
  usePermissionGate: (key: string) =>
    held.keys.has(key) ? { allowed: true } : { allowed: false, reason: `requires ${key}` },
}));
vi.mock('../../hooks/useVaultSecrets', () => ({ useVaultSecrets: () => ({ data: [] }) }));

const form: VaultCredentialForm = {
  environmentId: 'env1',
  password: '',
  setPassword: vi.fn(),
  passwordFromVault: false,
  setPasswordFromVault: vi.fn(),
  passwordSecret: '',
  setPasswordSecret: vi.fn(),
  sshKeySecrets: [],
  setSshKeySecrets: vi.fn(),
};

describe('vault credential pickers', () => {
  beforeEach(() => held.keys.clear());

  it('is disabled with the view key named when secrets.view is missing', () => {
    render(<PasswordField form={form} />);
    expect(screen.getByRole('switch')).toBeDisabled();
    expect(screen.getByText('requires secrets.view')).toBeInTheDocument();
  });

  it('stays disabled and names secrets.reveal when only secrets.view is held', () => {
    held.keys.add('secrets.view');
    render(<PasswordField form={form} />);
    expect(screen.getByRole('switch')).toBeDisabled();
    expect(screen.getByText('requires secrets.reveal')).toBeInTheDocument();
  });

  it('enables the password switch when both keys are held', () => {
    held.keys.add('secrets.view').add('secrets.reveal');
    render(<PasswordField form={form} />);
    expect(screen.getByRole('switch')).toBeEnabled();
  });

  it('gates the ssh key picker on reveal as well as view', () => {
    held.keys.add('secrets.view');
    render(<VaultKeysField form={form} />);
    expect(screen.getByText('requires secrets.reveal')).toBeInTheDocument();
  });
});
