// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { act } from 'react';
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import { i18n } from '../../../../../../frontend/test/i18n';
import { grantPermissions } from '../../../../../../frontend/test/permissions';
import { renderWithProviders } from '../../../../../../frontend/test/render';
import podmanBundle from '../../../i18n/en/podman.json';
import { KubePlayDialog } from './KubePlayDialog';
import { QuadletEditorDialog } from './QuadletEditorDialog';

// The data hooks are stubbed: the bundle directory cannot resolve the host's msw or
// testing-library copies, and these tests are about what the forms send.
const state = vi.hoisted(() => ({
  defaults: { root: '/srv/data', allowed: true },
  saved: [] as unknown[],
  played: [] as unknown[],
}));

vi.mock('../hooks/useDataRootDefault', () => ({ useDataRootDefault: () => state.defaults }));
vi.mock('../hooks/useQuadlets', () => ({
  useQuadletContent: () => ({ data: undefined, isLoading: false }),
  useSaveQuadlet: () => ({ isPending: false, mutate: (input: unknown) => state.saved.push(input) }),
}));
vi.mock('../hooks/usePodman', () => ({
  usePlayKube: () => ({ isPending: false, mutate: (input: unknown) => state.played.push(input) }),
}));

beforeAll(() => {
  i18n.addResourceBundle('en', 'podman', podmanBundle, true, true);
});

beforeEach(() => {
  grantPermissions('*');
  state.defaults = { root: '/srv/data', allowed: true };
  state.saved = [];
  state.played = [];
});

function type(el: HTMLElement, value: string) {
  const proto = el instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
  act(() => {
    // React tracks the value through the prototype setter, so a plain assignment would not fire onChange.
    Reflect.set(proto, 'value', value, el);
    el.dispatchEvent(new Event('input', { bubbles: true }));
  });
}

function click(el: HTMLElement) {
  act(() => el.click());
}

function renderQuadletEditor() {
  const view = renderWithProviders(<QuadletEditorDialog editing={null} open onOpenChange={() => undefined} />);
  const name = view.getByLabelText('File name') as HTMLInputElement;
  const content = view.getByLabelText('Unit file') as HTMLTextAreaElement;
  return { view, name, content };
}

describe('quadlet editor data-root default', () => {
  it('pre-fills <root>/<unit>/<unit>/data with Use default on and saves it', () => {
    const { view, name, content } = renderQuadletEditor();
    const toggle = view.getByRole('switch', { name: "Use the environment's data folder" });
    expect(toggle.getAttribute('aria-checked')).toBe('true');
    type(name, 'web.container');
    expect(content.value).toBe('[Container]\nImage=\nVolume=/srv/data/web/web/data:/data\n');
    expect(view.getByText('Host folder, mounted at /data: /srv/data/web/web/data')).toBeTruthy();
    click(view.getByRole('button', { name: 'Save' }));
    expect(state.saved).toEqual([
      { name: 'web.container', content: '[Container]\nImage=\nVolume=/srv/data/web/web/data:/data\n' },
    ]);
  });

  it('drops the default when switched off and never overwrites what the operator typed', () => {
    const { view, name, content } = renderQuadletEditor();
    type(name, 'web.container');
    const toggle = view.getByRole('switch', { name: "Use the environment's data folder" });
    click(toggle);
    expect(content.value).toBe('');
    click(toggle);
    type(content, '[Container]\nImage=x\n');
    click(toggle);
    expect(content.value).toBe('[Container]\nImage=x\n');
  });

  it('leaves the default off and names host_self.manage for a caller without it', () => {
    state.defaults = { root: '/srv/data', allowed: false };
    const { view, name, content } = renderQuadletEditor();
    const toggle = view.getByRole('switch', { name: "Use the environment's data folder" });
    expect(toggle.getAttribute('aria-checked')).toBe('false');
    expect(toggle.hasAttribute('disabled')).toBe(true);
    expect(view.getByText('Saving a host folder needs the host_self.manage permission.')).toBeTruthy();
    type(name, 'web.container');
    expect(content.value).toBe('');
  });

  it('offers no default on an environment without a data root', () => {
    state.defaults = { root: '', allowed: true };
    const { view, name, content } = renderQuadletEditor();
    expect(view.queryByRole('switch')).toBeNull();
    type(name, 'web.container');
    expect(content.value).toBe('');
  });
});

describe('kube play data-root default', () => {
  it('pre-fills <root>/<pod>/<container>/data as a hostPath and plays it', () => {
    const view = renderWithProviders(<KubePlayDialog open onOpenChange={() => undefined} />);
    type(view.getByLabelText('Pod name'), 'web');
    type(view.getByLabelText('Container name'), 'app');
    const yaml = (view.getByLabelText('Kubernetes YAML') as HTMLTextAreaElement).value;
    expect(yaml).toContain('      path: /srv/data/web/app/data\n');
    click(view.getByRole('button', { name: 'Play YAML' }));
    expect(state.played).toEqual([{ yaml, replace: false }]);
  });

  it('is the plain YAML box when Use default is off', () => {
    const view = renderWithProviders(<KubePlayDialog open onOpenChange={() => undefined} />);
    click(view.getByRole('switch', { name: "Use the environment's data folder" }));
    expect(view.queryByLabelText('Pod name')).toBeNull();
    expect((view.getByLabelText('Kubernetes YAML') as HTMLTextAreaElement).value).toBe('');
  });
});
