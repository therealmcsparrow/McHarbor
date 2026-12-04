// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it } from 'vitest';
import type { ContainerInfo } from '@core/types/docker';
import { withSourcedApps } from '@resources/components/globalSearchModel';
import { parseSourceRows, type SourcedLink } from './serviceLinkSources';
import { toLinkedContainers, withSourcedLinks } from './useServiceLinks';

const source = { plugin: 'some-plugin', labelKey: 'links.group', labelNs: 'any' };

function container(id: string, labels: Record<string, string> = {}): ContainerInfo {
  return {
    Id: id,
    Names: [`/${id}`],
    Image: 'nginx',
    State: 'running',
    Status: 'Up',
    Labels: labels,
  } as ContainerInfo;
}

const row = (over: Partial<SourcedLink>): SourcedLink => ({
  name: 'Site',
  url: 'https://site.example.com/',
  ...source,
  ...over,
});

describe('parseSourceRows', () => {
  it('keeps http(s) rows and carries the container and environment ids', () => {
    const rows = parseSourceRows(
      [{ name: 'Blog', url: 'https://blog.example.com', containerId: 'c1', environmentId: 'e1' }],
      source,
    );
    expect(rows).toEqual([
      { name: 'Blog', url: 'https://blog.example.com/', ...source, containerId: 'c1', environmentId: 'e1' },
    ]);
  });

  it('drops a javascript: URL, a credentialed URL and a non-object row, and falls back to the hostname', () => {
    const rows = parseSourceRows(
      [
        { name: 'Bad', url: 'javascript:alert(1)' },
        { name: 'Bad', url: 'https://user:pw@x.example.com' },
        'nope',
        null,
        { url: 'https://plain.example.com/a' },
      ],
      source,
    );
    expect(rows.map((r) => [r.name, r.url])).toEqual([['plain.example.com', 'https://plain.example.com/a']]);
  });

  it('stamps a row that names no environment with the one requested', () => {
    const rows = parseSourceRows([{ url: 'https://a.example.com' }], source, undefined, 'e9');
    expect(rows[0]?.environmentId).toBe('e9');
  });

  it('reads anything but an array as no rows', () => {
    expect(parseSourceRows({ url: 'https://a.example.com' }, source)).toEqual([]);
  });
});

describe('withSourcedLinks', () => {
  const labelled = container('c1', { 'mcharbor.url': 'https://label.example.com' });
  const bare = container('c2');
  const base = toLinkedContainers([labelled, bare], 'h');

  it('adds a row to the container it names, creating the entry for an unlabelled container', () => {
    const merged = withSourcedLinks(
      base,
      [labelled, bare],
      [row({ containerId: 'c1', url: 'https://one.example.com/' }), row({ containerId: 'c2' })],
      'e1',
    );
    expect(merged.map((c) => [c.id, c.links.map((l) => l.url)])).toEqual([
      ['c1', ['https://label.example.com/', 'https://one.example.com/']],
      ['c2', ['https://site.example.com/']],
    ]);
  });

  it('groups rows with no container under one entry per source and marks it', () => {
    const merged = withSourcedLinks(base, [labelled], [row({}), row({ url: 'https://b.example.com/' })], 'e1');
    const group = merged.find((c) => c.source);
    expect(group?.links).toHaveLength(2);
    expect(group?.source).toEqual(source);
  });

  it('skips a row for another environment and a URL a label already advertises', () => {
    const merged = withSourcedLinks(
      base,
      [labelled],
      [row({ environmentId: 'e2' }), row({ url: 'https://label.example.com/' })],
      'e1',
    );
    expect(merged.some((c) => c.source)).toBe(false);
    expect(merged.find((c) => c.id === 'c1')?.links).toHaveLength(1);
  });
});

describe('withSourcedApps', () => {
  it('borrows the container state and environment, and lists the rest without a tag', () => {
    const c = { ...container('c1'), envId: 'e1', envName: 'Prod' };
    const apps = withSourcedApps(
      [],
      [c],
      [row({ containerId: 'c1', environmentId: 'e1' }), row({ url: 'https://b/' })],
    );
    expect(apps[0]).toMatchObject({ envName: 'Prod', containerName: 'c1', state: 'running' });
    expect(apps[1]).toMatchObject({ envName: '', containerId: '', state: undefined });
  });
});
