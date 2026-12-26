// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
// @ts-expect-error -- jsdom ships no types; the part used here is typed below
import * as jsdom from 'jsdom';
import { describe, expect, it, vi } from 'vitest';

const PLUGINS = join(dirname(fileURLToPath(import.meta.url)), '../../../plugins/Plugins');
const { JSDOM } = jsdom as {
  JSDOM: new (html: string, options: Record<string, unknown>) => { window: Window & typeof globalThis };
};

type Handle = { cleanup: () => void; update: (patch: Record<string, unknown>) => void };
type Bundle = { mount: (el: HTMLElement, ctx: unknown) => Handle };

const WAIT = { timeout: 4000 };

// The dialog shows the form and the guide at the same time, from one bundle.
describe('a secrets plugin shows its form and its guide side by side', () => {
  it.each(['vault', 'infisical', 'bitwarden', '1password', 'keeper'])('secrets-%s', async (name) => {
    const slug = `secrets-${name}`;
    const { window } = new JSDOM('<!doctype html><body><div id="form"></div><div id="guide"></div></body>', {
      runScripts: 'outside-only',
      url: 'http://localhost/',
      pretendToBeVisual: true,
    });
    window.eval(readFileSync(join(PLUGINS, slug, 'frontend', `${slug}.umd.cjs`), 'utf8'));
    const bundle = (window as unknown as Record<string, Bundle>)[`McharborPlugin_${slug.replaceAll('-', '_')}`]!;
    const formEl = window.document.getElementById('form')!;
    const guideEl = window.document.getElementById('guide')!;
    const ctx = { value: {}, onChange: () => {}, onError: () => {}, mode: 'create' };

    const form = bundle.mount(formEl, { ...ctx, kind: 'config_form', t: (key: string) => key });
    const guide = bundle.mount(guideEl, { ...ctx, kind: 'setup_guide', t: (key: string) => key });
    await vi.waitFor(() => {
      expect(guideEl.querySelectorAll('ol > li').length).toBeGreaterThanOrEqual(5);
      expect(formEl.textContent).not.toBe('');
    }, WAIT);
    expect(guideEl.textContent).toContain('${secret:ext://');
    expect(formEl.querySelector('ol')).toBeNull();

    form.update({ t: (key: string) => `form ${key}` });
    await vi.waitFor(() => expect(formEl.textContent).toContain('form '), WAIT);
    expect(guideEl.textContent).not.toContain('form ');

    guide.cleanup();
    await vi.waitFor(() => expect(guideEl.textContent).toBe(''), WAIT);
    expect(formEl.textContent).toContain('form ');
    form.cleanup();
    await vi.waitFor(() => expect(formEl.textContent).toBe(''), WAIT);
    window.close();
  });
});
