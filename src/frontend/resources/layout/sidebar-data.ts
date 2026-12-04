// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import {
  IconBrandDocker,
  IconBuildingSkyscraper,
  IconGavel,
  IconPuzzle,
  IconTool,
  IconTruckDelivery,
} from '@tabler/icons-react';
import type { IconType, NavItem, NavSection } from '@core/contracts/navigation';
import { moduleRegistry, type ModuleRegistry } from '@core/module/registry';
import type { NavSectionId } from '@core/module/types';
import type { PluginMenuItem } from '@core/plugins/loader';
import { resolvePluginIcon } from './pluginIcons';

// ── Four groups ──────────────────────────────────────────────────────
//
//   Workloads   what you run
//   Operate     what you do to it while it runs
//   Govern      who may do it, and what happened
//   Deliver     how it gets there
//
// The shell owns the groups: their ids (the sidebar store persists them), headers, rail icons and
// order. Modules own the items, each declaring its section and an order inside it in its
// `module.ts` (`nav`). Deliver reads last because it is the only group whose destinations are about
// *getting somewhere else*, and it is the one group `hostNav` returns *after* the plugin sections,
// so an installed plugin can never push it back up the list. The dock carries the four app-level
// pages (Docker, Notifications, Security, Settings); `/security` resolves there, so it still appears
// exactly once in the nav and Govern keeps the scans page.

type SectionHeader = { id: string; labelKey?: string; icon?: IconType };

const HEADERS: Record<Exclude<NavSectionId, 'dock'>, SectionHeader> = {
  // No label: the renderer skips the header, which keeps "home" distinct from the themed groups.
  dashboard: { id: 'dashboard' },
  docker: { id: 'docker', labelKey: 'nav.section.docker', icon: IconBrandDocker },
  operate: { id: 'operate', labelKey: 'nav.section.operate', icon: IconTool },
  govern: { id: 'govern', labelKey: 'nav.section.govern', icon: IconGavel },
  enterprise: { id: 'enterprise', labelKey: 'nav.section.enterprise', icon: IconBuildingSkyscraper },
  deliver: { id: 'deliver', labelKey: 'nav.section.deliver', icon: IconTruckDelivery },
};

const BEFORE_PLUGINS = ['dashboard', 'docker', 'operate', 'govern', 'enterprise'] as const;
const AFTER_PLUGINS = ['deliver'] as const;

function headedSection(registry: ModuleRegistry, id: Exclude<NavSectionId, 'dock'>): NavSection {
  return { ...HEADERS[id], items: registry.nav(id) };
}

export type HostNav = {
  /** Rendered above whatever the plugin loader contributes. */
  beforePlugins: NavSection[];
  /** Rendered below every plugin section, so installing a plugin never moves them. */
  afterPlugins: NavSection[];
  dock: NavItem[];
};

/** hostNav builds the host's sidebar from module declarations; a section no module fills is left out. */
export function hostNav(registry: ModuleRegistry = moduleRegistry): HostNav {
  const build = (ids: readonly Exclude<NavSectionId, 'dock'>[]) =>
    ids.map((id) => headedSection(registry, id)).filter((s) => s.items.length > 0);
  return { beforePlugins: build(BEFORE_PLUGINS), afterPlugins: build(AFTER_PLUGINS), dock: registry.nav('dock') };
}

/** navTree merges the plugin loader's menu between the host sections: plugin groups first, then "Plugins". */
export function navTree(host: HostNav, pluginMenu: PluginMenuItem[]): NavSection[] {
  return [...host.beforePlugins, ...pluginMenuToSections(pluginMenu), ...host.afterPlugins];
}

function pluginMenuToItem(p: PluginMenuItem): NavItem {
  return {
    to: p.path,
    // Plugin-managed translations live in `p.label_ns:p.label_key`;
    // i18next resolves dots in keys so this is a single string key.
    labelKey: `${p.label_ns}:${p.label_key}`,
    icon: resolvePluginIcon(p.icon),
    permission: p.required_permission,
  };
}

/**
 * Map plugin manifest menu entries (the `contributes.menu` block) to
 * synthetic `NavSection`s the existing sidebar renderer can drop in
 * alongside the host-managed sections.
 *
 * A plugin may own a *named* section of its own. Migration 104 declares
 * `plugin_menu.parent` as an "optional section id"; entries that share a
 * non-empty `parent` are grouped into their own section, headed by
 * `<label_ns>:nav.section.<parent>` so the plugin keeps ownership of the
 * label in its own i18n bundle. Entries with an empty `parent` keep the
 * pre-existing behaviour and collapse into the generic "Plugins"
 * section, which always sorts last.
 *
 * Returns an empty array when nothing is contributed, so the caller can
 * spread the result unconditionally.
 */
export function pluginMenuToSections(items: PluginMenuItem[]): NavSection[] {
  if (!items.length) return [];

  const owned = new Map<string, NavSection>();
  const generic: NavItem[] = [];

  for (const p of items) {
    const group = (p.parent ?? '').trim();
    if (!group) {
      generic.push(pluginMenuToItem(p));
      continue;
    }
    const id = `plugin:${group}`;
    let section = owned.get(id);
    if (!section) {
      section = {
        id,
        labelKey: `${p.label_ns}:nav.section.${group}`,
        // A plugin-owned section has no icon of its own in the manifest,
        // so the first entry it contributes stands for the group on the
        // collapsed rail.
        icon: resolvePluginIcon(p.icon),
        items: [],
      };
      owned.set(id, section);
    }
    section.items.push(pluginMenuToItem(p));
  }

  const sections = [...owned.values()];
  if (generic.length) {
    sections.push({
      id: 'plugins',
      labelKey: 'nav.section.plugins',
      icon: IconPuzzle,
      items: generic,
    });
  }
  return sections;
}
