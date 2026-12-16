// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { Secret } from '@core/types/secrets';

/** The scopes a linked credential field may draw from. */
export type LinkScope = 'global' | 'environment' | 'stack';

/** What a `<SecretField>` exposes to the Shift + right-click provider. */
export type SecretFieldEntry = {
  allowedScopes: readonly LinkScope[];
  link: (secret: Secret) => void;
};

const entries = new WeakMap<Element, SecretFieldEntry>();

/**
 * Lets the document-level Shift + right-click provider hand a chosen secret to
 * the field's own handler. A WeakMap keyed on the input keeps the provider free
 * of any prop threading and drops the entry with the element.
 */
export function registerSecretField(node: Element, entry: SecretFieldEntry): () => void {
  entries.set(node, entry);
  return () => {
    if (entries.get(node) === entry) entries.delete(node);
  };
}

/** Returns the field entry for an input marked `data-secret-field`, if it registered one. */
export function secretFieldFor(node: EventTarget | null): SecretFieldEntry | null {
  if (!(node instanceof Element) || !node.hasAttribute('data-secret-field')) return null;
  return entries.get(node) ?? null;
}
