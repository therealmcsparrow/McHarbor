// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

const normalize = (key: string) => key.replace(/[_\-\s]/g, '').toLowerCase();

function secretKeyOf(item: unknown): string | null {
  if (typeof item !== 'object' || item === null) return null;
  const decl = item as { key?: unknown; type?: unknown; secret?: unknown };
  if (typeof decl.key !== 'string') return null;
  const secret = decl.secret === true || decl.type === 'secret' || decl.type === 'password';
  return secret ? normalize(decl.key) : null;
}

export type SchemaSecretDecl = { key: string; label: string };

/**
 * Lists the secret fields a plugin's ConfigSchema declares, under the exact key the plugin stores them
 * as, so a config link can name the field. `exclude` drops keys another form owns, such as a column field.
 */
export function schemaSecretDecls(schema: unknown, exclude: readonly string[] = []): SchemaSecretDecl[] {
  if (!Array.isArray(schema)) return [];
  const skipped = new Set(exclude.map(normalize));
  const decls: SchemaSecretDecl[] = [];
  for (const item of schema) {
    if (secretKeyOf(item) === null) continue;
    const decl = item as { key: string; label?: unknown };
    if (skipped.has(normalize(decl.key))) continue;
    decls.push({ key: decl.key, label: typeof decl.label === 'string' && decl.label ? decl.label : decl.key });
  }
  return decls;
}

/**
 * Picks the candidate credential columns a plugin's ConfigSchema declares as secret fields.
 *
 * Plugins name keys in snake_case (`client_secret`) while the columns are camelCase, so both
 * are compared with separators and case removed. Returns null when the schema is absent or
 * empty, meaning the host cannot tell which fields the type uses and must fall back.
 */
export function declaredSecretFields<F extends string>(schema: unknown, candidates: readonly F[]): F[] | null {
  if (!Array.isArray(schema) || schema.length === 0) return null;
  const declared = new Set(schema.map(secretKeyOf).filter((key): key is string => key !== null));
  return candidates.filter((candidate) => declared.has(normalize(candidate)));
}
