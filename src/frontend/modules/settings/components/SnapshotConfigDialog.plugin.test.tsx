// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { renderWithProviders } from '@/test/render';
import { SnapshotConfigDialog } from './SnapshotConfigDialog';

const forms = vi.hoisted(() => ({
  list: [] as { resource: string; kind: string; key: string; plugin_slug: string }[],
}));

vi.mock('@core/plugins/loader', async (original) => ({
  ...(await original<object>()),
  usePluginForms: () => forms.list,
}));
vi.mock('@core/plugins/PluginFormOutlet', () => ({
  PluginFormOutlet: ({
    kind,
    keyName,
    mode,
    value,
    onChange,
  }: {
    kind: string;
    keyName: string;
    mode?: string;
    value: Record<string, string>;
    onChange: (next: Record<string, string>) => void;
  }) => (
    <div>
      <p>{`plugin ${kind} ${keyName} ${mode ?? ''}`}</p>
      {kind === 'config_form' && (
        <input aria-label="plugin url" onChange={(e) => onChange({ ...value, api_url: e.target.value })} />
      )}
    </div>
  ),
}));
vi.mock('../hooks/useSnapshotAdapters', () => ({
  useSnapshotAdapters: () => adapters,
}));

const adapters = {
  isLoading: false,
  data: {
    truenas: {
      Driver: 'truenas',
      DisplayName: 'TrueNAS',
      Slug: 'snapshot-truenas',
      ConfigSchema: [{ key: 'api_url', type: 'string', label: 'API URL' }],
    },
  },
};

const open = (onSave = vi.fn()) => {
  renderWithProviders(<SnapshotConfigDialog open presetDriver="truenas" onOpenChange={vi.fn()} onSave={onSave} />);
  return onSave;
};

describe('the snapshot dialog with a plugin driver', () => {
  beforeEach(() => {
    vi.stubGlobal(
      'ResizeObserver',
      class {
        observe() {}
        unobserve() {}
        disconnect() {}
      },
    );
    forms.list = [];
  });

  it("opens the plugin's own form and guide, and saves what was typed there", async () => {
    forms.list = ['config_form', 'setup_guide'].map((kind) => ({
      resource: 'snapshot_config',
      kind,
      key: 'truenas',
      plugin_slug: 'snapshot-truenas',
    }));
    const onSave = open();
    expect(screen.getByText('plugin config_form truenas create')).toBeInTheDocument();
    expect(screen.queryByText('API URL')).not.toBeInTheDocument();

    expect(screen.queryByText(/plugin setup_guide/)).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Setup guide' }));
    expect(screen.getByText(/plugin setup_guide truenas/)).toBeInTheDocument();

    await userEvent.type(screen.getByLabelText('plugin url'), 'https://nas');
    await userEvent.click(screen.getByRole('button', { name: /save/i }));
    expect(onSave).toHaveBeenCalledWith(
      expect.objectContaining({ driver: 'truenas', config: { api_url: 'https://nas' } }),
    );
  });

  it('falls back to its own fields, without a guide, for a driver that ships no form', () => {
    open();
    expect(screen.getByText('API URL')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Setup guide' })).not.toBeInTheDocument();
  });
});
