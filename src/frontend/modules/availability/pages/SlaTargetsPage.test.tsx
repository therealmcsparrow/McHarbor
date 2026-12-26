// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { useEnvironmentStore } from '@resources/stores/environment';
import { renderWithProviders } from '../../../test/render';
import { grantPermissions, resetPermissions } from '../../../test/permissions';
import { server } from '../../../test/server';
import SlaTargetsPage from './SlaTargetsPage';

const none = { target: null, percent: 100, allowedSeconds: 0, usedSeconds: 0, met: null };
const row = (subjectType: string, subjectId: string, over: object) => ({
  environmentId: 'e1',
  subjectType,
  subjectId,
  subjectName: subjectId,
  status: 'up',
  source: '',
  windowSeconds: 2592000,
  observedSeconds: 100,
  uptime: none,
  availability: none,
  ...over,
});

type Write = { method: string; params: URLSearchParams; body: unknown };
let writes: Write[];
let respond: () => Promise<Response> | Response;

beforeEach(() => {
  writes = [];
  respond = () => HttpResponse.json({ success: true });
  useEnvironmentStore.setState({ currentId: 'e1' });
  const record = async ({ request }: { request: Request }) => {
    const text = await request.text();
    writes.push({
      method: request.method,
      params: new URL(request.url).searchParams,
      body: text ? JSON.parse(text) : null,
    });
    return respond();
  };
  server.use(
    http.get('*/api/availability/sla', ({ request }) => {
      const env = new URL(request.url).searchParams.get('env');
      const items = [
        row('container', 'web', {
          source: 'subject',
          uptime: { target: 99.9, percent: 98.04, allowedSeconds: 2592, usedSeconds: 50700, met: false },
        }),
        row('vm', 'mail', {
          source: 'type',
          availability: { target: 99.5, percent: 99.9, allowedSeconds: 12960, usedSeconds: 2520, met: true },
        }),
        row('container', 'cache', {}),
      ];
      return HttpResponse.json({ success: true, data: env === 'e1' ? { items, total: 3 } : { items: [], total: 0 } });
    }),
    http.get('*/api/availability/sla/targets', () =>
      HttpResponse.json({
        success: true,
        data: [
          {
            environmentId: 'e1',
            subjectType: 'container',
            subjectId: 'web',
            uptimeTarget: 99.9,
            availabilityTarget: null,
          },
        ],
      }),
    ),
    http.get('*/api/availability/subject-types', () =>
      HttpResponse.json({
        success: true,
        data: [
          { type: 'container', labelKey: 'subjectTypes.container', labelNs: '' },
          { type: 'vm', labelKey: 'availability.vm', labelNs: 'not-loaded' },
        ],
      }),
    ),
    http.put('*/api/availability/sla/targets', record),
    http.delete('*/api/availability/sla/targets', record),
  );
});

afterEach(() => resetPermissions());

const open = async (name: string) => {
  renderWithProviders(<SlaTargetsPage />);
  await userEvent.click(await screen.findByRole('button', { name: `Set the target of ${name}` }));
};
const field = (label: string) => screen.getByLabelText(label);

describe('SLA targets page', () => {
  it('shows what is left, what is over, and which figure a row is judged on', async () => {
    grantPermissions(['availability.view', 'availability.manage']);
    renderWithProviders(<SlaTargetsPage />);
    expect(await screen.findByText('13 h 22 min over the limit')).toBeInTheDocument();
    expect(screen.getByText('Uptime: 98.04%, target 99.9%')).toBeInTheDocument();
    // The VM has no uptime target, so its availability target shows rather than nothing.
    expect(screen.getByText('Availability: 99.9%, target 99.5%')).toBeInTheDocument();
    expect(screen.getByText('2 h 54 min left')).toBeInTheDocument();
    expect(screen.getByText('100% measured')).toBeInTheDocument();
    expect(screen.getAllByText(/Container, up/).length).toBeGreaterThan(0);
  });

  it('writes both figures for the subject, in its environment', async () => {
    grantPermissions(['availability.view', 'availability.manage']);
    await open('cache');
    await userEvent.type(field('Uptime'), '99.95');
    expect(screen.getByText('Allows 22 min in 30 days')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(writes).toHaveLength(1));
    expect(writes[0]?.method).toBe('PUT');
    expect(writes[0]?.body).toEqual({ uptimeTarget: 99.95, availabilityTarget: null });
    expect(Object.fromEntries(writes[0]?.params ?? [])).toEqual({
      env: 'e1',
      subject_type: 'container',
      subject_id: 'cache',
    });
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
  });

  it('sets a type default with an empty subject', async () => {
    grantPermissions(['availability.view', 'availability.manage']);
    await open('Container');
    await userEvent.type(field('Availability'), '99');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(writes).toHaveLength(1));
    expect(writes[0]?.params.get('subject_id')).toBe('');
  });

  it('removes a target only through the button that says so', async () => {
    grantPermissions(['availability.view', 'availability.manage']);
    await open('web');
    await userEvent.clear(field('Uptime'));
    expect(writes).toHaveLength(0);
    await userEvent.click(screen.getByRole('button', { name: 'Remove target' }));
    await waitFor(() => expect(writes).toHaveLength(1));
    expect(writes[0]?.method).toBe('DELETE');
  });

  it("keeps the dialog open with the server's message when the write is refused", async () => {
    respond = () =>
      HttpResponse.json({ success: false, error: 'The database is read-only right now' }, { status: 500 });
    grantPermissions(['availability.view', 'availability.manage']);
    await open('web');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('The database is read-only right now');
    expect(screen.getByRole('dialog')).toBeInTheDocument();
  });

  it('sends one request on a double click', async () => {
    let release: () => void = () => {};
    respond = () => new Promise((done) => (release = () => done(HttpResponse.json({ success: true }))));
    grantPermissions(['availability.view', 'availability.manage']);
    await open('web');
    await userEvent.dblClick(screen.getByRole('button', { name: 'Save' }));
    expect(writes).toHaveLength(1);
    release();
  });

  it('is read-only without availability.manage', async () => {
    grantPermissions(['availability.view']);
    renderWithProviders(<SlaTargetsPage />);
    const button = await screen.findByRole('button', { name: 'Set the target of web' });
    expect(button).toHaveAttribute('aria-disabled', 'true');
  });
});
