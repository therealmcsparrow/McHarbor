// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeAll, describe, expect, it, vi } from 'vitest';
import { i18n } from '../i18n';
import { grantPermissions } from '../permissions';
import { renderWithProviders } from '../render';
import { server } from '../server';
import ingressBundle from '../../../plugins/Plugins/addon-ingress/i18n/en/ingress.json';
import { FirewallPanel } from '../../../plugins/Plugins/addon-ingress/frontend/src/components/FirewallPanel';
import { WafEventDialog } from '../../../plugins/Plugins/addon-ingress/frontend/src/components/WafEventDialog';
import { WafRoutesTable } from '../../../plugins/Plugins/addon-ingress/frontend/src/components/WafRoutesTable';
import { modeChangeConfirm } from '../../../plugins/Plugins/addon-ingress/frontend/src/hooks/useWaf';
import type { WafEvent, WafOverview, WafRouteState } from '../../../plugins/Plugins/addon-ingress/frontend/src/types';

const MODE_PATH = '*/api/ingress/routes/r1/waf';

// The Select popover's scroll area measures itself; jsdom has no ResizeObserver.
class NoopResizeObserver {
  observe() {}
  unobserve() {}
  disconnect() {}
}
globalThis.ResizeObserver ??= NoopResizeObserver;

const baseRoute: WafRouteState = {
  routeId: 'r1',
  host: 'app.example.com',
  pathPrefix: '',
  mode: 'off',
  exclusions: [],
};

function overview(over: Partial<WafOverview> = {}): WafOverview {
  return {
    settings: {
      environmentId: 'env-1',
      paranoiaLevel: 1,
      inboundThreshold: 5,
      requestBodyLimitMiB: 32,
      imageSwitchedAt: '',
      updatedBy: '',
      updatedAt: '',
    },
    routes: [baseRoute],
    installed: true,
    active: false,
    imageAvailable: true,
    image: 'caddy:2.10.2',
    ...over,
  };
}

const event: WafEvent = {
  id: 'e1',
  environmentId: 'env-1',
  routeId: 'r1',
  host: 'app.example.com',
  path: '/search',
  ruleId: 942100,
  message: 'SQL Injection Attack Detected via libinjection',
  severity: 'critical',
  action: 'detected',
  clientNet: '203.0.113.0/24',
  at: '2026-12-19T10:00:00.000000000Z',
};

beforeAll(() => {
  i18n.addResourceBundle('en', 'ingress', ingressBundle, true, true);
  window.McharborHost = {
    ...window.McharborHost,
    environment: {
      snapshot: () => 'env-1',
      subscribe: () => () => undefined,
      list: () => [],
      subscribeList: () => () => undefined,
    },
  };
});

function captureMode() {
  const calls = vi.fn();
  server.use(
    http.put(MODE_PATH, async ({ request }) => {
      calls(await request.json());
      return HttpResponse.json({ success: true, data: {} });
    }),
  );
  return calls;
}

async function pickMode(user: ReturnType<typeof userEvent.setup>, label: string) {
  await user.click(screen.getByRole('button', { name: 'Firewall mode for app.example.com' }));
  await user.click(await screen.findByText(label));
}

describe('modeChangeConfirm', () => {
  it('asks for the image switch only when enabling on a stock controller', () => {
    expect(modeChangeConfirm('off', 'detect', true)).toBe('switch');
    expect(modeChangeConfirm('off', 'detect', false)).toBeNull();
    expect(modeChangeConfirm('detect', 'block', false)).toBeNull();
  });

  it('treats any weaker mode as a lowering of protection', () => {
    expect(modeChangeConfirm('block', 'detect', false)).toBe('down');
    expect(modeChangeConfirm('detect', 'off', false)).toBe('down');
    expect(modeChangeConfirm('block', 'off', true)).toBe('down');
  });
});

describe('WafRoutesTable', () => {
  it('disables the mode selector, naming ingress.waf.manage, when it is missing', async () => {
    grantPermissions(['ingress.waf.view']);
    renderWithProviders(<WafRoutesTable overview={overview()} />);
    const trigger = await screen.findByRole('button', { name: 'Firewall mode for app.example.com' });
    expect(trigger).toBeDisabled();
    expect(trigger.closest('[title]')?.getAttribute('title')).toContain('ingress.waf.manage');
  });

  it('keeps the first enable disabled, naming ingress.manage, for a caller without it', async () => {
    grantPermissions(['ingress.waf.view', 'ingress.waf.manage']);
    const calls = captureMode();
    const user = userEvent.setup();
    renderWithProviders(<WafRoutesTable overview={overview()} />);
    await pickMode(user, 'Detect only');
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText(/ingress\.manage/)).toBeInTheDocument();
    const confirm = within(dialog).getByRole('button', { name: 'Enable firewall' });
    expect(confirm).toBeDisabled();
    await user.click(confirm);
    expect(calls).not.toHaveBeenCalled();
  });

  it('confirms the first enable and sends confirm only after it', async () => {
    grantPermissions(['ingress.waf.view', 'ingress.waf.manage', 'ingress.manage']);
    const calls = captureMode();
    const user = userEvent.setup();
    renderWithProviders(<WafRoutesTable overview={overview()} />);
    await pickMode(user, 'Detect only');
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText(/recreated on the firewall image/)).toBeInTheDocument();
    expect(calls).not.toHaveBeenCalled();
    await user.click(within(dialog).getByRole('button', { name: 'Enable firewall' }));
    await waitFor(() => expect(calls).toHaveBeenCalledTimes(1));
    expect(calls).toHaveBeenCalledWith({ mode: 'detect', confirm: true });
  });

  it('applies a stronger mode on an active controller without a dialog', async () => {
    grantPermissions(['ingress.waf.view', 'ingress.waf.manage']);
    const calls = captureMode();
    const user = userEvent.setup();
    const active = overview({ active: true, routes: [{ ...baseRoute, mode: 'detect' }] });
    renderWithProviders(<WafRoutesTable overview={active} />);
    await pickMode(user, 'Block');
    await waitFor(() => expect(calls).toHaveBeenCalledTimes(1));
    expect(calls).toHaveBeenCalledWith({ mode: 'block', confirm: false });
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('asks before lowering a route and sends nothing until confirmed', async () => {
    grantPermissions(['ingress.waf.view', 'ingress.waf.manage']);
    const calls = captureMode();
    const user = userEvent.setup();
    const active = overview({ active: true, routes: [{ ...baseRoute, mode: 'block' }] });
    renderWithProviders(<WafRoutesTable overview={active} />);
    await pickMode(user, 'Off');
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText(/goes from Block to Off/)).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    expect(calls).not.toHaveBeenCalled();
  });
});

describe('WafRoutesTable tied prefixes', () => {
  it('flags a route whose prefix ties another and explains the strictest mode applies', async () => {
    grantPermissions(['ingress.waf.view', 'ingress.waf.manage']);
    const user = userEvent.setup();
    const tied = overview({
      routes: [
        { ...baseRoute, routeId: 'r1', pathPrefix: '/api', prefixConflict: true },
        { ...baseRoute, routeId: 'r2', pathPrefix: '/API/', prefixConflict: true },
        { ...baseRoute, routeId: 'r3', pathPrefix: '/other' },
      ],
    });
    renderWithProviders(<WafRoutesTable overview={tied} />);
    const flags = await screen.findAllByRole('button', { name: 'View the error' });
    expect(flags).toHaveLength(2);
    await user.click(flags[0]!);
    expect(await screen.findByText(/applies the strictest of their modes/)).toBeInTheDocument();
  });
});

describe('FirewallPanel', () => {
  it('names ingress.waf.view instead of showing events when it is missing', async () => {
    grantPermissions(['ingress.view']);
    renderWithProviders(<FirewallPanel />);
    expect(await screen.findByText(/ingress\.waf\.view/)).toBeInTheDocument();
    expect(screen.queryByText('Events')).not.toBeInTheDocument();
  });
});

describe('WafEventDialog', () => {
  it('excludes a parameter only once its name is valid, for the event route', async () => {
    grantPermissions(['ingress.waf.view', 'ingress.waf.manage']);
    const calls = vi.fn();
    server.use(
      http.post('*/api/ingress/routes/r1/waf/exclusions', async ({ request }) => {
        calls(await request.json());
        return HttpResponse.json({ success: true, data: {} }, { status: 201 });
      }),
    );
    const onOpenChange = vi.fn();
    const user = userEvent.setup();
    renderWithProviders(<WafEventDialog wafEvent={event} onOpenChange={onOpenChange} />);
    const dialog = await screen.findByRole('dialog');
    const submit = within(dialog).getByRole('button', { name: 'Exclude this parameter' });
    await user.type(within(dialog).getByLabelText('Name'), 'q"x');
    expect(submit).toBeDisabled();
    await user.clear(within(dialog).getByLabelText('Name'));
    await user.type(within(dialog).getByLabelText('Name'), 'search');
    await user.click(submit);
    await waitFor(() => expect(calls).toHaveBeenCalledTimes(1));
    expect(calls).toHaveBeenCalledWith({ kind: 'target', ruleId: 942100, targetKind: 'args', targetName: 'search' });
    await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
  });

  it('offers no exclusion for an event without a route', async () => {
    grantPermissions(['ingress.waf.view', 'ingress.waf.manage']);
    renderWithProviders(<WafEventDialog wafEvent={{ ...event, routeId: '' }} onOpenChange={vi.fn()} />);
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText(/could not be tied to a route/)).toBeInTheDocument();
    expect(within(dialog).queryByRole('button', { name: 'Exclude this rule for this route' })).not.toBeInTheDocument();
  });
});
