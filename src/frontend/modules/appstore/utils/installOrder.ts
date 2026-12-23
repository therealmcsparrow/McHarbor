// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { compareVersions, isPrerelease } from '@resources/utils/versionOrder';
import type { PluginVersion } from '../types/plugins';

const floorOf = (range: string | undefined) => (range ?? '').replace(/^[\s>=~^]+/, '').split(/[\s,|<>=~^]/)[0] ?? '';

/**
 * Puts the build a fresh install should take first. The catalog lists stable builds first, and a
 * prerelease host cannot load those: they were compiled for an older McHarbor. Same choice as
 * pickLatest in the appstore Go package, which the update path uses.
 */
export function orderForHost(versions: PluginVersion[], host: string | undefined): PluginVersion[] {
  if (!host || !isPrerelease(host)) return versions;
  const best = versions
    .filter((v) => !floorOf(v.min_mcharbor) || compareVersions(host, floorOf(v.min_mcharbor)) >= 0)
    .reduce<PluginVersion | undefined>((a, b) => (a && compareVersions(a.version, b.version) >= 0 ? a : b), undefined);
  return best ? [best, ...versions.filter((v) => v !== best)] : versions;
}
