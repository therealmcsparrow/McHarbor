// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router';
import { beforeEach, describe, expect, it } from 'vitest';
import { useEnvironmentStore } from '@resources/stores/environment';
import { BuildRunOutcomes } from './BuildRunOutcomes';
import type { BuildRun } from '../hooks/useBuilds';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';

const SBOM_FAILURE = 'no installed scanner can generate a CycloneDX document for linux/arm64 images on this builder';
const SPDX_FAILURE = 'syft exited 1: could not read image archive: unexpected EOF while reading layer sha256:9f1c';
const REDEPLOY_FAILURE = 'compose up: pulling reg.example/team/app:1.4.0: manifest unknown for the requested platform';

function run(over: Partial<BuildRun>): BuildRun {
  return {
    id: 'run1',
    definitionId: 'd1',
    environmentId: 'env-builder',
    status: 'succeeded',
    trigger: 'manual',
    ref: 'main',
    commitSha: 'abc',
    imageRefs: ['reg.example/team/app:1.4.0'],
    imageDigest: 'sha256:aa',
    sbomId: '',
    sbomError: '',
    spdxSbomId: '',
    spdxSbomError: '',
    redeploys: null,
    error: '',
    cancelRequested: false,
    startedBy: 'ann',
    createdAt: '2026-12-03T10:00:00Z',
    ...over,
  };
}

function Where() {
  const loc = useLocation();
  return <p data-testid="where">{loc.pathname + loc.search}</p>;
}

function renderOutcomes(r: BuildRun) {
  return renderWithProviders(
    <MemoryRouter initialEntries={['/builds']}>
      <Routes>
        <Route path="/builds" element={<BuildRunOutcomes run={r} />} />
        <Route path="/images/:id" element={<Where />} />
      </Routes>
    </MemoryRouter>,
  );
}

beforeEach(() => {
  useEnvironmentStore.getState().setCurrentId('env-other');
});

describe('BuildRunOutcomes', () => {
  it('keeps the SBOM and redeploy failures behind StatusError and names each skip reason', async () => {
    grantPermissions(['builds.view', 'scans.view']);
    const user = userEvent.setup();
    renderOutcomes(
      run({
        sbomError: SBOM_FAILURE,
        redeploys: [
          { environmentId: 'env-host', stack: 'web', status: 'redeployed' },
          { environmentId: 'env-host', stack: 'api', status: 'skipped', reason: 'creator_unavailable' },
          { environmentId: 'env-host', stack: 'db', status: 'failed', reason: REDEPLOY_FAILURE },
        ],
      }),
    );
    expect(screen.getByText('No SBOM was generated.')).toBeInTheDocument();
    expect(screen.getByText('Redeployed')).toBeInTheDocument();
    expect(screen.getByText("The definition's creator was deleted or deactivated.")).toBeInTheDocument();
    expect(screen.queryByText(SBOM_FAILURE)).not.toBeInTheDocument();
    expect(screen.queryByText(REDEPLOY_FAILURE)).not.toBeInTheDocument();

    const errorButtons = screen.getAllByRole('button', { name: 'View the error' });
    expect(errorButtons).toHaveLength(2);
    await user.click(errorButtons[0]!);
    expect(await screen.findByText(SBOM_FAILURE)).toBeInTheDocument();
    await user.keyboard('{Escape}');
    await user.click(errorButtons[1]!);
    expect(await screen.findByText(REDEPLOY_FAILURE)).toBeInTheDocument();
  });

  it('opens the stored SBOM on the builder environment for a scans.view holder', async () => {
    grantPermissions(['builds.view', 'scans.view']);
    const user = userEvent.setup();
    renderOutcomes(run({ sbomId: 'sbom1' }));
    await user.click(screen.getByRole('button', { name: 'View SBOM' }));
    expect(screen.getByTestId('where')).toHaveTextContent(
      '/images/reg.example%2Fteam%2Fapp%3A1.4.0?env=env-builder&tab=sbom',
    );
    expect(useEnvironmentStore.getState().currentId).toBe('env-builder');
  });

  it('shows the SBOM link disabled without scans.view', () => {
    grantPermissions(['builds.view']);
    renderOutcomes(run({ sbomId: 'sbom1' }));
    expect(screen.getByRole('button', { name: 'View SBOM' })).toBeDisabled();
  });

  it('offers both stored formats for download from the builder environment', () => {
    grantPermissions(['builds.view', 'scans.view']);
    renderOutcomes(run({ sbomId: 'sbom1', spdxSbomId: 'spdx1' }));
    const cdx = screen.getByRole('link', { name: 'Download CycloneDX' });
    const spdx = screen.getByRole('link', { name: 'Download SPDX' });
    expect(cdx).toHaveAttribute(
      'href',
      '/api/scans/sbom/document?image=reg.example%2Fteam%2Fapp%3A1.4.0&format=cyclonedx-json&env=env-builder',
    );
    expect(spdx).toHaveAttribute(
      'href',
      '/api/scans/sbom/document?image=reg.example%2Fteam%2Fapp%3A1.4.0&format=spdx-json&env=env-builder',
    );
  });

  it('keeps a failed SPDX run behind StatusError while the CycloneDX one stays downloadable', async () => {
    grantPermissions(['builds.view', 'scans.view']);
    const user = userEvent.setup();
    renderOutcomes(run({ sbomId: 'sbom1', spdxSbomError: SPDX_FAILURE }));
    expect(screen.getByRole('link', { name: 'Download CycloneDX' })).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Download SPDX' })).not.toBeInTheDocument();
    expect(screen.getByText('No SPDX SBOM was generated.')).toBeInTheDocument();
    expect(screen.queryByText(SPDX_FAILURE)).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'View the error' }));
    expect(await screen.findByText(SPDX_FAILURE)).toBeInTheDocument();
  });

  it('renders nothing for a run with no SBOM and no redeploys', () => {
    grantPermissions(['builds.view']);
    const { container } = renderOutcomes(run({}));
    expect(container).toBeEmptyDOMElement();
  });
});
