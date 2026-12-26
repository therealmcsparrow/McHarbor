// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it } from 'vitest';
import { getReleaseItems } from './whatsNewItems';

describe('getReleaseItems', () => {
  it('gives the release candidate the highlights of the release it previews', () => {
    const release = getReleaseItems('2026.12.01');
    expect(release.length).toBeGreaterThan(0);
    expect(getReleaseItems('2026.12.01-rc.1')).toEqual(release);
    expect(getReleaseItems('2026.12.03-rc.4')).toEqual(getReleaseItems('2026.12.03'));
  });

  it('gives 2026.12.04 its own highlights and keeps them out of 2026.12.03', () => {
    const keys = getReleaseItems('2026.12.04').map((item) => item.titleKey);
    expect(keys).toEqual([
      'whatsNew.2026_12_04.slaTargets.title',
      'whatsNew.2026_12_04.statusPages.title',
      'whatsNew.2026_12_04.scannerDownload.title',
      'whatsNew.2026_12_04.armPlugins.title',
      'whatsNew.2026_12_04.secretGuides.title',
    ]);
    const previous = getReleaseItems('2026.12.03').map((item) => item.titleKey);
    expect(previous.filter((key) => key.includes('2026_12_04'))).toEqual([]);
  });

  it('gives 2026.12.03 its own highlights and keeps them out of 2026.12.02', () => {
    const keys = getReleaseItems('2026.12.03').map((item) => item.titleKey);
    expect(keys).toEqual([
      'whatsNew.2026_12_03.vaultSeal.title',
      'whatsNew.2026_12_03.passkeys.title',
      'whatsNew.2026_12_03.virtualMachines.title',
      'whatsNew.2026_12_03.securityPage.title',
      'whatsNew.2026_12_03.alertsAcknowledge.title',
      'whatsNew.2026_12_03.approveOnBehalf.title',
      'whatsNew.2026_12_03.secretPolicy.title',
      'whatsNew.2026_12_03.leakScan.title',
      'whatsNew.2026_12_03.statusSources.title',
      'whatsNew.2026_12_03.templateDeploy.title',
      'whatsNew.2026_12_03.signedRequests.title',
      'whatsNew.2026_12_03.sealedMounts.title',
      'whatsNew.2026_12_03.workloadIdentity.title',
      'whatsNew.2026_12_03.pluginCommands.title',
    ]);
    const previous = getReleaseItems('2026.12.02').map((item) => item.titleKey);
    expect(previous.length).toBeGreaterThan(0);
    expect(
      previous.some((key) =>
        /alertsAcknowledge|principalApiKeys|approveOnBehalf|secretPolicy|leakScan|statusSources|templateDeploy|signedRequests|sealedMounts|workloadIdentity|pluginCommands/.test(
          key,
        ),
      ),
    ).toBe(false);
  });

  it('returns nothing for a version without a branch', () => {
    expect(getReleaseItems('2026.12.01-rc.2')).toEqual([]);
  });
});
