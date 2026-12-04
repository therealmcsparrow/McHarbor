// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { ComponentType } from 'react';
import type { IconProps } from '@tabler/icons-react';

export type IconType = ComponentType<IconProps>;

/**
 * A sidebar or command-palette destination.
 *
 * `permission` hides the link from a user who lacks it (any-of for a list). It is a UX hide, not a
 * security gate: the backend endpoint still enforces its own check on every request.
 */
export type NavItem = {
  to: string;
  labelKey: string;
  icon: IconType;
  permission?: string | string[];
  /**
   * Paths that mark this item active when `to` alone cannot say it. Matched exactly, or as a
   * prefix so detail routes stay on their group; without it NavLink's prefix rule lights the wrong sibling.
   */
  matchPaths?: string[];
};

export type NavSection = {
  id: string;
  /** Empty for the dashboard sentinel, whose header the renderer skips. */
  labelKey?: string;
  /** Stands in for the group on the collapsed rail; sections without one get a folder glyph. */
  icon?: IconType;
  items: NavItem[];
};
