// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { get20261202Items } from './whatsNewItems20261202';
import { getEarlierReleaseItems } from './whatsNewItemsHistory';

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
  if (version === '2026.12.03' || version === '2026.12.03-rc.4') {
    return [
      {
        titleKey: 'whatsNew.2026_12_03.vaultSeal.title',
        descriptionKey: 'whatsNew.2026_12_03.vaultSeal.description',
      },
      {
        titleKey: 'whatsNew.2026_12_03.passkeys.title',
        descriptionKey: 'whatsNew.2026_12_03.passkeys.description',
      },
      {
        titleKey: 'whatsNew.2026_12_03.virtualMachines.title',
        descriptionKey: 'whatsNew.2026_12_03.virtualMachines.description',
      },
      {
        titleKey: 'whatsNew.2026_12_03.securityPage.title',
        descriptionKey: 'whatsNew.2026_12_03.securityPage.description',
      },
      {
        titleKey: 'whatsNew.2026_12_03.alertsAcknowledge.title',
        descriptionKey: 'whatsNew.2026_12_03.alertsAcknowledge.description',
      },
      {
        titleKey: 'whatsNew.2026_12_03.approveOnBehalf.title',
        descriptionKey: 'whatsNew.2026_12_03.approveOnBehalf.description',
      },
      {
        titleKey: 'whatsNew.2026_12_03.secretPolicy.title',
        descriptionKey: 'whatsNew.2026_12_03.secretPolicy.description',
      },
      {
        titleKey: 'whatsNew.2026_12_03.leakScan.title',
        descriptionKey: 'whatsNew.2026_12_03.leakScan.description',
      },
      {
        titleKey: 'whatsNew.2026_12_03.statusSources.title',
        descriptionKey: 'whatsNew.2026_12_03.statusSources.description',
      },
      {
        titleKey: 'whatsNew.2026_12_03.templateDeploy.title',
        descriptionKey: 'whatsNew.2026_12_03.templateDeploy.description',
      },
      {
        titleKey: 'whatsNew.2026_12_03.signedRequests.title',
        descriptionKey: 'whatsNew.2026_12_03.signedRequests.description',
      },
      {
        titleKey: 'whatsNew.2026_12_03.sealedMounts.title',
        descriptionKey: 'whatsNew.2026_12_03.sealedMounts.description',
      },
      {
        titleKey: 'whatsNew.2026_12_03.workloadIdentity.title',
        descriptionKey: 'whatsNew.2026_12_03.workloadIdentity.description',
      },
      {
        titleKey: 'whatsNew.2026_12_03.pluginCommands.title',
        descriptionKey: 'whatsNew.2026_12_03.pluginCommands.description',
      },
    ];
  }
  if (version === '2026.12.02') return get20261202Items();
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
  return getEarlierReleaseItems(version);
}
