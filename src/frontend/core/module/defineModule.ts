// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { ModuleDefinition } from './types';

/**
 * defineModule types a module's declaration. A `module.ts` holds metadata, `lazy()` page imports
 * and small slot components only: the composition root imports every one eagerly at boot.
 */
export function defineModule(def: ModuleDefinition): ModuleDefinition {
  return def;
}
