// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it } from 'vitest';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { HttpsUploadForm } from './HttpsUploadForm';

const CERT = '-----BEGIN CERTIFICATE-----\nLEAF\n-----END CERTIFICATE-----\n';
const CHAIN = '-----BEGIN CERTIFICATE-----\nINTER\n-----END CERTIFICATE-----\n';
const KEY = '-----BEGIN PRIVATE KEY-----\nKEY\n-----END PRIVATE KEY-----\n';

type ConvertBody = { file: string; password?: string };
type SaveBody = { cert?: string; chain?: string; key?: string };

let converted: ConvertBody[] = [];
let saved: SaveBody[] = [];

beforeEach(() => {
  converted = [];
  saved = [];
  grantPermissions(['settings.manage']);
  server.use(
    http.post('*/api/settings/tls/convert', async ({ request }) => {
      converted.push((await request.json()) as ConvertBody);
      return HttpResponse.json({ success: true, data: { cert: CERT, chain: CHAIN, key: KEY } });
    }),
    http.put('*/api/settings/tls', async ({ request }) => {
      saved.push((await request.json()) as SaveBody);
      return HttpResponse.json({ success: true, data: { enabled: true, forceHttps: false, hasCert: true } });
    }),
  );
});

function fileInput(): HTMLInputElement {
  const input = screen.getByLabelText('Import from file', { selector: 'input' });
  if (!(input instanceof HTMLInputElement)) throw new Error('file input missing');
  return input;
}

describe('HttpsUploadForm', () => {
  it('converts a certificate file on the server and fills all three fields', async () => {
    const user = userEvent.setup();
    renderWithProviders(<HttpsUploadForm />);
    await user.upload(fileInput(), new File(['bundle-bytes'], 'bundle.crt'));

    await waitFor(() => expect(screen.getByLabelText('Certificate (PEM)')).toHaveValue(CERT));
    expect(screen.getByLabelText('Intermediate chain (PEM, optional)')).toHaveValue(CHAIN);
    expect(screen.getByLabelText('Private Key (PEM)')).toHaveValue(KEY);
    expect(converted).toEqual([{ file: btoa('bundle-bytes') }]);
  });

  it('asks for the password of a PFX before converting it', async () => {
    const user = userEvent.setup();
    renderWithProviders(<HttpsUploadForm />);
    await user.upload(fileInput(), new File(['pfx-bytes'], 'site.pfx'));

    expect(converted).toHaveLength(0);
    await user.type(screen.getByLabelText('Password for site.pfx'), 's3cret');
    await user.click(screen.getByRole('button', { name: 'Open' }));

    await waitFor(() => expect(converted).toEqual([{ file: btoa('pfx-bytes'), password: 's3cret' }]));
  });

  it('sends certificate, chain and key as separate fields, and omits an empty chain', async () => {
    const user = userEvent.setup();
    renderWithProviders(<HttpsUploadForm />);
    await user.click(screen.getByLabelText('Certificate (PEM)'));
    await user.paste(CERT);
    await user.click(screen.getByLabelText('Private Key (PEM)'));
    await user.paste(KEY);
    await user.click(screen.getByRole('button', { name: 'Upload Certificate' }));

    await waitFor(() => expect(saved).toHaveLength(1));
    expect(saved).toEqual([{ cert: CERT.trim(), key: KEY.trim() }]);

    await user.click(screen.getByLabelText('Certificate (PEM)'));
    await user.paste(CERT);
    await user.click(screen.getByLabelText('Intermediate chain (PEM, optional)'));
    await user.paste(CHAIN);
    await user.click(screen.getByLabelText('Private Key (PEM)'));
    await user.paste(KEY);
    await user.click(screen.getByRole('button', { name: 'Upload Certificate' }));

    await waitFor(() => expect(saved).toHaveLength(2));
    expect(saved.slice(1)).toEqual([{ cert: CERT.trim(), chain: CHAIN.trim(), key: KEY.trim() }]);
  });

  it('disables import and upload without settings.manage', () => {
    grantPermissions(['settings.view']);
    renderWithProviders(<HttpsUploadForm />);
    expect(screen.getByRole('button', { name: /Import from file/ })).toBeDisabled();
    expect(screen.getByRole('button', { name: /Upload Certificate/ })).toBeDisabled();
  });
});
