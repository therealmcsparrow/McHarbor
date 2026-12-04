// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { SBOMFormat, SBOMImage } from '@resources/hooks/useSBOM';
import { useEnvironmentStore } from '@resources/stores/environment';
import { ImageSBOMCard } from './ImageSBOMCard';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';

const stored = {
  id: 's1',
  imageDigest: 'sha256:abc',
  format: 'cyclonedx-json' as const,
  imageRef: 'nginx:1.27',
  scanner: 'grype',
  environmentId: 'env-1',
  sizeBytes: 2048,
  packageCount: 2,
  createdAt: '2026-12-01T10:00:00Z',
  updatedAt: '2026-12-01T10:00:00Z',
};

function serve(generatorFormats: SBOMFormat[], sboms = [stored]) {
  const image: SBOMImage = { imageDigest: 'sha256:abc', sboms, generatorFormats, generatorScanners: ['grype'] };
  server.use(
    http.get('*/api/scans/sbom/image', () => HttpResponse.json({ success: true, data: image })),
    http.get('*/api/scans/sbom/packages', () =>
      HttpResponse.json({
        success: true,
        data: {
          items: [{ name: 'openssl', version: '3.0.11', purl: 'pkg:deb/debian/openssl@3.0.11', type: 'deb' }],
          total: 1,
          page: 1,
          per_page: 50,
          total_pages: 1,
        },
      }),
    ),
  );
}

describe('ImageSBOMCard', () => {
  const posts = vi.fn();

  beforeEach(() => {
    posts.mockReset();
    useEnvironmentStore.setState({ currentId: 'env-1' });
    server.use(
      http.post('*/api/scans/sbom', async ({ request }) => {
        posts(await request.json(), new URL(request.url).searchParams.get('env'));
        return HttpResponse.json({ success: true, data: stored }, { status: 201 });
      }),
    );
  });

  it('disables Generate naming scans.manage when denied, and sends nothing', async () => {
    serve(['cyclonedx-json']);
    grantPermissions(['scans.view']);
    const user = userEvent.setup();
    renderWithProviders(<ImageSBOMCard imageRef="nginx:1.27" />);
    const button = await screen.findByRole('button', { name: 'Generate CycloneDX' });
    expect(button).toBeDisabled();
    await user.hover(button.parentElement as HTMLElement);
    expect(await screen.findAllByText('Requires the scans.manage permission')).not.toHaveLength(0);
    await user.click(button);
    expect(posts).not.toHaveBeenCalled();
  });

  it('disables a format no installed scanner can produce, with the reason', async () => {
    serve(['cyclonedx-json']);
    grantPermissions(['scans.view', 'scans.manage']);
    renderWithProviders(<ImageSBOMCard imageRef="nginx:1.27" />);
    const spdx = await screen.findByRole('button', { name: 'Generate SPDX' });
    expect(spdx).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Generate CycloneDX' })).toBeEnabled();
    expect(screen.getByText('No enabled scanner can generate SPDX.')).toBeInTheDocument();
  });

  it('generates the chosen format for the current environment, once on a double click', async () => {
    serve(['cyclonedx-json', 'spdx-json']);
    grantPermissions(['scans.view', 'scans.manage']);
    const user = userEvent.setup();
    let release: () => void = () => undefined;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.post('*/api/scans/sbom', async ({ request }) => {
        posts(await request.json(), new URL(request.url).searchParams.get('env'));
        await held;
        return HttpResponse.json({ success: true, data: stored }, { status: 201 });
      }),
    );
    renderWithProviders(<ImageSBOMCard imageRef="nginx:1.27" />);
    await user.dblClick(await screen.findByRole('button', { name: 'Generate SPDX' }));
    await waitFor(() => expect(posts).toHaveBeenCalledTimes(1));
    expect(posts).toHaveBeenCalledWith({ imageRef: 'nginx:1.27', format: 'spdx-json' }, 'env-1');
    expect(await screen.findByRole('button', { name: 'Generating…' })).toBeDisabled();
    release();
    await waitFor(() => expect(screen.getByRole('button', { name: 'Generate SPDX' })).toBeEnabled());
    expect(posts).toHaveBeenCalledTimes(1);
  });

  it('offers a download only for the stored format, and lists its packages', async () => {
    serve([], [stored]);
    grantPermissions(['scans.view']);
    renderWithProviders(<ImageSBOMCard imageRef="nginx:1.27" />);
    const link = await screen.findByRole('link', { name: 'Download' });
    expect(link).toHaveAttribute('href', '/api/scans/sbom/document?image=nginx%3A1.27&format=cyclonedx-json&env=env-1');
    expect(screen.getAllByRole('link', { name: 'Download' })).toHaveLength(1);
    expect(await screen.findByText('openssl')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Generate CycloneDX' })).toBeDisabled();
  });
});
