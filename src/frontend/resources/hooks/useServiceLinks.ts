// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMemo } from 'react';
import type { ContainerInfo } from '@core/types/docker';
import { parseServiceLinks, type ServiceLink } from '@resources/utils/service-links';
import { useEnvironmentStore } from '@resources/stores/environment';
import { useContainers } from './useContainers';
import { useServiceLinkSources, type ServiceLinkSourceRef, type SourcedLink } from './serviceLinkSources';
import { browserServiceHost, useCurrentServiceHost, useServiceHostResolver } from './useServiceHost';

/** A container that declares at least one link, with what a launcher needs to draw it. */
export type LinkedContainer = {
  id: string;
  name: string;
  image: string;
  stack: string | null;
  state: string;
  status: string;
  links: ServiceLink[];
  /** Set on an entry a plugin's link source made up, which has no container behind it. */
  source?: ServiceLinkSourceRef;
};

/** The host McHarbor is opened on, the only host a `{{host}}` template can honestly mean. */
export function currentServiceHost(): string | undefined {
  return browserServiceHost();
}

export function containerServiceLinks(container: Pick<ContainerInfo, 'Labels'>, host = currentServiceHost()) {
  return parseServiceLinks(container.Labels, { host });
}

function stackOf(c: ContainerInfo): string | null {
  return c.StackName ?? c.Labels?.['com.docker.compose.project'] ?? null;
}

export function toLinkedContainers(containers: ContainerInfo[], host = currentServiceHost()): LinkedContainer[] {
  const out: LinkedContainer[] = [];
  for (const c of containers) {
    const links = parseServiceLinks(c.Labels, { host });
    if (links.length === 0) continue;
    out.push({
      id: c.Id,
      name: (c.Names?.[0] ?? c.Id).replace(/^\//, ''),
      image: c.Image ?? '',
      stack: stackOf(c),
      state: c.State,
      status: c.Status ?? '',
      links,
    });
  }
  return out.sort((a, b) => a.name.localeCompare(b.name));
}

function linkedEntry(c: ContainerInfo, links: ServiceLink[]): LinkedContainer {
  return {
    id: c.Id,
    name: (c.Names?.[0] ?? c.Id).replace(/^\//, ''),
    image: c.Image ?? '',
    stack: stackOf(c),
    state: c.State,
    status: c.Status ?? '',
    links,
  };
}

/**
 * Adds the links plugins report to the label-derived list. A row naming a container of this
 * environment joins that container's entry; any other row for this environment (or for none)
 * becomes one entry per source, since there is no container whose state it could show.
 * A URL already advertised by a label is never listed twice.
 */
export function withSourcedLinks(
  base: LinkedContainer[],
  containers: ContainerInfo[],
  rows: SourcedLink[],
  currentEnv: string | null,
): LinkedContainer[] {
  const out = base.map((c) => ({ ...c, links: [...c.links] }));
  const known = new Set(out.flatMap((c) => c.links.map((l) => l.url)));
  const standalone = new Map<string, LinkedContainer>();
  for (const row of rows) {
    if (known.has(row.url)) continue;
    if (row.environmentId && currentEnv && row.environmentId !== currentEnv) continue;
    known.add(row.url);
    const link = { name: row.name, url: row.url };
    const own = row.containerId ? out.find((c) => c.id === row.containerId) : undefined;
    const container = row.containerId && !own ? containers.find((c) => c.Id === row.containerId) : undefined;
    if (own) {
      own.links.push(link);
    } else if (container) {
      out.push(linkedEntry(container, [link]));
    } else {
      const key = `${row.plugin}/${row.labelKey}`;
      const group = standalone.get(key) ?? {
        id: `source:${key}`,
        name: '',
        image: '',
        stack: null,
        state: '',
        status: '',
        links: [],
        source: { plugin: row.plugin, labelKey: row.labelKey, labelNs: row.labelNs },
      };
      group.links.push(link);
      standalone.set(key, group);
    }
  }
  out.sort((a, b) => a.name.localeCompare(b.name));
  return [...out, ...[...standalone.values()].sort((a, b) => a.id.localeCompare(b.id))];
}

/** Linked containers of the current environment, from the shared containers query plus any plugin link source. */
export function useLinkedContainers() {
  const query = useContainers(true);
  const currentEnv = useEnvironmentStore((state) => state.currentId);
  const resolveHost = useServiceHostResolver();
  const host = useCurrentServiceHost();
  const rows = useServiceLinkSources(
    resolveHost,
    useMemo(() => [currentEnv], [currentEnv]),
  );
  const data = useMemo(
    () => withSourcedLinks(toLinkedContainers(query.data ?? [], host), query.data ?? [], rows, currentEnv),
    [query.data, rows, currentEnv, host],
  );
  return { ...query, data };
}

/** Every link of one Compose project, aggregated from its containers. */
export function useStackServiceLinks(stackName: string): ServiceLink[] {
  const { data } = useLinkedContainers();
  return useMemo(() => {
    const seen = new Set<string>();
    const out: ServiceLink[] = [];
    for (const c of data) {
      if (c.stack !== stackName) continue;
      for (const l of c.links) {
        if (seen.has(l.url)) continue;
        seen.add(l.url);
        out.push(l);
      }
    }
    return out;
  }, [data, stackName]);
}
