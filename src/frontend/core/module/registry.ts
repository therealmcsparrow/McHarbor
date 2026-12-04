// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { NavItem } from '@core/contracts/navigation';
import type {
  ModuleDefinition,
  ModuleRoute,
  NodeCatalogueDecl,
  NavSectionId,
  RouteMount,
  SlotContribution,
  SlotName,
} from './types';

/** DuplicateModuleError names the id two declarations share, so a copied module.ts fails at boot, not at the first click. */
export class DuplicateModuleError extends Error {
  constructor(readonly moduleId: string) {
    super(`module "${moduleId}" is declared twice`);
    this.name = 'DuplicateModuleError';
  }
}

export type ModuleRegistry = {
  add(...defs: ModuleDefinition[]): void;
  modules(): readonly ModuleDefinition[];
  routes(mount: RouteMount): ModuleRoute[];
  nav(section: NavSectionId): NavItem[];
  commands(): NavItem[];
  /** Every declared i18n namespace, de-duplicated, in module order. */
  namespaces(): string[];
  nodes(): NodeCatalogueDecl[];
  /** The permission keys a module declares, or every module's when no id is given. */
  permissions(moduleId?: string): string[];
  slot<K extends SlotName>(name: K): SlotContribution<K>[];
  /** Adds one contribution at runtime (a plugin bridge, a test); returns its remover. */
  contribute<K extends SlotName>(name: K, contribution: SlotContribution<K>, owner?: string): () => void;
  subscribe(listener: () => void): () => void;
  version(): number;
};

type Ranked<T> = { value: T; order: number; owner: string; seq: number };

function byRank<T>(a: Ranked<T>, b: Ranked<T>): number {
  return a.order - b.order || a.owner.localeCompare(b.owner) || a.seq - b.seq;
}

function stripNav<T extends NavItem>({ to, labelKey, icon, permission, matchPaths }: T): NavItem {
  const item: NavItem = { to, labelKey, icon };
  if (permission !== undefined) item.permission = permission;
  if (matchPaths !== undefined) item.matchPaths = matchPaths;
  return item;
}

/** createModuleRegistry returns an empty registry; empty is valid and every read returns an empty list. */
export function createModuleRegistry(): ModuleRegistry {
  const defs = new Map<string, ModuleDefinition>();
  const runtime: Array<{ name: SlotName; entry: Ranked<SlotContribution> }> = [];
  const listeners = new Set<() => void>();
  let seq = 0;
  let ver = 0;

  const changed = () => {
    ver += 1;
    for (const l of listeners) l();
  };

  const ordered = (): ModuleDefinition[] =>
    [...defs.values()].sort((a, b) => (a.order ?? 0) - (b.order ?? 0) || a.id.localeCompare(b.id));

  return {
    add(...incoming) {
      for (const def of incoming) {
        if (defs.has(def.id)) throw new DuplicateModuleError(def.id);
        defs.set(def.id, def);
      }
      changed();
    },
    modules: ordered,
    routes(mount) {
      return ordered().flatMap((d) => (d.routes ?? []).filter((r) => (r.mount ?? 'app') === mount));
    },
    nav(section) {
      const ranked: Ranked<NavItem>[] = [];
      for (const d of ordered()) {
        (d.nav ?? []).forEach((n, i) => {
          if (n.section === section) ranked.push({ value: stripNav(n), order: n.order, owner: d.id, seq: i });
        });
      }
      return ranked.sort(byRank).map((r) => r.value);
    },
    commands() {
      const ranked: Ranked<NavItem>[] = [];
      for (const d of ordered()) {
        (d.commands ?? []).forEach((c, i) => ranked.push({ value: stripNav(c), order: c.order, owner: d.id, seq: i }));
      }
      return ranked.sort(byRank).map((r) => r.value);
    },
    namespaces: () => [...new Set(ordered().flatMap((d) => d.namespaces ?? []))],
    nodes: () => ordered().flatMap((d) => d.nodes ?? []),
    permissions: (moduleId) => [
      ...new Set(
        ordered()
          .filter((d) => moduleId === undefined || d.id === moduleId)
          .flatMap((d) => d.permissions ?? []),
      ),
    ],
    slot<K extends SlotName>(slotName: K) {
      const ranked: Ranked<SlotContribution>[] = [];
      for (const d of ordered()) {
        const list = (d.slots?.[slotName] ?? []) as SlotContribution[];
        list.forEach((c, i) => ranked.push({ value: c, order: c.order ?? 0, owner: d.id, seq: i }));
      }
      for (const r of runtime) if (r.name === slotName) ranked.push(r.entry);
      const seen = new Set<string>();
      return ranked
        .sort(byRank)
        .map((r) => r.value)
        .filter((c) => (seen.has(c.id) ? false : (seen.add(c.id), true))) as SlotContribution<K>[];
    },
    contribute(slotName, contribution, owner = '~runtime') {
      seq += 1;
      // The offset puts a runtime contribution after the same owner's declared ones at equal
      // order, so slot()'s first-wins id filter keeps the declared entry on a clash.
      const record = {
        name: slotName,
        entry: { value: contribution as SlotContribution, order: contribution.order ?? 0, owner, seq: 1_000_000 + seq },
      };
      runtime.push(record);
      changed();
      return () => {
        const at = runtime.indexOf(record);
        if (at >= 0) {
          runtime.splice(at, 1);
          changed();
        }
      };
    },
    subscribe(listener) {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    version: () => ver,
  };
}

/** moduleRegistry is the host's one registry; the composition root (`core/router/modules.ts`) fills it at boot. */
export const moduleRegistry = createModuleRegistry();
