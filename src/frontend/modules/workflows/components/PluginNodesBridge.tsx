// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { usePluginNodes } from '../hooks/usePluginNodes';

/** Registers plugin-contributed nodes in the custom-node registry once the user is signed in. */
export function PluginNodesBridge(): null {
  usePluginNodes();
  return null;
}
