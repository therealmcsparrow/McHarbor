// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { SecretFolderAction, SecretFolderGrant } from './types';

/** One principal's row in the folder access editor: who, and which actions the folder grants them. */
export type GrantRow = {
  principalType: 'role' | 'user';
  principalId: string;
  name: string;
  actions: SecretFolderAction[];
};

/** Groups the server's one-row-per-action grants into one row per principal. */
export function grantRows(grants: SecretFolderGrant[]): GrantRow[] {
  const rows = new Map<string, GrantRow>();
  for (const grant of grants) {
    const key = `${grant.principalType}:${grant.principalId}`;
    const row = rows.get(key) ?? {
      principalType: grant.principalType,
      principalId: grant.principalId,
      name: grant.principalName || grant.principalId,
      actions: [],
    };
    if (!row.actions.includes(grant.action)) row.actions.push(grant.action);
    rows.set(key, row);
  }
  return [...rows.values()];
}

/** Flattens the editor's rows back into the grant list PUT /secrets/folders/grants takes. A row
 *  with no action ticked grants nothing and is dropped. */
export function rowsToGrants(rows: GrantRow[]): SecretFolderGrant[] {
  return rows.flatMap((row) =>
    row.actions.map((action) => ({ principalType: row.principalType, principalId: row.principalId, action })),
  );
}

/** Ticks or unticks one action on one row. */
export function toggleAction(rows: GrantRow[], index: number, action: SecretFolderAction): GrantRow[] {
  return rows.map((row, i) =>
    i !== index
      ? row
      : {
          ...row,
          actions: row.actions.includes(action) ? row.actions.filter((a) => a !== action) : [...row.actions, action],
        },
  );
}
