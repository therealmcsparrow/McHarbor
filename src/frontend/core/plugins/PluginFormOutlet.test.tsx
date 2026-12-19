// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { afterEach, describe, expect, it, vi } from 'vitest';
import { render, waitFor } from '@testing-library/react';
import { PluginFormOutlet } from './PluginFormOutlet';
import { ProviderFormOutlet } from './ProviderFormOutlet';

vi.mock('./loader', () => ({
  usePluginForms: () => [{ plugin_slug: 'sample-form', resource: 'channel', kind: 'config_form' }],
  usePluginInstalled: () => [{ slug: 'sample-form', version: '1', bundle_mtime: 1 }],
}));

type MountCtx = { value: Record<string, string>; onChange: (next: Record<string, string>) => void };

describe('PluginFormOutlet callbacks', () => {
  afterEach(() => {
    delete (window as unknown as Record<string, unknown>).McharborPlugin_sample_form;
  });

  it('calls the newest onChange, not the one from the render that mounted the bundle', async () => {
    let captured: MountCtx | null = null;
    (window as unknown as Record<string, unknown>).McharborPlugin_sample_form = {
      mount: (_el: HTMLElement, ctx: MountCtx) => {
        captured = ctx;
        return () => {};
      },
    };
    const first = vi.fn();
    const second = vi.fn();
    const ui = (onChange: (next: Record<string, string>) => void) => (
      <PluginFormOutlet resource="channel" kind="config_form" value={{}} onChange={onChange} />
    );
    const view = render(ui(first));
    const script = await waitFor(() => {
      const el = document.head.querySelector<HTMLScriptElement>('script[src*="sample-form"]');
      if (!el) throw new Error('bundle script not requested');
      return el;
    });
    script.onload?.(new Event('load'));
    await waitFor(() => expect(captured).not.toBeNull());
    view.rerender(ui(second));
    (captured as unknown as MountCtx).onChange({ a: '1' });
    expect(second).toHaveBeenCalledWith({ a: '1' });
    expect(first).not.toHaveBeenCalled();
  });
});

describe('PluginFormOutlet autofill guard', () => {
  const globals: Record<string, unknown> = window as never;

  afterEach(() => {
    delete globals.McharborPlugin_sample_form;
  });

  async function mountWithPasswordInput(mode: 'create' | 'edit'): Promise<HTMLElement> {
    const held: { host?: HTMLElement } = {};
    globals.McharborPlugin_sample_form = {
      mount: (el: HTMLElement) => {
        held.host = el;
        const input = document.createElement('input');
        input.type = 'password';
        el.appendChild(input);
        return () => {};
      },
    };
    render(<PluginFormOutlet resource="channel" kind="config_form" value={{}} onChange={vi.fn()} mode={mode} />);
    const script = await waitFor(() => {
      const el = document.head.querySelector<HTMLScriptElement>('script[src*="sample-form"]');
      if (!el) throw new Error('bundle script not requested');
      return el;
    });
    script.onload?.(new Event('load'));
    return waitFor(() => {
      if (!held.host) throw new Error('bundle not mounted');
      return held.host;
    });
  }

  it('marks a password input of an edit form as new-password, so a password manager does not fill it', async () => {
    const host = await mountWithPasswordInput('edit');
    await waitFor(() => expect(host.querySelector('input')?.autocomplete).toBe('new-password'));

    const late = document.createElement('input');
    late.type = 'password';
    host.appendChild(late);
    await waitFor(() => expect(late.autocomplete).toBe('new-password'));
  });

  it('reaches the storage and AI edit forms through ProviderFormOutlet', async () => {
    const held: { host?: HTMLElement } = {};
    globals.McharborPlugin_sample_form = {
      mount: (el: HTMLElement) => {
        held.host = el;
        const input = document.createElement('input');
        input.type = 'password';
        el.appendChild(input);
        return () => {};
      },
    };
    render(<ProviderFormOutlet resource="channel" kind="config_form" keyName="" mode="edit" />);
    const script = await waitFor(() => {
      const el = document.head.querySelector<HTMLScriptElement>('script[src*="sample-form"]');
      if (!el) throw new Error('bundle script not requested');
      return el;
    });
    script.onload?.(new Event('load'));
    await waitFor(() => expect(held.host?.querySelector('input')?.autocomplete).toBe('new-password'));
  });

  it('leaves a create form alone', async () => {
    const host = await mountWithPasswordInput('create');
    expect(host.querySelector('input')?.autocomplete).not.toBe('new-password');
  });
});
