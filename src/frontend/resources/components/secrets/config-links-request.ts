// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useCallback, useState } from 'react';
import type { SecretFieldValue } from './SecretField';

export type ConfigLinksRequest = { configLinks?: Record<string, string>; configUnlinks?: string[] };

/**
 * Maps the edits of a store's plugin settings to `configLinks` (field to secret id) and `configUnlinks`.
 *
 * An untouched field, or one whose typed value is empty, contributes nothing, so a save never drops a link
 * the operator did not touch. Typed values are not sent here: they belong to the plugin form's `config`.
 */
export function configLinksRequest(edits: Partial<Record<string, SecretFieldValue>>): ConfigLinksRequest {
  const links: Record<string, string> = {};
  const unlinks: string[] = [];
  for (const [field, edit] of Object.entries(edits)) {
    if (edit?.secretId) links[field] = edit.secretId;
    else if (edit?.unlink) unlinks.push(field);
  }
  return {
    ...(Object.keys(links).length > 0 ? { configLinks: links } : {}),
    ...(unlinks.length > 0 ? { configUnlinks: unlinks } : {}),
  };
}

/** Drops from `config` every field the request links or unlinks, because the server refuses a value beside its link. */
export function configWithoutLinkEdits(config: Record<string, string>, request: ConfigLinksRequest) {
  const touched = [...Object.keys(request.configLinks ?? {}), ...(request.configUnlinks ?? [])];
  return Object.fromEntries(Object.entries(config).filter(([key]) => !touched.includes(key)));
}

/** Holds the pending plugin-settings link edits of one form; `request` is what to post. */
export function useConfigLinkEdits() {
  const [edits, setEdits] = useState<Partial<Record<string, SecretFieldValue>>>({});
  const onChange = useCallback(
    (field: string) => (edit: SecretFieldValue) => setEdits((current) => ({ ...current, [field]: edit })),
    [],
  );
  const reset = useCallback(() => setEdits({}), []);
  return { onChange, reset, request: configLinksRequest(edits) };
}
