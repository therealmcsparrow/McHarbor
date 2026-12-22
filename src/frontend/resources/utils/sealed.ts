// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { errorDetailsOf } from '@resources/utils/api-mutation';

/** Prefix of every sealed secret volume name; must equal secretVolumeNamePrefix in core/docker/secretvolume.go. */
export const SEALED_VOLUME_PREFIX = 'mcharbor-secrets-';

/** The code the server answers a view that needs a fresh step-up window with. */
export const SUDO_REQUIRED_CODE = 'err.auth.sudo_required';

/** sealedOwnerOf returns the owner id a sealed volume name encodes, or null for any other volume. */
export function sealedOwnerOf(volumeName: string | undefined): string | null {
  if (!volumeName?.startsWith(SEALED_VOLUME_PREFIX)) return null;
  const owner = volumeName.slice(SEALED_VOLUME_PREFIX.length);
  return owner === '' ? null : owner;
}

/** sealedOwnersOf lists the distinct owners of the sealed volumes among a container's mounts. */
export function sealedOwnersOf(mounts: ReadonlyArray<{ Type: string; Name?: string }> | undefined): string[] {
  const owners = new Set<string>();
  for (const m of mounts ?? []) {
    const owner = m.Type === 'volume' ? sealedOwnerOf(m.Name) : null;
    if (owner) owners.add(owner);
  }
  return [...owners];
}

/** isSudoRequired reports a failure that a step-up window would clear. */
export function isSudoRequired(error: unknown): boolean {
  return error != null && errorDetailsOf(error).code === SUDO_REQUIRED_CODE;
}
