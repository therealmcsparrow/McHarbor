// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import i18n from 'i18next';
import { http, HttpResponse } from 'msw';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { renderWithProviders } from '../../../test/render';
import { grantPermissions, resetPermissions } from '../../../test/permissions';
import { server } from '../../../test/server';
import { SubjectSlaPanel } from './SubjectSlaPanel';

let asked: URLSearchParams[];
let written: URLSearchParams[];

beforeEach(() => {
  asked = [];
  written = [];
  const none = { target: null, percent: 100, allowedSeconds: 0, usedSeconds: 0, met: null };
  const uptime = { target: 99.9, percent: 99.95, allowedSeconds: 2592, usedSeconds: 1200, met: true };
  server.use(
    http.get('*/api/availability/sla', ({ request }) => {
      asked.push(new URL(request.url).searchParams);
      const item = { subjectName: 'api-0', source: 'type', status: 'up', uptime, availability: none };
      return HttpResponse.json({ success: true, data: { items: [item], total: 1 } });
    }),
    http.get('*/api/availability/sla/targets', () => HttpResponse.json({ success: true, data: [] })),
    http.put('*/api/availability/sla/targets', ({ request }) => {
      written.push(new URL(request.url).searchParams);
      return HttpResponse.json({ success: true });
    }),
  );
});

afterEach(() => {
  resetPermissions();
  vi.restoreAllMocks();
});

const pod = <SubjectSlaPanel envId="e1" subjectType="k8s_pod" subjectId="c1/u1" defaultFor="Pod" framed />;

describe('SLA panel on a workload page', () => {
  it('reads the subject but sets the default for a type whose items are replaced', async () => {
    grantPermissions(['availability.view', 'availability.manage']);
    renderWithProviders(pod);
    expect(await screen.findByText('23 min left')).toBeInTheDocument();
    expect(asked[0]?.get('subject_id')).toBe('c1/u1');
    await userEvent.click(screen.getByRole('button', { name: 'Set target' }));
    expect(screen.getByRole('heading', { name: 'Default SLA target: Pod' })).toBeInTheDocument();
    await userEvent.type(screen.getByLabelText('Uptime'), '99');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(written).toHaveLength(1));
    expect(written[0]?.get('subject_id')).toBe('');
  });

  it('renders nothing on a host from before SLA targets', () => {
    grantPermissions(['availability.view']);
    vi.spyOn(i18n, 'exists').mockReturnValue(false);
    const { container } = renderWithProviders(pod);
    expect(container).toBeEmptyDOMElement();
    expect(asked).toHaveLength(0);
  });

  it('names the missing permission and asks the server nothing', () => {
    grantPermissions([]);
    renderWithProviders(pod);
    expect(screen.getByText(/availability\.view/)).toBeInTheDocument();
    expect(asked).toHaveLength(0);
  });
});
