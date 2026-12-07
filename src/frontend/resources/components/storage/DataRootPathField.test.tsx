// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it, vi } from 'vitest';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { DataRootPathField } from './DataRootPathField';

const reads = vi.fn();

function serveRoot(dataRoot: string) {
  reads.mockReset();
  server.use(
    http.get('*/api/data-root/env-1', () => {
      reads();
      return HttpResponse.json({ success: true, data: { dataRoot, graceHours: 24 } });
    }),
  );
}

function renderField(props: Partial<Parameters<typeof DataRootPathField>[0]> = {}) {
  const onValueChange = vi.fn();
  const onUseDefaultChange = vi.fn();
  renderWithProviders(
    <DataRootPathField
      envId="env-1"
      workload="web"
      sub="config"
      value=""
      onValueChange={onValueChange}
      useDefault={false}
      onUseDefaultChange={onUseDefaultChange}
      label="Host path"
      {...props}
    />,
  );
  return { onValueChange, onUseDefaultChange };
}

describe('DataRootPathField', () => {
  it('is a plain path input when the environment has no root', async () => {
    serveRoot('');
    const { onValueChange } = renderField();
    const input = await screen.findByRole('textbox', { name: 'Host path' });
    await waitFor(() => expect(reads).toHaveBeenCalled());
    await userEvent.type(input, '/');
    expect(onValueChange).toHaveBeenLastCalledWith('/');
    expect(screen.queryByRole('switch')).toBeNull();
  });

  it('is a plain path input when the root cannot be read', async () => {
    server.use(
      http.get('*/api/data-root/env-1', () =>
        HttpResponse.json({ success: false, error: 'No access' }, { status: 403 }),
      ),
    );
    renderField();
    expect(await screen.findByRole('textbox', { name: 'Host path' })).toBeEnabled();
    expect(screen.queryByRole('switch')).toBeNull();
  });

  it('previews the default path read-only and names where it comes from', async () => {
    serveRoot('/srv/data');
    renderField({ useDefault: true });
    await screen.findByRole('switch', { name: 'Use default' });
    const input = screen.getByRole('textbox', { name: 'Host path' });
    expect(input).toHaveValue('/srv/data/web/config');
    expect(input).toHaveAttribute('readonly');
    expect(screen.getByText("From this environment's storage defaults")).toBeInTheDocument();
  });

  it('switches the default off from the toggle', async () => {
    serveRoot('/srv/data');
    const { onUseDefaultChange } = renderField({ useDefault: true });
    await userEvent.click(await screen.findByRole('switch', { name: 'Use default' }));
    expect(onUseDefaultChange).toHaveBeenCalledWith(false);
  });

  it('keeps a typed path editable and offers a reset to the default', async () => {
    serveRoot('/srv/data');
    const { onUseDefaultChange } = renderField({ useDefault: false, value: '/mnt/x' });
    await screen.findByRole('switch', { name: 'Use default' });
    const input = screen.getByRole('textbox', { name: 'Host path' });
    expect(input).toHaveValue('/mnt/x');
    await userEvent.click(screen.getByRole('button', { name: 'Reset to default' }));
    expect(onUseDefaultChange).toHaveBeenCalledWith(true);
  });

  it.each([true, false])(
    'keeps the reset slot and the hint line in the layout with useDefault=%s',
    async (useDefault) => {
      serveRoot('/srv/data');
      renderField({ useDefault, value: '/mnt/x' });
      await screen.findByRole('switch', { name: 'Use default' });
      const reset = screen.getByLabelText('Reset to default');
      expect(screen.getByText("From this environment's storage defaults")).toBeInTheDocument();
      if (useDefault) {
        expect(reset).toBeDisabled();
        expect(reset).toHaveAttribute('aria-hidden', 'true');
        expect(screen.queryByRole('button', { name: 'Reset to default' })).toBeNull();
      } else {
        expect(reset).toBeEnabled();
        expect(screen.getByText("From this environment's storage defaults")).toHaveAttribute('aria-hidden', 'true');
      }
    },
  );

  it('shows a name placeholder in the preview until the workload has a name', async () => {
    serveRoot('/srv/data');
    renderField({ useDefault: true, workload: '' });
    expect(await screen.findByDisplayValue('/srv/data/<name>/config')).toBeInTheDocument();
  });

  it('turns the default off when a folder is picked, opening the picker at the root', async () => {
    serveRoot('/srv/data');
    const asked: string[] = [];
    server.use(
      http.get('*/api/data-root/env-1/browse', ({ request }) => {
        asked.push(new URL(request.url).searchParams.get('path') ?? '');
        return HttpResponse.json({
          success: true,
          data: { path: '/srv/data', parent: '/srv', entries: [], truncated: false, containerView: false },
        });
      }),
    );
    grantPermissions(['data_root.browse']);
    const { onValueChange, onUseDefaultChange } = renderField({ useDefault: true });
    await screen.findByRole('switch', { name: 'Use default' });
    await userEvent.click(screen.getByRole('button', { name: 'Browse folders' }));
    const select = await screen.findByRole('button', { name: 'Select this folder' });
    await waitFor(() => expect(select).toBeEnabled());
    await userEvent.click(select);
    expect(asked).toEqual(['/srv/data']);
    expect(onValueChange).toHaveBeenCalledWith('/srv/data');
    expect(onUseDefaultChange).toHaveBeenCalledWith(false);
  });
});
