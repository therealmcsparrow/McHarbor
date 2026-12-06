// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it } from 'vitest';
import { isValidPublicHost, parseServiceLinks, resolveServiceHost, safeServiceUrl } from './service-links';

describe('parseServiceLinks', () => {
  it('reads a single mcharbor.url', () => {
    expect(parseServiceLinks({ 'mcharbor.url': 'https://app.example.com' })).toEqual([
      { name: 'app.example.com', url: 'https://app.example.com/' },
    ]);
  });

  it('splits mcharbor.urls on commas and newlines and honours Name=url', () => {
    const labels = {
      'mcharbor.urls': 'Web=https://a.example.com,http://b.example.com:8080/x?y=1\nAdmin=https://a.example.com/admin',
    };
    expect(parseServiceLinks(labels)).toEqual([
      { name: 'Web', url: 'https://a.example.com/' },
      { name: 'b.example.com', url: 'http://b.example.com:8080/x?y=1' },
      { name: 'Admin', url: 'https://a.example.com/admin' },
    ]);
  });

  it('reads mcharbor.url.<name> and the read-only compat labels', () => {
    const labels = {
      'mcharbor.url.grafana': 'https://g.example.com',
      'homepage.href': 'https://h.example.com',
      'homepage.name': 'Home',
      'x-arcane.urls': 'https://x.example.com',
    };
    expect(parseServiceLinks(labels).map((l) => l.name)).toEqual(['x.example.com', 'grafana', 'Home']);
  });

  it('de-duplicates identical urls', () => {
    const labels = { 'mcharbor.url': 'https://a.example.com', 'mcharbor.urls': 'https://a.example.com/' };
    expect(parseServiceLinks(labels)).toHaveLength(1);
  });

  it('substitutes {{host}} only when a safe host is supplied', () => {
    const labels = { 'mcharbor.url': 'http://{{host}}:3000' };
    expect(parseServiceLinks(labels)).toEqual([]);
    expect(parseServiceLinks(labels, { host: 'nas.lan' })[0]?.url).toBe('http://nas.lan:3000/');
    expect(parseServiceLinks(labels, { host: 'evil.com/@x' })).toEqual([]);
  });

  it('caps the number of links', () => {
    const urls = Array.from({ length: 50 }, (_, i) => `https://h${i}.example.com`).join(',');
    expect(parseServiceLinks({ 'mcharbor.urls': urls })).toHaveLength(20);
  });

  it('handles missing labels', () => {
    expect(parseServiceLinks(undefined)).toEqual([]);
    expect(parseServiceLinks({})).toEqual([]);
  });
});

describe('safeServiceUrl hostile inputs', () => {
  const hostile = [
    'javascript:alert(1)',
    'JaVaScRiPt:alert(1)',
    ' javascript:alert(1)',
    'java\tscript:alert(1)',
    'data:text/html,<script>alert(1)</script>',
    'vbscript:msgbox(1)',
    'file:///etc/passwd',
    'ftp://example.com',
    'ssh://example.com',
    '//example.com',
    '/relative/path',
    'example.com',
    'http://',
    'https://',
    'http://user:pass@example.com',
    'https://google.com@evil.example.com',
    'http://exa mple.com',
    'http://example.com/a\nb',
    'http://example.com/\u0000',
    `https://example.com/${'a'.repeat(3000)}`,
    'http://{{host}}.{{host}}{{',
    '',
    '   ',
  ];
  it.each(hostile)('rejects %j', (raw) => {
    expect(safeServiceUrl(raw)).toBeNull();
  });

  it('never emits a non-http(s) url for any label value', () => {
    for (const raw of hostile) {
      for (const key of ['mcharbor.url', 'mcharbor.urls', 'mcharbor.url.x', 'homepage.href']) {
        for (const link of parseServiceLinks({ [key]: raw })) {
          expect(link.url).toMatch(/^https?:\/\//);
        }
      }
    }
  });

  it('accepts ordinary http and https', () => {
    expect(safeServiceUrl('http://192.168.1.5:8080')).toBe('http://192.168.1.5:8080/');
    expect(safeServiceUrl('https://[::1]:8443/x')).toBe('https://[::1]:8443/x');
  });
});

describe('environment public host', () => {
  it('prefers the environment public host over the browser host', () => {
    expect(resolveServiceHost('nas.lan', 'mcharbor.local')).toBe('nas.lan');
    expect(resolveServiceHost('', 'mcharbor.local')).toBe('mcharbor.local');
    expect(resolveServiceHost(undefined, 'mcharbor.local')).toBe('mcharbor.local');
    expect(resolveServiceHost(undefined, undefined)).toBeUndefined();
  });

  it('ignores a public host that is not a plain host', () => {
    expect(resolveServiceHost('evil.com/@x', 'mcharbor.local')).toBe('mcharbor.local');
    expect(resolveServiceHost('http://nas.lan', 'mcharbor.local')).toBe('mcharbor.local');
  });

  it('substitutes {{host}} with the public host, port included', () => {
    const labels = { 'mcharbor.url': 'http://{{host}}/app' };
    expect(parseServiceLinks(labels, { host: resolveServiceHost('nas.lan:8443', 'x') })[0]?.url).toBe(
      'http://nas.lan:8443/app',
    );
    expect(parseServiceLinks(labels, { host: resolveServiceHost('[2001:db8::1]', 'x') })[0]?.url).toBe(
      'http://[2001:db8::1]/app',
    );
  });

  it('validates what the form may send', () => {
    for (const ok of ['', ' nas.lan ', 'nas.lan:8443', '192.168.1.5', '[::1]:80'])
      expect(isValidPublicHost(ok)).toBe(true);
    for (const bad of ['http://nas.lan', 'nas.lan/x', 'nas.lan:0', 'nas.lan:70000', 'a b', 'u@nas.lan', 'nas.lan:08'])
      expect(isValidPublicHost(bad)).toBe(false);
  });
});
