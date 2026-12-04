// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

export type WhatsNewItem = {
  emoji?: string;
  titleKey: string;
  descriptionKey: string;
};

/**
 * Matched against the exact version GET /about reports. A version with no branch returns [],
 * which WhatsNewOverlay records as seen without opening, so a release needs its own branch here.
 */
export function getReleaseItems(version: string): WhatsNewItem[] {
  if (version === '2026.12.01' || version === '2026.12.01-rc.1') {
    return [
      {
        titleKey: 'whatsNew.2026_12_01.upgradeSteps.title',
        descriptionKey: 'whatsNew.2026_12_01.upgradeSteps.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.safeUpdates.title',
        descriptionKey: 'whatsNew.2026_12_01.safeUpdates.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.builds.title',
        descriptionKey: 'whatsNew.2026_12_01.builds.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.gitopsWriteback.title',
        descriptionKey: 'whatsNew.2026_12_01.gitopsWriteback.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.sbom.title',
        descriptionKey: 'whatsNew.2026_12_01.sbom.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.pluginSbom.title',
        descriptionKey: 'whatsNew.2026_12_01.pluginSbom.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.configAsCode.title',
        descriptionKey: 'whatsNew.2026_12_01.configAsCode.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.stackGitBackup.title',
        descriptionKey: 'whatsNew.2026_12_01.stackGitBackup.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.maintenance.title',
        descriptionKey: 'whatsNew.2026_12_01.maintenance.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.statusPages.title',
        descriptionKey: 'whatsNew.2026_12_01.statusPages.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.statusDomain.title',
        descriptionKey: 'whatsNew.2026_12_01.statusDomain.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.podman.title',
        descriptionKey: 'whatsNew.2026_12_01.podman.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.mcp.title',
        descriptionKey: 'whatsNew.2026_12_01.mcp.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.notificationItems.title',
        descriptionKey: 'whatsNew.2026_12_01.notificationItems.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.aiExplain.title',
        descriptionKey: 'whatsNew.2026_12_01.aiExplain.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.composeConvert.title',
        descriptionKey: 'whatsNew.2026_12_01.composeConvert.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.serviceLinks.title',
        descriptionKey: 'whatsNew.2026_12_01.serviceLinks.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.siteMap.title',
        descriptionKey: 'whatsNew.2026_12_01.siteMap.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.vmBalancing.title',
        descriptionKey: 'whatsNew.2026_12_01.vmBalancing.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.lxcOci.title',
        descriptionKey: 'whatsNew.2026_12_01.lxcOci.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.ingress.title',
        descriptionKey: 'whatsNew.2026_12_01.ingress.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.pwa.title',
        descriptionKey: 'whatsNew.2026_12_01.pwa.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.updateWebhooks.title',
        descriptionKey: 'whatsNew.2026_12_01.updateWebhooks.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.configGit.title',
        descriptionKey: 'whatsNew.2026_12_01.configGit.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.diskMounts.title',
        descriptionKey: 'whatsNew.2026_12_01.diskMounts.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.webhookSigning.title',
        descriptionKey: 'whatsNew.2026_12_01.webhookSigning.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.publicHost.title',
        descriptionKey: 'whatsNew.2026_12_01.publicHost.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.stackGitScope.title',
        descriptionKey: 'whatsNew.2026_12_01.stackGitScope.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.vmApproval.title',
        descriptionKey: 'whatsNew.2026_12_01.vmApproval.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.approvalsPlugin.title',
        descriptionKey: 'whatsNew.2026_12_01.approvalsPlugin.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.consoleReopen.title',
        descriptionKey: 'whatsNew.2026_12_01.consoleReopen.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.itsmVendors.title',
        descriptionKey: 'whatsNew.2026_12_01.itsmVendors.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.multiPlatformBuilds.title',
        descriptionKey: 'whatsNew.2026_12_01.multiPlatformBuilds.description',
      },
      {
        titleKey: 'whatsNew.2026_12_01.podmanPods.title',
        descriptionKey: 'whatsNew.2026_12_01.podmanPods.description',
      },
    ];
  }
  if (version === '2026.11.03') {
    return [
      {
        titleKey: 'whatsNew.2026_11_03.backupTemp.title',
        descriptionKey: 'whatsNew.2026_11_03.backupTemp.description',
      },
      {
        titleKey: 'whatsNew.2026_11_03.backupDisk.title',
        descriptionKey: 'whatsNew.2026_11_03.backupDisk.description',
      },
      {
        titleKey: 'whatsNew.2026_11_03.pluginRefresh.title',
        descriptionKey: 'whatsNew.2026_11_03.pluginRefresh.description',
      },
    ];
  }
  if (version === '2026.11.02') {
    return [
      {
        titleKey: 'whatsNew.2026_11_02.prereleaseChannels.title',
        descriptionKey: 'whatsNew.2026_11_02.prereleaseChannels.description',
      },
    ];
  }
  if (version === '2026.11.01') {
    return [
      {
        titleKey: 'whatsNew.2026_11_01.catalogs.title',
        descriptionKey: 'whatsNew.2026_11_01.catalogs.description',
      },
      {
        titleKey: 'whatsNew.2026_11_01.nativeUpdate.title',
        descriptionKey: 'whatsNew.2026_11_01.nativeUpdate.description',
      },
      {
        titleKey: 'whatsNew.2026_11_01.keepLocalCopy.title',
        descriptionKey: 'whatsNew.2026_11_01.keepLocalCopy.description',
      },
      {
        titleKey: 'whatsNew.2026_11_01.backupTemp.title',
        descriptionKey: 'whatsNew.2026_11_01.backupTemp.description',
      },
    ];
  }
  if (version === '2026.10.02') {
    return [
      {
        titleKey: 'whatsNew.2026_10_02.diskAlerts.title',
        descriptionKey: 'whatsNew.2026_10_02.diskAlerts.description',
      },
      {
        titleKey: 'whatsNew.2026_10_02.diskStatus.title',
        descriptionKey: 'whatsNew.2026_10_02.diskStatus.description',
      },
      {
        titleKey: 'whatsNew.2026_10_02.tempCleanup.title',
        descriptionKey: 'whatsNew.2026_10_02.tempCleanup.description',
      },
    ];
  }
  if (version === '2026.10.01') {
    return [
      {
        titleKey: 'whatsNew.2026_10_01.selfProtection.title',
        descriptionKey: 'whatsNew.2026_10_01.selfProtection.description',
      },
      {
        titleKey: 'whatsNew.2026_10_01.rbacEnvScope.title',
        descriptionKey: 'whatsNew.2026_10_01.rbacEnvScope.description',
      },
      {
        titleKey: 'whatsNew.2026_10_01.setupToken.title',
        descriptionKey: 'whatsNew.2026_10_01.setupToken.description',
      },
      {
        titleKey: 'whatsNew.2026_10_01.unsignedPlugins.title',
        descriptionKey: 'whatsNew.2026_10_01.unsignedPlugins.description',
      },
      {
        titleKey: 'whatsNew.2026_10_01.pluginCatalog.title',
        descriptionKey: 'whatsNew.2026_10_01.pluginCatalog.description',
      },
      {
        titleKey: 'whatsNew.2026_10_01.agentReleases.title',
        descriptionKey: 'whatsNew.2026_10_01.agentReleases.description',
      },
      {
        titleKey: 'whatsNew.2026_10_01.gitopsWebhookSecret.title',
        descriptionKey: 'whatsNew.2026_10_01.gitopsWebhookSecret.description',
      },
      { titleKey: 'whatsNew.2026_10_01.csp.title', descriptionKey: 'whatsNew.2026_10_01.csp.description' },
      { titleKey: 'whatsNew.2026_10_01.compute.title', descriptionKey: 'whatsNew.2026_10_01.compute.description' },
      { titleKey: 'whatsNew.2026_10_01.plugins.title', descriptionKey: 'whatsNew.2026_10_01.plugins.description' },
      { titleKey: 'whatsNew.2026_10_01.database.title', descriptionKey: 'whatsNew.2026_10_01.database.description' },
      { titleKey: 'whatsNew.2026_10_01.ha.title', descriptionKey: 'whatsNew.2026_10_01.ha.description' },
      {
        titleKey: 'whatsNew.2026_10_01.instanceBackup.title',
        descriptionKey: 'whatsNew.2026_10_01.instanceBackup.description',
      },
      { titleKey: 'whatsNew.2026_10_01.rbac.title', descriptionKey: 'whatsNew.2026_10_01.rbac.description' },
      { titleKey: 'whatsNew.2026_10_01.secrets.title', descriptionKey: 'whatsNew.2026_10_01.secrets.description' },
      {
        titleKey: 'whatsNew.2026_10_01.credentialsAtRest.title',
        descriptionKey: 'whatsNew.2026_10_01.credentialsAtRest.description',
      },
      { titleKey: 'whatsNew.2026_10_01.tls.title', descriptionKey: 'whatsNew.2026_10_01.tls.description' },
      {
        titleKey: 'whatsNew.2026_10_01.hostUpdates.title',
        descriptionKey: 'whatsNew.2026_10_01.hostUpdates.description',
      },
      { titleKey: 'whatsNew.2026_10_01.reports.title', descriptionKey: 'whatsNew.2026_10_01.reports.description' },
      { titleKey: 'whatsNew.2026_10_01.incidents.title', descriptionKey: 'whatsNew.2026_10_01.incidents.description' },
      {
        titleKey: 'whatsNew.2026_10_01.paletteSearch.title',
        descriptionKey: 'whatsNew.2026_10_01.paletteSearch.description',
      },
      { titleKey: 'whatsNew.2026_10_01.hostIo.title', descriptionKey: 'whatsNew.2026_10_01.hostIo.description' },
      { titleKey: 'whatsNew.2026_10_01.vmHistory.title', descriptionKey: 'whatsNew.2026_10_01.vmHistory.description' },
      {
        titleKey: 'whatsNew.2026_10_01.restoreUploadSelection.title',
        descriptionKey: 'whatsNew.2026_10_01.restoreUploadSelection.description',
      },
      {
        titleKey: 'whatsNew.2026_10_01.vmVaultSecrets.title',
        descriptionKey: 'whatsNew.2026_10_01.vmVaultSecrets.description',
      },
      {
        titleKey: 'whatsNew.2026_10_01.containerRestore.title',
        descriptionKey: 'whatsNew.2026_10_01.containerRestore.description',
      },
      {
        titleKey: 'whatsNew.2026_10_01.accessibility.title',
        descriptionKey: 'whatsNew.2026_10_01.accessibility.description',
      },
      {
        titleKey: 'whatsNew.2026_10_01.outboundGuards.title',
        descriptionKey: 'whatsNew.2026_10_01.outboundGuards.description',
      },
    ];
  }
  if (version === '2.0.7') {
    return [
      { titleKey: 'whatsNew.2_0_7.firstRun.title', descriptionKey: 'whatsNew.2_0_7.firstRun.description' },
      { titleKey: 'whatsNew.2_0_7.help.title', descriptionKey: 'whatsNew.2_0_7.help.description' },
      { titleKey: 'whatsNew.2_0_7.shortcuts.title', descriptionKey: 'whatsNew.2_0_7.shortcuts.description' },
      { titleKey: 'whatsNew.2_0_7.skeletons.title', descriptionKey: 'whatsNew.2_0_7.skeletons.description' },
      { titleKey: 'whatsNew.2_0_7.bulk.title', descriptionKey: 'whatsNew.2_0_7.bulk.description' },
    ];
  }
  return [];
}
