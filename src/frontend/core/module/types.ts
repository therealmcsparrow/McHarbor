// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { ComponentType } from 'react';
import type { NavItem } from '@core/contracts/navigation';
import type { RouteHandle } from '@core/contracts/routes';
import type { PermissionGate } from '@resources/hooks/usePermissionGate';
import type { WidgetDefinitionMeta, WidgetProps } from '@resources/widgets/catalog';
import type { NodeDefinition } from '@resources/types/workflows';

/**
 * Every named UI point a module or the shell can fill, mapped to the props its contributions
 * receive. A slot name is a key of this map, never a free string; a test or a later phase adds one
 * by augmenting the interface.
 */
export interface SlotMap {
  /** Directly under the header, above the banners (the update notice). */
  'app.afterHeader': Record<string, never>;
  /** Shell-wide banners, stacked in order above every page. */
  'app.banner': Record<string, never>;
  /** Renderless bridges that run once the user is signed in (plugin widgets, plugin nodes). */
  'app.pluginBridge': Record<string, never>;
  /** Plugin-contributed header buttons; each portals into `#header-slot` / `#header-right-slot`, the contract built bundles saw before. */
  'app.topbar': Record<string, never>;
  /** One plugin tab's panel on a host page; every contribution renders only when it owns `slug` + `tabKey`. */
  'page.pluginTab': { pageId: string; slug: string; tabKey: string; entityId?: string };
  /** One dashboard widget type: the contribution's id is the catalogue type id and its component renders the tile. */
  'dashboard.widget': WidgetProps;
  /** Cards under the health cards on a container's Overview tab, for the container on screen. */
  'container.overview': { containerName: string };
  /** Cards on an environment's Overview, under its connection details. */
  'environment.overview': { envId: string };
  /** Retention groups on Settings → Data retention that a module owns. */
  'settings.retention': Record<string, never>;
  /** Sections on the signed-in user's own Profile → Security. */
  'profile.security': Record<string, never>;
  /** Cards on a user's Account tab, for an administrator. */
  'user.account': { userId: string };
  /** Panels on Security → Management → Encryption: the key ring and the vault seal. */
  'security.encryption': Record<string, never>;
  /** Cards on Security → Authentication, under the password rules. */
  'security.password': Record<string, never>;
}

/** What a slot's contribution must say about itself beyond its component; the dashboard's catalogue reads it. */
export interface SlotMetaMap {
  'dashboard.widget': Omit<WidgetDefinitionMeta, 'id'>;
}

export type SlotName = keyof SlotMap;

/** A slot named `*.actions` holds controls: a denied one renders disabled, never hidden. */
export type ActionSlotName = Extract<SlotName, `${string}.actions`>;

export type SlotProps<K extends SlotName> = K extends ActionSlotName
  ? SlotMap[K] & { gate: PermissionGate }
  : SlotMap[K];

export type SlotContribution<K extends SlotName = SlotName> = {
  /** Unique within the slot; a second contribution with the same id is ignored. */
  id: string;
  /** Lower first; ties fall back to the contributing module's id, then declaration order. */
  order?: number;
  component: ComponentType<SlotProps<K>>;
  /** Required by the slots in `SlotMetaMap`, absent from the rest. */
  meta?: K extends keyof SlotMetaMap ? SlotMetaMap[K] : never;
  /** Any-of. A region slot drops a denied contribution; an action slot renders it with `gate.denied`. */
  permission?: string | string[];
};

export type SlotContributions = { [K in SlotName]?: SlotContribution<K>[] };

/** Where a route hangs: under AppLayout, under AuthLayout, or at the root with its own error page. */
export type RouteMount = 'app' | 'auth' | 'root';

export type PageRouteDecl = { path: string; page: ComponentType; handle?: RouteHandle };
export type RedirectRouteDecl = { path?: string; index?: true; redirect: string };
export type LeafRouteDecl = PageRouteDecl | RedirectRouteDecl;

/** A route with its own layout and children, such as the `/oncall` PWA shell. Root-mounted only. */
export type LayoutRouteDecl = {
  path: string;
  layout: ComponentType;
  /** `mfa` wraps the layout in the MFA-enrolment guard AppLayout also sits behind. */
  guard?: 'mfa';
  children: LeafRouteDecl[];
};

export type ModuleRoute = (LeafRouteDecl & { mount?: RouteMount }) | (LayoutRouteDecl & { mount: 'root' });

/** The sidebar groups a module may place an item in; their headers and order belong to the shell. */
export type NavSectionId = 'dashboard' | 'docker' | 'operate' | 'govern' | 'enterprise' | 'deliver' | 'dock';

export type NavDecl = NavItem & { section: NavSectionId; order: number };

/** A command-palette destination; module commands sit between the feature list and the app-level ones. */
export type CommandDecl = NavItem & { order: number };

/** A lazy source of workflow node definitions; `module.ts` is imported eagerly, so it never holds them directly. */
export type NodeCatalogueDecl = { load: () => Promise<readonly NodeDefinition[]> };

export type ModuleDefinition = {
  /** The folder name under `modules/`, or `core.<area>` for a core-owned declaration. */
  id: string;
  /** Lower first among modules; ties by id. Only route declaration order depends on it. */
  order?: number;
  routes?: ModuleRoute[];
  nav?: NavDecl[];
  commands?: CommandDecl[];
  slots?: SlotContributions;
  /** i18n namespaces the module needs; the loader reads them with the shell's own, so a namespace nobody declares is never loaded. */
  namespaces?: readonly string[];
  /** Workflow node catalogues the module owns. */
  nodes?: NodeCatalogueDecl[];
  /** Permission keys the module's UI gates on. Documentation and validation only; the backend is the boundary. */
  permissions?: readonly string[];
};
