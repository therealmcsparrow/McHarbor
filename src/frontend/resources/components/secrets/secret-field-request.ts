// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useCallback, useState } from 'react';
import type { SecretFieldValue } from './SecretField';

/**
 * Maps one `<SecretField>` edit to the column-store request shape:
 * `<field>` for an own value, `<field>SecretId` for a link, `<field>Unlink` to drop a link.
 *
 * An untouched field, or one whose typed value is empty, contributes nothing, so a save never
 * unlinks or blanks a credential the operator did not touch. Value and SecretId never travel together.
 */
export function secretFieldRequest(field: string, edit: SecretFieldValue | undefined): Record<string, string | true> {
  if (!edit) return {};
  if (edit.secretId) return { [`${field}SecretId`]: edit.secretId };
  if (edit.unlink) return { [`${field}Unlink`]: true };
  if (edit.value) return { [field]: edit.value };
  return {};
}

/**
 * Trims a typed own value, for tokens and API keys where surrounding whitespace is a paste artefact.
 * A link or unlink passes through, and a reference such as `${secret:NAME}` stays visible to the server's check.
 */
export function trimmedEdit(edit: SecretFieldValue | undefined): SecretFieldValue | undefined {
  return edit?.value === undefined ? edit : { ...edit, value: edit.value.trim() };
}

/** Merges the request fields of every edited field into one object. */
export function secretEditsRequest(edits: Partial<Record<string, SecretFieldValue>>): Record<string, string | true> {
  return Object.entries(edits).reduce<Record<string, string | true>>(
    (merged, [field, edit]) => ({ ...merged, ...secretFieldRequest(field, edit) }),
    {},
  );
}

/** Holds the pending `<SecretField>` edits of one form; `reset` forgets them, `request` is what to post. */
export function useSecretEdits<F extends string>() {
  const [edits, setEdits] = useState<Partial<Record<F, SecretFieldValue>>>({});
  const onChange = useCallback(
    (field: F) => (edit: SecretFieldValue) => setEdits((current) => ({ ...current, [field]: edit })),
    [],
  );
  const reset = useCallback(() => setEdits({}), []);
  return { edits, onChange, reset, request: secretEditsRequest(edits) };
}
