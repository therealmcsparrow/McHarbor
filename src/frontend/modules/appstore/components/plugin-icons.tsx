// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { createElement } from 'react';
import { PluginAssetImage } from '@core/plugins/PluginAssetImage';
import { resolvePluginIcon } from '@resources/components/pluginCatalogIcons';

// isPluginAssetIcon reports whether `name` looks like a filename
// for an SVG/PNG asset shipped inside the plugin's icons/ dir
// (resolved via /api/plugins/loader/icon). Catalog entries can
// declare either a Tabler icon name (looked up in pluginCatalogIcons) or
// a relative asset filename ending in .svg/.png — the render
// branches on this.
function isPluginAssetIcon(itemName: string | undefined): boolean {
  if (!itemName) return false;
  return /\.(svg|png)$/i.test(itemName);
}

interface PluginIconProps {
  /**
   * Either a Tabler icon name (looked up in pluginCatalogIcons) or a
   * relative asset filename ending in .svg/.png for plugin-
   * shipped icons. Falsy falls back to IconPuzzle.
   */
  icon?: string;
  /** Required to resolve asset icons via /api/plugins/loader/icon. */
  slug?: string;
  /** Sizing/color applied to the rendered element. */
  className?: string;
  /** Alt text for `<img>` asset variants; ignored for Tabler icons. */
  alt?: string;
  /** The entry came from a remote catalog (`icon_url` set): load the mark through the host. */
  fromCatalog?: boolean;
}

// PluginIcon renders either a Tabler icon (when `icon` is a
// registered name) or an `<img>` sourced from the plugin's
// bundled asset (when `icon` ends in .svg/.png and `slug` is
// set). Catalog entries whose icon doesn't match either branch
// fall back to IconPuzzle so a stale or third-party catalog
// never crashes the card.
export function PluginIcon({ icon, slug, className, alt, fromCatalog }: PluginIconProps) {
  if (isPluginAssetIcon(icon) && slug && icon) {
    return <PluginAssetImage slug={slug} icon={icon} alt={alt} className={className} fromCatalog={fromCatalog} />;
  }
  return createElement(resolvePluginIcon(icon), { className, 'aria-hidden': 'true' });
}
