// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { ConfigForm } from './ConfigForm';
import { FIELDS, authOf } from './fields';

const t = (key: string) => key;

function visibleKeys(auth: string): string[] {
  return FIELDS.filter((f) => !f.visible || f.visible(authOf({ auth_method: auth }))).map((f) => f.key);
}

describe('storage-azure-blob ConfigForm', () => {
  it('shows only the credentials of the selected method', () => {
    expect(visibleKeys('account_key')).toContain('account_key');
    expect(visibleKeys('account_key')).not.toContain('sas_token');
    expect(visibleKeys('sas_token')).toContain('sas_token');
    expect(visibleKeys('sas_token')).not.toContain('clientSecret');
    expect(visibleKeys('entra_id')).toEqual(expect.arrayContaining(['tenantId', 'clientId', 'clientSecret']));
    expect(visibleKeys('entra_id')).not.toContain('account_key');
  });

  it('marks only the identity methods as beta', () => {
    const { rerender } = render(<ConfigForm value={{ auth_method: 'account_key' }} onChange={vi.fn()} t={t} />);
    const beta = screen.getAllByRole('option').filter((o) => o.textContent?.includes('(config.beta)'));
    expect(beta.map((o) => o.getAttribute('value'))).toEqual(['managed_identity', 'workload_identity']);
    expect(screen.queryByText('config.field.auth_method.beta_note')).toBeNull();
    rerender(<ConfigForm value={{ auth_method: 'managed_identity' }} onChange={vi.fn()} t={t} />);
    expect(screen.getByText('config.field.auth_method.beta_note')).toBeTruthy();
  });

  it('treats an unset or unknown method as the account key', () => {
    expect(authOf({})).toBe('account_key');
    expect(authOf({ auth_method: 'kerberos' })).toBe('account_key');
  });

  it('renders secrets as password inputs', () => {
    render(<ConfigForm value={{ auth_method: 'account_key' }} onChange={() => {}} t={t} />);
    expect(screen.getByLabelText('config.field.account_key.label').getAttribute('type')).toBe('password');
  });

  it('drops the credentials of the previous method when the method changes', () => {
    const onChange = vi.fn();
    render(
      <ConfigForm
        value={{ auth_method: 'entra_id', tenantId: 't', clientId: 'c', clientSecret: 's', account_name: 'acct' }}
        onChange={onChange}
        t={t}
      />,
    );
    fireEvent.change(screen.getByLabelText('config.field.auth_method.label'), { target: { value: 'sas_token' } });
    expect(onChange).toHaveBeenCalledWith({ auth_method: 'sas_token', account_name: 'acct' });
  });

  it('asks a managed identity for nothing but an optional client id', () => {
    const keys = visibleKeys('managed_identity');
    expect(keys).toContain('clientId');
    expect(keys).not.toContain('clientSecret');
    expect(keys).not.toContain('tenantId');
    expect(keys).not.toContain('account_key');
  });

  it('asks a workload identity for tenant, client and authority but no secret', () => {
    const keys = visibleKeys('workload_identity');
    expect(keys).toEqual(expect.arrayContaining(['tenantId', 'clientId', 'authority_host']));
    expect(keys).not.toContain('clientSecret');
  });

  it('knows both identity methods', () => {
    expect(authOf({ auth_method: 'managed_identity' })).toBe('managed_identity');
    expect(authOf({ auth_method: 'workload_identity' })).toBe('workload_identity');
  });

  it('does not reuse a service principal client id as a user-assigned identity', () => {
    const onChange = vi.fn();
    render(
      <ConfigForm
        value={{ auth_method: 'entra_id', tenantId: 't', clientId: 'c', clientSecret: 's', authority_host: 'https://a' }}
        onChange={onChange}
        t={t}
      />,
    );
    fireEvent.change(screen.getByLabelText('config.field.auth_method.label'), { target: { value: 'workload_identity' } });
    expect(onChange).toHaveBeenCalledWith({ auth_method: 'workload_identity', authority_host: 'https://a' });
  });
});
