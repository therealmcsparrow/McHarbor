// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { RegistryRow } from '../../hooks/useRegistries';
import type { Container, InitSystem } from '../../types';

/** The create-wizard fields "New container from this image" fills in from an existing container. */
export interface CreatePrefill {
  environmentId: string;
  ociImage: string;
  registryId: string;
  poolId: string;
  poolBackend: string;
  poolTarget: string;
  initSystem: InitSystem;
  memoryMb: number;
  cpuMax: string;
  pidsMax: number;
}

const DOCKER_HUB = 'registry-1.docker.io';

/** The registry host an image is pulled from, the way the host matches a stored row to it. */
export function imageHost(image: string): string {
  let ref = image.trim().split('@')[0] ?? '';
  const slash = ref.lastIndexOf('/');
  const colon = ref.lastIndexOf(':');
  if (colon > slash) ref = ref.slice(0, colon);
  const [first, ...rest] = ref.split('/');
  if (!first) return '';
  if (rest.length > 0 && (first.includes('.') || first.includes(':') || first === 'localhost')) {
    return first === 'docker.io' || first === 'index.docker.io' ? DOCKER_HUB : first.toLowerCase();
  }
  return DOCKER_HUB;
}

function registryHost(url: string): string {
  const withScheme = url.includes('://') ? url : `https://${url}`;
  try {
    const host = new URL(withScheme).host.toLowerCase();
    return host === 'docker.io' || host === 'index.docker.io' ? DOCKER_HUB : host;
  } catch {
    // An unparsable stored URL simply matches nothing; the host would refuse it too.
    return '';
  }
}

/**
 * Builds a separate create from container. The registry is only chosen when exactly
 * one stored row serves the image's host; the host checks the match again regardless.
 */
export function prefillFromContainer(container: Container, registries: RegistryRow[]): CreatePrefill {
  const host = imageHost(container.ociImage ?? '');
  const matches = host ? registries.filter((row) => registryHost(row.url) === host) : [];
  const memoryBytes = container.limits.memoryMaxBytes;
  return {
    environmentId: container.environmentId,
    ociImage: container.ociImage ?? '',
    registryId: matches.length === 1 ? (matches[0]?.id ?? '') : '',
    poolId: container.poolId,
    poolBackend: container.poolBackend,
    poolTarget: container.poolTarget,
    initSystem: container.initSystem,
    memoryMb: memoryBytes ? Math.round(memoryBytes / (1024 * 1024)) : 2048,
    cpuMax: container.limits.cpuMax ?? '200000 100000',
    pidsMax: container.limits.pidsMax ?? 4096,
  };
}
