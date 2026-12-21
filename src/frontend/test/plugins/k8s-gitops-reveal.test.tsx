// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeAll, describe, expect, it, vi } from 'vitest';
import { i18n } from '../i18n';
import { grantPermissions } from '../permissions';
import { renderWithProviders } from '../render';
import { server } from '../server';
import gitopsBundle from '../../../plugins/Plugins/addon-kubernetes/i18n/en/gitops.json';
import { ArgoAppDrawer } from '../../../plugins/Plugins/addon-kubernetes/frontend/src/components/gitops/ArgoAppDrawer';

const BASE = '*/api/kubernetes/gitops/argocd/applications/argocd/shop';
const target = { namespace: 'argocd', name: 'shop' };

const hiddenDiff = {
  available: true,
  resources: [
    {
      group: 'argoproj.io',
      kind: 'Application',
      namespace: '',
      name: 'shop',
      state: 'modified',
      fields: [{ path: 'spec.source.helm.values', target: '', live: '', inLive: true, redacted: true }],
    },
  ],
};
const revealedDiff = {
  available: true,
  resources: [
    {
      ...hiddenDiff.resources[0],
      fields: [
        { path: 'spec.source.helm.values', target: '"replicas: 2"', live: '"replicas: 1"', inLive: true },
        { path: 'spec.source.helm.parameters[1].value', target: '', live: '', inLive: true, redacted: true },
      ],
    },
  ],
};

beforeAll(() => {
  i18n.addResourceBundle('en', 'kubernetes', gitopsBundle, true, true);
});

function serve(reveal: () => void) {
  server.use(
    http.get(BASE, () => HttpResponse.json({ success: true, data: { drift: [] } })),
    http.get(`${BASE}/diff`, () => HttpResponse.json({ success: true, data: hiddenDiff })),
    http.post(`${BASE}/diff/reveal`, () => {
      reveal();
      return HttpResponse.json({ success: true, data: revealedDiff });
    }),
  );
}

describe('ArgoAppDrawer reveal', () => {
  it('shows Helm values only after Reveal, and still hides credential values', async () => {
    grantPermissions(['kubernetes.view', 'kubernetes.gitops.manage']);
    const reveal = vi.fn();
    serve(reveal);
    const user = userEvent.setup();
    renderWithProviders(<ArgoAppDrawer target={target} onOpenChange={vi.fn()} />);
    await user.click(await screen.findByRole('button', { name: 'Show field differences' }));
    expect(await screen.findByText('(Helm value changed, content hidden)')).toBeInTheDocument();
    expect(reveal).not.toHaveBeenCalled();
    await user.click(await screen.findByRole('button', { name: 'Reveal Helm values' }));
    await waitFor(() => expect(reveal).toHaveBeenCalledTimes(1));
    expect(await screen.findByText('"replicas: 2"')).toBeInTheDocument();
    expect(screen.getByText('(credential, content hidden)')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Reveal Helm values' })).not.toBeInTheDocument();
  });

  it('does not let a viewer without kubernetes.gitops.manage reveal', async () => {
    grantPermissions(['kubernetes.view']);
    const reveal = vi.fn();
    serve(reveal);
    const user = userEvent.setup();
    renderWithProviders(<ArgoAppDrawer target={target} onOpenChange={vi.fn()} />);
    await user.click(await screen.findByRole('button', { name: 'Show field differences' }));
    const button = await screen.findByRole('button', { name: 'Reveal Helm values' });
    await user.click(button);
    expect(reveal).not.toHaveBeenCalled();
  });
});
