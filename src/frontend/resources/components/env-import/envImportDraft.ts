// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { EnvImportPreview, EnvImportRequest, EnvImportRow, EnvImportMode } from '@resources/hooks/useStacks';
import { SECRET_NAME_PATTERN } from '@resources/utils/secret-name';

/** What the operator decided for one row of the preview. */
/** acceptDifferent lets a linked secret's value replace a differing value from the file (the CLI's --accept-different). */
export type VaultChoice = { on: boolean; name: string; link: boolean; acceptDifferent?: boolean };

export type VaultChoices = Record<string, VaultChoice>;

/** A row is offered to the vault when it looks like a credential and has a real value to hold. */
export function offeredToVault(row: EnvImportRow): boolean {
  return row.secret && !row.reference && !row.empty;
}

/** Every row starts with its suggested name; credential-looking ones start ticked when the caller may vault. */
export function initialChoices(preview: EnvImportPreview): VaultChoices {
  const out: VaultChoices = {};
  for (const row of preview.rows) {
    out[row.key] = { on: preview.vaultAllowed && offeredToVault(row), name: row.suggestedName, link: false };
  }
  return out;
}

/** A ticked row whose name is taken must be linked or renamed before the import can go ahead. */
export function needsDecision(row: EnvImportRow, choice: VaultChoice): boolean {
  return choice.on && row.vaultExists && choice.name === row.suggestedName && !choice.link;
}

export function nameInvalid(choice: VaultChoice): boolean {
  return choice.on && !SECRET_NAME_PATTERN.test(choice.name);
}

/** The vault names two ticked rows both want. */
function duplicateNames(choices: VaultChoices): Set<string> {
  const seen = new Set<string>();
  const dup = new Set<string>();
  for (const choice of Object.values(choices)) {
    if (!choice.on) continue;
    if (seen.has(choice.name)) dup.add(choice.name);
    seen.add(choice.name);
  }
  return dup;
}

/** Whether the import may be sent, with the first reason it may not. */
export function blocker(
  preview: EnvImportPreview,
  choices: VaultChoices,
): 'errors' | 'empty' | 'name' | 'exists' | 'duplicate' | null {
  if (preview.errors.length > 0) return 'errors';
  if (preview.rows.length === 0) return 'empty';
  const dup = duplicateNames(choices);
  for (const row of preview.rows) {
    const choice = choices[row.key];
    if (!choice) continue;
    if (nameInvalid(choice)) return 'name';
    if (needsDecision(row, choice)) return 'exists';
    if (choice.on && dup.has(choice.name)) return 'duplicate';
  }
  return null;
}

export function buildRequest(
  text: string,
  mode: EnvImportMode,
  preview: EnvImportPreview,
  choices: VaultChoices,
): EnvImportRequest {
  const vault = preview.rows.flatMap((row) => {
    const choice = choices[row.key];
    return choice?.on
      ? [
          {
            key: row.key,
            name: choice.name,
            link: choice.link,
            ...(choice.link && choice.acceptDifferent ? { acceptDifferent: true } : {}),
          },
        ]
      : [];
  });
  return { text, mode, vaultScope: 'stack', vault };
}
