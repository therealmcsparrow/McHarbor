// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { IconMailForward, IconPackage, IconShield, IconShieldLock } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { SCROLL } from '@core/contracts/routes';
import { defineModule } from '@core/module/defineModule';

const SecurityPage = lazy(() => import('./pages/SecurityPage'));
const UserDetailPage = lazy(() => import('./pages/UserDetailPage'));
const GroupDetailPage = lazy(() => import('./pages/GroupDetailPage'));
const APIKeyDetailPage = lazy(() => import('./pages/APIKeyDetailPage'));
const ScanHistoryPage = lazy(() => import('./pages/ScanHistoryPage'));
const ScanDigestsPage = lazy(() => import('./pages/ScanDigestsPage'));
const SBOMSearchPage = lazy(() => import('./pages/SBOMSearchPage'));
const DeviceApprovePage = lazy(() => import('./pages/DeviceApprovePage'));

export default defineModule({
  id: 'security',
  namespaces: ['access', 'leakscan', 'secrets', 'security'],
  permissions: [
    PERM.ACCOUNT_MANAGE,
    PERM.ACCOUNT_PASSWORD_RESET,
    PERM.API_KEYS_MANAGE,
    PERM.API_KEYS_VIEW,
    PERM.API_KEYS_WORKLOAD_MANAGE,
    PERM.APPROVALS_DECIDE,
    PERM.APPROVALS_MANAGE,
    PERM.APPROVALS_VIEW,
    PERM.GROUPS_MANAGE,
    PERM.GROUPS_VIEW,
    PERM.IDENTITY_PROVIDERS_MANAGE,
    PERM.IDENTITY_PROVIDERS_VIEW,
    PERM.LEAKSCAN_VIEW,
    PERM.PERMISSIONS_ASSIGN,
    PERM.PERMISSIONS_VIEW,
    PERM.RBAC_POLICIES_VIEW,
    PERM.ROLES_MANAGE,
    PERM.ROLES_VIEW,
    PERM.SCANS_DIGESTS_MANAGE,
    PERM.SCANS_MANAGE,
    PERM.SCANS_VIEW,
    PERM.SCIM_VIEW,
    PERM.SECRETS_APPLY,
    PERM.SECRETS_DELETE,
    PERM.SECRETS_MANAGE,
    PERM.SECRETS_MANAGE_GLOBAL,
    PERM.SECRETS_MANAGE_POLICY,
    PERM.SECRETS_REVEAL,
    PERM.SECRETS_USE,
    PERM.SECRETS_VIEW,
    PERM.SESSIONS_MANAGE,
    PERM.SESSIONS_VIEW,
    PERM.SETTINGS_MANAGE,
    PERM.SETTINGS_VIEW,
    PERM.USERS_MANAGE,
    PERM.USERS_VIEW,
  ],
  commands: [
    { order: 200, to: '/security/scans', labelKey: 'nav.securityScans', icon: IconShield, permission: PERM.SCANS_VIEW },
    {
      order: 205,
      to: '/security/scans/digests',
      labelKey: 'nav.scanDigests',
      icon: IconMailForward,
      permission: PERM.SCANS_DIGESTS_MANAGE,
    },
    { order: 320, to: '/security', labelKey: 'nav.security', icon: IconShield },
  ],
  routes: [
    // The vault moved from Docker to Security. Kept as a redirect rather than removed: /secrets
    // shipped in a build, so bookmarks and any link written against it still land in the right place.
    { path: 'secrets', redirect: '/security?tab=secrets' },
    { path: 'security', page: SecurityPage, handle: SCROLL.page },
    { path: 'security/users/:id', page: UserDetailPage, handle: SCROLL.page },
    { path: 'security/groups/:id', page: GroupDetailPage, handle: SCROLL.page },
    { path: 'security/api-keys/:id', page: APIKeyDetailPage, handle: SCROLL.page },
    { path: 'security/scans', page: ScanHistoryPage, handle: SCROLL.page },
    { path: 'security/scans/digests', page: ScanDigestsPage, handle: SCROLL.page },
    { path: 'security/sbom', page: SBOMSearchPage, handle: SCROLL.page },
    // The CLI sends users to verificationPath from modules/deviceauth/service.go, so the two move together.
    { path: 'device', page: DeviceApprovePage, handle: { scroll: 'page', onPhone: true } },
  ],
  nav: [
    {
      section: 'govern',
      order: 20,
      to: '/security/scans',
      labelKey: 'nav.securityScans',
      icon: IconShield,
      permission: PERM.SCANS_VIEW,
    },
    {
      section: 'govern',
      order: 25,
      to: '/security/scans/digests',
      labelKey: 'nav.scanDigests',
      icon: IconMailForward,
      permission: PERM.SCANS_DIGESTS_MANAGE,
    },
    {
      section: 'govern',
      order: 30,
      to: '/security/sbom',
      labelKey: 'nav.sbomSearch',
      icon: IconPackage,
      permission: PERM.SCANS_VIEW,
    },
    { section: 'dock', order: 30, to: '/security', labelKey: 'nav.security', icon: IconShieldLock },
  ],
});
