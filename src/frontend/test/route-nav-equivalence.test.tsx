// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { existsSync, readFileSync, writeFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { isValidElement, type ReactElement, type ReactNode } from 'react';
import { matchRoutes, type RouteObject } from 'react-router';
import { describe, expect, it } from 'vitest';
import { router } from '@core/router';
import type { NavItem, NavSection } from '@core/contracts/navigation';
import { hostNav } from '@resources/layout/sidebar-data';
import { navCommands } from '@resources/components/globalSearchModel';

// The route table and the nav tree were hand-listed until Phase 7 of the modular-core plan and are
// generated from module declarations since. This fixture was recorded from the hand lists before
// the change; the generated output must describe the same app. Re-record only for an intended
// route or nav change: UPDATE_ROUTE_NAV_FIXTURE=1 npx vitest run test/route-nav-equivalence.test.tsx
const FIXTURE = resolve(__dirname, 'fixtures/route-nav-before.json');

type LazyLike = { $$typeof: symbol; _payload?: { _result?: unknown } };

function describeLazy(component: LazyLike): string {
  const loader = component._payload?._result;
  const src = typeof loader === 'function' ? loader.toString() : String(loader);
  // Vitest hands the loader over already resolved (`__vite_ssr_dynamic_import__("/modules/x/pages/Y.tsx")`),
  // so an alias and a relative specifier for the same page compare equal.
  const spec = /(?:\bimport|__vite_ssr_dynamic_import__)\(\s*["']([^"']+)["']/.exec(src)?.[1];
  const named = /\.then\(\s*\(?\s*(\w+)\s*\)?\s*=>\s*\(\{\s*default:\s*\1\.(\w+)/.exec(src)?.[2];
  const file = (spec ?? '?')
    .replace(/^\//, '')
    .replace(/^@modules\//, 'modules/')
    .replace(/^@core\//, 'core/')
    .replace(/\.tsx?$/, '');
  return `${file}#${named ?? 'default'}`;
}

function typeName(type: unknown): string {
  if (typeof type === 'string') return type;
  if (typeof type === 'function') return type.name || 'anonymous';
  if (type && typeof type === 'object') {
    const t = type as LazyLike & { displayName?: string; render?: { name?: string } };
    if (t._payload) return `lazy(${describeLazy(t)})`;
    return t.displayName ?? t.render?.name ?? 'object';
  }
  return String(type);
}

function describeElement(node: ReactNode): unknown {
  if (!isValidElement(node)) return node ?? null;
  const el = node as ReactElement<{ children?: ReactNode; to?: string; replace?: boolean }>;
  const name = typeName(el.type);
  if (name === 'Navigate') return { redirect: el.props.to, replace: Boolean(el.props.replace) };
  if (name === 'SuspenseWrapper') return { page: typeName((el.props.children as ReactElement).type) };
  const children = el.props.children;
  return children === undefined ? { component: name } : { component: name, children: describeElement(children) };
}

type RouteSnapshot = {
  path?: string;
  index?: boolean;
  handle?: unknown;
  errorElement: boolean;
  element: unknown;
  children?: RouteSnapshot[];
};

function snapshotRoutes(routes: RouteObject[]): RouteSnapshot[] {
  return routes.map((r) => {
    const out: RouteSnapshot = { errorElement: r.errorElement != null, element: describeElement(r.element) };
    if (r.path !== undefined) out.path = r.path;
    if (r.index) out.index = true;
    if (r.handle !== undefined) out.handle = r.handle;
    if (r.children?.length) out.children = snapshotRoutes(r.children);
    return out;
  });
}

function snapshotItem(item: NavItem) {
  return {
    to: item.to,
    labelKey: item.labelKey,
    icon: typeName(item.icon),
    permission: item.permission ?? null,
    matchPaths: item.matchPaths ?? null,
  };
}

function snapshotSection(section: NavSection) {
  return {
    id: section.id,
    labelKey: section.labelKey ?? null,
    icon: section.icon ? typeName(section.icon) : null,
    items: section.items.map(snapshotItem),
  };
}

function currentNav() {
  const host = hostNav();
  return {
    // Plugin sections sit between these two lists at runtime; they come from the plugin loader.
    beforePlugins: host.beforePlugins.map(snapshotSection),
    afterPlugins: host.afterPlugins.map(snapshotSection),
    dock: host.dock.map(snapshotItem),
    palette: navCommands().map(snapshotItem),
  };
}

/** Every concrete URL the table can serve, so matching is compared for each route, not sampled. */
function probeUrls(routes: RouteSnapshot[], base = ''): string[] {
  const out: string[] = [];
  for (const r of routes) {
    const here = r.path === undefined ? base : r.path.startsWith('/') ? r.path : `${base.replace(/\/$/, '')}/${r.path}`;
    if (r.path !== undefined || r.index) {
      out.push(here.replace(/:(\w+)/g, 'p-$1').replace(/\*$/, 'deep/rest') || '/');
    }
    if (r.children) out.push(...probeUrls(r.children, here));
  }
  return out;
}

function matchSignature(routes: RouteObject[], url: string): string {
  const matches = matchRoutes(routes, url) ?? [];
  return matches
    .map((m) => {
      const el = describeElement(m.route.element);
      return `${m.route.path ?? (m.route.index ? '(index)' : '(layout)')}=${JSON.stringify(el)}`;
    })
    .join(' > ');
}

type Fixture = { routes: RouteSnapshot[]; matches: Record<string, string>; nav: ReturnType<typeof currentNav> };

function current(): Fixture {
  const routes = snapshotRoutes(router.routes as RouteObject[]);
  const extra = ['/nowhere', '/oncall/unknown/deep', '/plugins/x', '/containers/a/b/c', '/security/users'];
  const urls = [...new Set([...probeUrls(routes), ...extra])].sort();
  const matches = Object.fromEntries(urls.map((u) => [u, matchSignature(router.routes as RouteObject[], u)]));
  return { routes, matches, nav: currentNav() };
}

function canonical(routes: RouteSnapshot[]): RouteSnapshot[] {
  const key = (r: RouteSnapshot) => JSON.stringify({ ...r, children: undefined });
  return routes
    .map((r) => (r.children ? { ...r, children: canonical(r.children) } : r))
    .sort((a, b) => key(a).localeCompare(key(b)));
}

describe('route table and nav tree equivalence', () => {
  if (process.env.UPDATE_ROUTE_NAV_FIXTURE === '1') {
    it('records the fixture', () => {
      writeFileSync(FIXTURE, `${JSON.stringify(current(), null, 2)}\n`);
    });
    return;
  }

  const before = JSON.parse(readFileSync(FIXTURE, 'utf8')) as Fixture;
  const now = current();

  it('has a fixture that describes a real app', () => {
    expect(existsSync(FIXTURE)).toBe(true);
    expect(Object.keys(before.matches).length).toBeGreaterThan(80);
    expect(before.nav.beforePlugins.flatMap((s) => s.items).length).toBeGreaterThan(20);
  });

  it('declares the same routes, guards, layouts, handles and redirects', () => {
    expect(canonical(now.routes)).toEqual(canonical(before.routes));
  });

  it('resolves every URL to the same chain of routes', () => {
    expect(now.matches).toEqual(before.matches);
  });

  it('builds the same sidebar sections, items, order, icons and permission keys', () => {
    expect(now.nav.beforePlugins).toEqual(before.nav.beforePlugins);
    expect(now.nav.afterPlugins).toEqual(before.nav.afterPlugins);
    expect(now.nav.dock).toEqual(before.nav.dock);
  });

  it('offers the same command-palette destinations in the same order', () => {
    expect(now.nav.palette).toEqual(before.nav.palette);
  });
});
