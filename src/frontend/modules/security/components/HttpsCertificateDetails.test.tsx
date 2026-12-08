// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it } from 'vitest';
import type { TLSStatus } from '@core/types/tls';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { HttpsCertificateDetails } from './HttpsCertificateDetails';

const base: TLSStatus = {
  enabled: true,
  forceHttps: false,
  hasCert: true,
  certSource: 'user-uploaded',
  certInfo: {
    subject: '*.example.test',
    issuer: 'Example CA',
    notBefore: '2026-01-01T00:00:00Z',
    notAfter: '2027-01-01T00:00:00Z',
    serialNumber: '01',
    dnsNames: ['*.example.test'],
  },
};

let completions = 0;

beforeEach(() => {
  completions = 0;
  grantPermissions(['settings.manage']);
  server.use(
    http.post('*/api/settings/tls/chain/complete', () => {
      completions += 1;
      return HttpResponse.json({ success: true, data: { ...base, chainStatus: 'complete' } });
    }),
  );
});

describe('HttpsCertificateDetails chain status', () => {
  it('flags a missing intermediate and fixes it with one request', async () => {
    const user = userEvent.setup();
    renderWithProviders(<HttpsCertificateDetails tls={{ ...base, chainStatus: 'incomplete' }} />);
    expect(screen.getByText('Intermediate missing')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Fix chain' }));
    await waitFor(() => expect(completions).toBe(1));
  });

  it('offers no fix for a complete chain', () => {
    renderWithProviders(<HttpsCertificateDetails tls={{ ...base, chainStatus: 'complete' }} />);
    expect(screen.getByText('Chain complete')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Fix chain' })).not.toBeInTheDocument();
  });

  it('disables the fix without settings.manage', () => {
    grantPermissions(['settings.view']);
    renderWithProviders(<HttpsCertificateDetails tls={{ ...base, chainStatus: 'incomplete' }} />);
    expect(screen.getByRole('button', { name: /Fix chain/ })).toBeDisabled();
  });
});
