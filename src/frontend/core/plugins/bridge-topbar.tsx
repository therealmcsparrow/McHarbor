// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useEffect, useState, type ComponentType, type ReactElement } from 'react';
import { createPortal } from 'react-dom';
import { useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';
import { IconPlug } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { Slot } from '@core/module/Slot';
import { moduleRegistry, type ModuleRegistry } from '@core/module/registry';
import { usePluginTopbar, type PluginTopbarItem } from './loader';

const DEFAULT_LABEL_NS = 'common';

/** topbarPermission is the key a `permission:<key>` visibility names; `null` means always visible, `undefined` means never. */
export function topbarPermission(item: PluginTopbarItem): string | null | undefined {
  if (!item.visibility || item.visibility === 'always') return null;
  if (item.visibility.startsWith('permission:')) return item.visibility.slice('permission:'.length);
  return undefined;
}

function TopbarButton({ item }: { item: PluginTopbarItem }): ReactElement | null {
  const navigate = useNavigate();
  const { t } = useTranslation('common');
  const [target, setTarget] = useState<HTMLElement | null>(null);

  useEffect(() => {
    const host = document.querySelector<HTMLElement>(item.slot === 'right' ? '#header-right-slot' : '#header-slot');
    if (!host) return;
    const el = document.createElement('div');
    el.dataset['pluginTopbarId'] = `${item.plugin_slug}-${item.label_key}`;
    host.appendChild(el);
    // eslint-disable-next-line react/set-state-in-effect -- mounts the plugin button into a header slot that only exists in the live DOM, so the portal target cannot be derived during render
    setTarget(el);
    return () => {
      el.remove();
      setTarget(null);
    };
  }, [item]);

  if (!target) return null;
  const labelNs = item.label_ns ?? DEFAULT_LABEL_NS;
  const label = t(`${labelNs}.${item.label_key}`, {
    // eslint-disable-next-line mcharbor/no-restricted-syntax -- i18n-open-set: plugin topbar labels are keyed by the plugin manifest, which may ship no bundle
    defaultValue: item.label_key,
  });
  const dest = item.path && item.path.length > 0 ? item.path : `/plugins/${item.plugin_slug}`;
  return createPortal(
    <Button variant="ghost" size="icon" aria-label={label} onClick={() => void navigate(dest)}>
      <IconPlug className="size-4" />
    </Button>,
    target,
  );
}

function topbarEntry(item: PluginTopbarItem): ComponentType<Record<string, never>> {
  return function PluginTopbarEntry() {
    return <TopbarButton item={item} />;
  };
}

/**
 * contributePluginTopbar registers one `app.topbar` contribution per visible plugin item and returns
 * the remover. The permission rides on the contribution, so the slot hides a denied button exactly as
 * the bridge did before; an item with an unknown visibility is never registered.
 */
export function contributePluginTopbar(
  items: readonly PluginTopbarItem[],
  registry: ModuleRegistry = moduleRegistry,
): () => void {
  const removers = items.flatMap((item, index) => {
    const permission = topbarPermission(item);
    if (permission === undefined) return [];
    return [
      registry.contribute(
        'app.topbar',
        {
          id: `${item.plugin_slug}-${item.label_key}`,
          order: index,
          component: topbarEntry(item),
          ...(permission ? { permission } : {}),
        },
        'core.plugins',
      ),
    ];
  });
  return () => {
    for (const remove of removers) remove();
  };
}

/**
 * PluginTopbarBridge feeds the plugin loader's topbar items into the `app.topbar` slot and renders
 * it. Each button still portals into the host's `#header-slot` or `#header-right-slot` and navigates
 * to the plugin's path (default `/plugins/<slug>`), so a built bundle sees the same DOM as before.
 */
export function PluginTopbarBridge(): ReactElement {
  const items = usePluginTopbar();
  useEffect(() => contributePluginTopbar(items), [items]);
  return <Slot name="app.topbar" />;
}
