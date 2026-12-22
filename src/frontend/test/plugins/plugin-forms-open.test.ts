// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { existsSync, readdirSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
// @ts-expect-error -- jsdom ships no types; the part used here is typed below
import * as jsdom from 'jsdom';
import { describe, expect, it } from 'vitest';

const PLUGINS = join(dirname(fileURLToPath(import.meta.url)), '../../../plugins/Plugins');

type Console = { on: (event: 'jsdomError' | 'error', listener: (problem: unknown) => void) => void };
type Page = { window: Window & typeof globalThis };
const { JSDOM, VirtualConsole } = jsdom as {
  JSDOM: new (html: string, options: Record<string, unknown>) => Page;
  VirtualConsole: new () => Console;
};

type Values = Record<string, string>;
type Handle = { cleanup: () => void; update?: (patch: { value: Values }) => void };
type Bundle = { mount: (el: HTMLElement, ctx: unknown) => Handle | (() => void) };

function flatten(node: unknown, prefix = ''): Values {
  const out: Values = {};
  for (const [key, value] of Object.entries(node as Record<string, unknown>)) {
    if (value !== null && typeof value === 'object') Object.assign(out, flatten(value, `${prefix}${key}.`));
    else out[prefix + key] = String(value);
  }
  return out;
}

// snapshot_config is left out: no McHarbor screen opens that slot yet.
function declaredSlots(): [string, string][] {
  return readdirSync(PLUGINS).flatMap((slug) => {
    const manifest = join(PLUGINS, slug, 'plugin.yaml');
    if (!existsSync(manifest)) return [];
    const text = readFileSync(manifest, 'utf8');
    if (/resource:\s*"?snapshot_config/.test(text)) return [];
    const kinds = new Set([...text.matchAll(/kind:\s*"?(config_form|setup_guide)/g)].map((m) => m[1]!));
    return [...kinds].map((kind): [string, string] => [slug, kind]);
  });
}

const settle = () => new Promise((resolve) => setTimeout(resolve, 50));

// Mounts the committed bundle the way PluginFormOutlet does, in a page that shares nothing.
async function openSlot(slug: string, kind: string) {
  const errors: string[] = [];
  const missing = new Set<string>();
  const virtualConsole = new VirtualConsole();
  virtualConsole.on('jsdomError', (problem) => errors.push(String(problem)));
  virtualConsole.on('error', (problem) => errors.push(String(problem)));
  const { window } = new JSDOM('<!doctype html><body><div id="slot"></div></body>', {
    runScripts: 'outside-only',
    url: 'http://localhost/',
    pretendToBeVisual: true,
    virtualConsole,
  });
  const locale = join(PLUGINS, slug, 'i18n/en/common.json');
  const texts = existsSync(locale) ? flatten(JSON.parse(readFileSync(locale, 'utf8'))) : {};
  const t = (key: string) => {
    const text = texts[key] ?? texts[`plugin.${key}`];
    if (text === undefined) missing.add(key);
    return text ?? key;
  };

  window.eval(readFileSync(join(PLUGINS, slug, 'frontend', `${slug}.umd.cjs`), 'utf8'));
  const bundle = (window as unknown as Record<string, Bundle>)[`McharborPlugin_${slug.replaceAll('-', '_')}`]!;
  const el = window.document.getElementById('slot')!;
  let emitted: Values = {};
  let handle: Handle | undefined;
  const onChange = (next: Values) => {
    emitted = next;
    handle?.update?.({ value: next });
  };
  const mounted = bundle.mount(el, { value: {}, onChange, onError: () => {}, kind, mode: 'create', t });
  handle = typeof mounted === 'function' ? { cleanup: mounted } : mounted;
  await settle();

  const text = el.textContent ?? '';
  const input = el.querySelector<HTMLInputElement>(
    'input:not([type=checkbox], [type=radio], [type=hidden], [readonly])',
  );
  if (kind === 'config_form' && input) {
    Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, 'value')!.set!.call(input, 'abc');
    input.dispatchEvent(new window.Event('input', { bubbles: true }));
    await settle();
  }
  const typed = input?.value;
  handle.cleanup();
  await settle();
  window.close();
  return { text, errors, missing: [...missing], typed, emitted, hasInput: input !== null };
}

describe('every plugin form opens the way McHarbor mounts it', () => {
  it.each(declaredSlots())('%s %s', async (slug, kind) => {
    const result = await openSlot(slug, kind);
    expect(result.errors).toEqual([]);
    expect(result.missing).toEqual([]);
    expect(result.text.trim()).not.toBe('');
    if (kind === 'config_form' && result.hasInput) {
      expect(result.typed).toBe('abc');
      expect(Object.values(result.emitted)).toContain('abc');
    }
  });
});
