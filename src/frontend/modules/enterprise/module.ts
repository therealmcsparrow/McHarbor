// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { IconBuildingSkyscraper, IconClipboardCheck, IconServer2, IconVariable } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { SCROLL } from '@core/contracts/routes';
import { defineModule } from '@core/module/defineModule';
import type { CommandDecl, NavDecl } from '@core/module/types';
import { EncryptionKeyShellBanner, StandbyShellBanner } from './shellBanners';

/**
 * Release gate for the Enterprise area. `/enterprise` routes and renders either way; this only
 * controls the two places that *offer* it, the Enterprise sidebar section and the Ctrl+K palette.
 * It is a shipping decision, not a permission check: a user who lacks a permission gets a disabled
 * affordance naming what they need, which is the opposite of what an unreleased feature wants.
 */
const ENTERPRISE_NAV_ENABLED = true;

const EnterpriseOverviewPage = lazy(() => import('./pages/EnterpriseOverviewPage'));
const HighAvailabilityPage = lazy(() => import('./pages/HighAvailabilityPage'));
const SupportBundlePage = lazy(() => import('./pages/SupportBundlePage'));
const DiagnosticsPage = lazy(() => import('./pages/DiagnosticsPage'));
const StateInventoryPage = lazy(() => import('./pages/StateInventoryPage'));
const CompliancePage = lazy(() => import('./pages/CompliancePage'));
const CompliancePacksPage = lazy(() => import('./pages/CompliancePacksPage'));
const EnvReferencePage = lazy(() => import('./pages/EnvReferencePage'));

const nav: NavDecl[] = [
  {
    section: 'enterprise',
    order: 10,
    to: '/enterprise',
    labelKey: 'nav.enterpriseOverview',
    icon: IconBuildingSkyscraper,
    permission: PERM.SETTINGS_VIEW,
  },
  {
    section: 'enterprise',
    order: 20,
    to: '/enterprise/ha',
    labelKey: 'nav.highAvailability',
    icon: IconServer2,
    permission: PERM.CLUSTER_VIEW,
  },
  {
    section: 'enterprise',
    order: 30,
    to: '/enterprise/compliance',
    labelKey: 'nav.compliance',
    icon: IconClipboardCheck,
    permission: PERM.COMPLIANCE_VIEW,
  },
  {
    section: 'enterprise',
    order: 40,
    to: '/enterprise/compliance/packs',
    labelKey: 'nav.compliancePacks',
    icon: IconClipboardCheck,
    permission: PERM.COMPLIANCE_VIEW,
  },
  {
    section: 'enterprise',
    order: 50,
    to: '/enterprise/environment-variables',
    labelKey: 'nav.environmentVariables',
    icon: IconVariable,
    permission: PERM.SETTINGS_VIEW,
  },
];

// Withheld with the sidebar section it mirrors: a palette that still offers a destination the nav
// has withdrawn is the same leak, one keystroke further away.
const commands: CommandDecl[] = [
  {
    order: 250,
    to: '/enterprise',
    labelKey: 'nav.enterprise',
    icon: IconBuildingSkyscraper,
    permission: PERM.SETTINGS_VIEW,
  },
];

export default defineModule({
  id: 'enterprise',
  namespaces: ['compliance', 'compliancepacks', 'enterprise', 'envref', 'support'],
  permissions: [
    PERM.CLUSTER_MANAGE,
    PERM.CLUSTER_VIEW,
    PERM.COMPLIANCE_MANAGE,
    PERM.COMPLIANCE_VIEW,
    PERM.SETTINGS_VIEW,
    PERM.SUPPORT_MANAGE,
    PERM.SUPPORT_VIEW,
    PERM.SYSTEM_MANAGE,
  ],
  routes: [
    { path: 'enterprise', page: EnterpriseOverviewPage, handle: SCROLL.page },
    { path: 'enterprise/ha', page: HighAvailabilityPage, handle: SCROLL.page },
    { path: 'enterprise/support-bundle', page: SupportBundlePage, handle: SCROLL.page },
    { path: 'enterprise/diagnostics', page: DiagnosticsPage, handle: SCROLL.page },
    { path: 'enterprise/state-inventory', page: StateInventoryPage, handle: SCROLL.page },
    { path: 'enterprise/compliance', page: CompliancePage, handle: SCROLL.page },
    { path: 'enterprise/compliance/packs', page: CompliancePacksPage, handle: SCROLL.page },
    { path: 'enterprise/environment-variables', page: EnvReferencePage, handle: SCROLL.page },
  ],
  nav: ENTERPRISE_NAV_ENABLED ? nav : [],
  commands: ENTERPRISE_NAV_ENABLED ? commands : [],
  slots: {
    'app.banner': [
      { id: 'standby', order: 20, component: StandbyShellBanner },
      { id: 'encryption-key', order: 30, component: EncryptionKeyShellBanner },
    ],
  },
});
