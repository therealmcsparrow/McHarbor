// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { WhatsNewItem } from './whatsNewItems';

/** Release 2026.12.03 items, split out so getReleaseItems stays within the file-size limit. */
export function get20261203Items(): WhatsNewItem[] {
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
