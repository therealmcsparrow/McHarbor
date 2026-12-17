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
});
