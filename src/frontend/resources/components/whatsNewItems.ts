// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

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
  if (version === '2026.12.03') {
    return [
      {
        titleKey: 'whatsNew.2026_12_03.alertsAcknowledge.title',
        descriptionKey: 'whatsNew.2026_12_03.alertsAcknowledge.description',
      },
      {
        titleKey: 'whatsNew.2026_12_03.principalApiKeys.title',
        descriptionKey: 'whatsNew.2026_12_03.principalApiKeys.description',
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
    ];
  }
  if (version === '2026.12.02') {
    return [
      {
        titleKey: 'whatsNew.2026_12_02.envMigrate.title',
        descriptionKey: 'whatsNew.2026_12_02.envMigrate.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.importers.title',
        descriptionKey: 'whatsNew.2026_12_02.importers.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.upgradeSteps.title',
        descriptionKey: 'whatsNew.2026_12_02.upgradeSteps.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.dataRoot.title',
        descriptionKey: 'whatsNew.2026_12_02.dataRoot.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.dataRootMove.title',
        descriptionKey: 'whatsNew.2026_12_02.dataRootMove.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.oldCopyCleanup.title',
        descriptionKey: 'whatsNew.2026_12_02.oldCopyCleanup.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.podmanRoot.title',
        descriptionKey: 'whatsNew.2026_12_02.podmanRoot.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.computeRoot.title',
        descriptionKey: 'whatsNew.2026_12_02.computeRoot.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.nasSuggestion.title',
        descriptionKey: 'whatsNew.2026_12_02.nasSuggestion.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.dataRootCli.title',
        descriptionKey: 'whatsNew.2026_12_02.dataRootCli.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.httpsChain.title',
        descriptionKey: 'whatsNew.2026_12_02.httpsChain.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.installPing.title',
        descriptionKey: 'whatsNew.2026_12_02.installPing.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.vaultLinks.title',
        descriptionKey: 'whatsNew.2026_12_02.vaultLinks.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.updatesWaiting.title',
        descriptionKey: 'whatsNew.2026_12_02.updatesWaiting.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.updateRollback.title',
        descriptionKey: 'whatsNew.2026_12_02.updateRollback.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.imageCleanup.title',
        descriptionKey: 'whatsNew.2026_12_02.imageCleanup.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.signInHistory.title',
        descriptionKey: 'whatsNew.2026_12_02.signInHistory.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.scanExports.title',
        descriptionKey: 'whatsNew.2026_12_02.scanExports.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.availabilityHistory.title',
        descriptionKey: 'whatsNew.2026_12_02.availabilityHistory.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.deployHooks.title',
        descriptionKey: 'whatsNew.2026_12_02.deployHooks.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.autoscaling.title',
        descriptionKey: 'whatsNew.2026_12_02.autoscaling.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.scaleToZero.title',
        descriptionKey: 'whatsNew.2026_12_02.scaleToZero.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.envImport.title',
        descriptionKey: 'whatsNew.2026_12_02.envImport.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.keyRing.title',
        descriptionKey: 'whatsNew.2026_12_02.keyRing.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.keyRingUpgrade.title',
        descriptionKey: 'whatsNew.2026_12_02.keyRingUpgrade.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.apiKeyCiTokens.title',
        descriptionKey: 'whatsNew.2026_12_02.apiKeyCiTokens.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.volumeFiles.title',
        descriptionKey: 'whatsNew.2026_12_02.volumeFiles.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.pushRedeploy.title',
        descriptionKey: 'whatsNew.2026_12_02.pushRedeploy.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.previewRouting.title',
        descriptionKey: 'whatsNew.2026_12_02.previewRouting.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.buildpacks.title',
        descriptionKey: 'whatsNew.2026_12_02.buildpacks.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.vaultAllowList.title',
        descriptionKey: 'whatsNew.2026_12_02.vaultAllowList.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.secretManagers.title',
        descriptionKey: 'whatsNew.2026_12_02.secretManagers.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.argoFlux.title',
        descriptionKey: 'whatsNew.2026_12_02.argoFlux.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.policyPacks.title',
        descriptionKey: 'whatsNew.2026_12_02.policyPacks.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.lokiLogStore.title',
        descriptionKey: 'whatsNew.2026_12_02.lokiLogStore.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.secretRefChecks.title',
        descriptionKey: 'whatsNew.2026_12_02.secretRefChecks.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.ingressWaf.title',
        descriptionKey: 'whatsNew.2026_12_02.ingressWaf.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.vaultUx.title',
        descriptionKey: 'whatsNew.2026_12_02.vaultUx.description',
      },
      {
        titleKey: 'whatsNew.2026_12_02.vaultFolders.title',
        descriptionKey: 'whatsNew.2026_12_02.vaultFolders.description',
      },
    ];
  }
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
